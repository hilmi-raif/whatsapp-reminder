package whatsapp

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	waStore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

type waClient interface {
	IsConnected() bool
	Connect() error
	Disconnect()
	SendMessage(ctx context.Context, to types.JID, message *waE2E.Message, extra ...whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error)
	SendChatPresence(ctx context.Context, jid types.JID, state types.ChatPresence, media types.ChatPresenceMedia) error
	SendPresence(ctx context.Context, state types.Presence) error
	Logout(ctx context.Context) error
	GetJoinedGroups(ctx context.Context) ([]*types.GroupInfo, error)
	GetQRChannel(ctx context.Context) (<-chan whatsmeow.QRChannelItem, error)
	PairPhone(ctx context.Context, phone string, showPushNotification bool, clientType whatsmeow.PairClientType, clientDisplayName string) (string, error)
	StoreID() *types.JID
	GetAllContacts(ctx context.Context) (map[types.JID]types.ContactInfo, error)
	AddEventHandler(handler whatsmeow.EventHandler) uint32
}

type liveWAClient struct {
	*whatsmeow.Client
}

func (l *liveWAClient) StoreID() *types.JID {
	if l.Client == nil || l.Store == nil {
		return nil
	}
	return l.Store.ID
}

func (l *liveWAClient) GetAllContacts(ctx context.Context) (map[types.JID]types.ContactInfo, error) {
	return l.Store.Contacts.GetAllContacts(ctx)
}

type slogWALogger struct {
	module   string
	minLevel slog.Level
}

func newWALogger(module string, minLevel slog.Level) waLog.Logger {
	return &slogWALogger{module: module, minLevel: minLevel}
}

func (l *slogWALogger) logf(level slog.Level, msg string, args ...any) {
	if level < l.minLevel {
		return
	}
	slog.Default().Log(context.Background(), level, fmt.Sprintf(msg, args...), "module", l.module)
}

func (l *slogWALogger) Errorf(msg string, args ...any) { l.logf(slog.LevelError, msg, args...) }
func (l *slogWALogger) Warnf(msg string, args ...any)  { l.logf(slog.LevelWarn, msg, args...) }
func (l *slogWALogger) Infof(msg string, args ...any)  { l.logf(slog.LevelInfo, msg, args...) }
func (l *slogWALogger) Debugf(msg string, args ...any) { l.logf(slog.LevelDebug, msg, args...) }
func (l *slogWALogger) Sub(module string) waLog.Logger {
	return &slogWALogger{module: l.module + "/" + module, minLevel: l.minLevel}
}

func parseWALogLevel(raw string) slog.Level {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "DEBUG":
		return slog.LevelDebug
	case "INFO":
		return slog.LevelInfo
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelWarn
	}
}

type ClientManager struct {
	container     *sqlstore.Container
	clients       map[string]waClient
	mu            sync.RWMutex
	log           waLog.Logger
	clientFactory func(device *waStore.Device) waClient
	devicesFn     func(ctx context.Context) ([]*waStore.Device, error)
	sleepFn       func(time.Duration)

	sendTimeout   time.Duration
	queryTimeout  time.Duration
	cacheTTL      time.Duration
	sendDelay     time.Duration
	groupsCache   map[string]groupCacheEntry
	contactsCache map[string]contactCacheEntry

	onUnlink   func(user string)
	onUnlinkMu sync.RWMutex
}

type groupCacheEntry struct {
	data      []GroupInfo
	expiresAt time.Time
}

type contactCacheEntry struct {
	data      []ContactInfo
	expiresAt time.Time
}

func NewClientManager() (*ClientManager, error) {
	waLogLevel := parseWALogLevel(os.Getenv("WA_LOG_LEVEL"))
	dbLog := newWALogger("wa.db", waLogLevel)
	clientLog := newWALogger("wa.client", waLogLevel)

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "data/whatsapp-reminder.db"
	}
	dbDir := filepath.Dir(dbPath)
	waDbPath := filepath.Join(dbDir, "wa_sessions.db")
	waDbPath = strings.ReplaceAll(waDbPath, "\\", "/")

	if err := os.MkdirAll(dbDir, 0755); err != nil {
		return nil, err
	}

	container, err := sqlstore.New(context.Background(), "sqlite3", fmt.Sprintf("file:%s?_foreign_keys=on&_busy_timeout=5000", waDbPath), dbLog)
	if err != nil {
		return nil, err
	}

	return &ClientManager{
		container:     container,
		clients:       make(map[string]waClient),
		log:           clientLog,
		sendTimeout:   durationFromEnv("WA_SEND_TIMEOUT_SECONDS", 20, time.Second),
		queryTimeout:  durationFromEnv("WA_QUERY_TIMEOUT_SECONDS", 20, time.Second),
		cacheTTL:      durationFromEnv("WA_DIRECTORY_CACHE_TTL_SECONDS", 60, time.Second),
		sendDelay:     durationFromEnv("WA_SEND_DELAY_MS", 2000, time.Millisecond),
		groupsCache:   make(map[string]groupCacheEntry),
		contactsCache: make(map[string]contactCacheEntry),
	}, nil
}

func (cm *ClientManager) Close() error {
	if cm.container != nil {
		return cm.container.Close()
	}
	return nil
}

func (cm *ClientManager) sleep(d time.Duration) {
	if cm.sleepFn != nil {
		cm.sleepFn(d)
		return
	}
	time.Sleep(d)
}

func (cm *ClientManager) SetOnUnlink(fn func(user string)) {
	cm.onUnlinkMu.Lock()
	cm.onUnlink = fn
	cm.onUnlinkMu.Unlock()
}

func (cm *ClientManager) triggerOnUnlink(user string) {
	cm.onUnlinkMu.RLock()
	fn := cm.onUnlink
	cm.onUnlinkMu.RUnlock()
	if fn != nil {
		fn(user)
	}
}

func (cm *ClientManager) GetNewAuthClient() *whatsmeow.Client {
	deviceStore := cm.container.NewDevice()
	client := whatsmeow.NewClient(deviceStore, cm.log)
	cm.configureAutoReconnect(client, "")
	wrapped := &liveWAClient{Client: client}
	cm.setupEventHandler(wrapped)
	return client
}

func (cm *ClientManager) setupEventHandler(client waClient) {
	client.AddEventHandler(func(evt interface{}) {
		cm.handleWhatsAppEvent(client, evt)
	})
}

func (cm *ClientManager) handleWhatsAppEvent(client waClient, evt interface{}) {
	storeID := client.StoreID()
	switch e := evt.(type) {
	case *events.Connected:
		if storeID != nil {
			cm.log.Infof("Client %s connected to WhatsApp", storeID.User)
		}
	case *events.LoggedOut:
		if storeID == nil {
			return
		}
		reason := fmt.Sprintf("OnConnect=%v Reason=%v", e.OnConnect, e.Reason)
		cm.handleRuntimeDisconnect(storeID.User, "logged out: "+reason, true, true)
	case *events.ClientOutdated:
		if storeID != nil {
			cm.handleRuntimeDisconnect(storeID.User, "client outdated (405); waiting for updated deployment image", false, false)
		} else {
			cm.log.Errorf("Auth client outdated (405); update whatsmeow and rebuild the deployment image")
		}
	case *events.KeepAliveTimeout:
		if storeID != nil {
			if e.ErrorCount <= 1 {
				cm.log.Warnf("Client %s keepalive timeout (count=%d, last_success=%v)", storeID.User, e.ErrorCount, e.LastSuccess)
			} else {
				cm.log.Debugf("Client %s keepalive timeout (count=%d, last_success=%v)", storeID.User, e.ErrorCount, e.LastSuccess)
			}
		}
	case *events.KeepAliveRestored:
		if storeID != nil {
			cm.log.Infof("Client %s keepalive restored", storeID.User)
		}
	case *events.StreamReplaced:
		if storeID != nil {
			cm.handleRuntimeDisconnect(storeID.User, "stream replaced (another device connected with same session)", true, true)
		}
	case *events.TemporaryBan:
		if storeID != nil {
			cm.log.Errorf("Client %s temporarily banned: %s", storeID.User, e.String())
		}
	}
}

func (cm *ClientManager) removeClient(user string) {
	cm.mu.Lock()
	delete(cm.clients, user)
	delete(cm.groupsCache, user)
	delete(cm.contactsCache, user)
	cm.mu.Unlock()
}

func (cm *ClientManager) handleRuntimeDisconnect(user string, reason string, remove bool, isLoggedOut bool) {
	if remove {
		cm.removeClient(user)
	}
	cm.log.Warnf("Client %s runtime disconnected: %s", user, reason)
	if isLoggedOut {
		cm.triggerOnUnlink(user)
	}
}

func (cm *ClientManager) configureAutoReconnect(client *whatsmeow.Client, reconnectUser string) {
	client.EnableAutoReconnect = true
	client.AutoReconnectHook = func(err error) bool {
		user := reconnectUser
		if user == "" && client.Store != nil && client.Store.ID != nil {
			user = client.Store.ID.User
		}
		if isClientOutdatedConnectError(err) {
			if user != "" {
				cm.handleRuntimeDisconnect(user, "client outdated (405); waiting for updated deployment image", false, false)
			} else {
				cm.log.Errorf("Client hit 405 ClientOutdated; stopping reconnect until deployment is updated")
			}
			return false
		}
		cm.log.Debugf("Auto-reconnect failed for user=%q: %v", user, err)
		return true
	}
}

func (cm *ClientManager) newDeviceClient(device *waStore.Device, reconnectUser string) waClient {
	if cm.clientFactory != nil {
		return cm.clientFactory(device)
	}
	client := whatsmeow.NewClient(device, cm.log)
	client.InitialAutoReconnect = true
	cm.configureAutoReconnect(client, reconnectUser)
	return &liveWAClient{Client: client}
}

func (cm *ClientManager) getAllDevices(ctx context.Context) ([]*waStore.Device, error) {
	if cm.devicesFn != nil {
		return cm.devicesFn(ctx)
	}
	return cm.container.GetAllDevices(ctx)
}

func (cm *ClientManager) LoadAllClients() error {
	devices, err := cm.getAllDevices(context.Background())
	if err != nil {
		return err
	}

	for _, device := range devices {
		client := cm.newDeviceClient(device, "")
		cm.setupEventHandler(client)
		if device.ID != nil {
			cm.mu.Lock()
			cm.clients[device.ID.User] = client
			delete(cm.groupsCache, device.ID.User)
			delete(cm.contactsCache, device.ID.User)
			cm.mu.Unlock()
		}
		if err := client.Connect(); err != nil {
			continue
		}
	}

	return nil
}

func (cm *ClientManager) LoadClient(user string) error {
	user = strings.TrimSpace(user)
	if user == "" {
		return nil
	}

	devices, err := cm.getAllDevices(context.Background())
	if err != nil {
		return err
	}

	for _, device := range devices {
		if device.ID == nil || device.ID.User != user {
			continue
		}

		client := cm.newDeviceClient(device, user)
		cm.setupEventHandler(client)
		cm.mu.Lock()
		cm.clients[user] = client
		delete(cm.groupsCache, user)
		delete(cm.contactsCache, user)
		cm.mu.Unlock()

		if err := client.Connect(); err != nil {
			return err
		}
		return nil
	}

	return fmt.Errorf("client session not found for %s", user)
}

func (cm *ClientManager) EnsureClient(user string) error {
	user = strings.TrimSpace(user)
	if user == "" {
		return nil
	}

	cm.mu.RLock()
	client, ok := cm.clients[user]
	cm.mu.RUnlock()
	if ok && client != nil {
		if client.IsConnected() {
			return nil
		}
		cm.log.Debugf("Client %s is disconnected; waiting for whatsmeow auto-reconnect", user)
		return nil
	}

	cm.log.Warnf("Client %s missing from runtime map, reloading stored WhatsApp session", user)
	return cm.LoadClient(user)
}

func (cm *ClientManager) SendMessage(jid string, target string, message string) error {
	cm.mu.RLock()
	client, ok := cm.clients[jid]
	cm.mu.RUnlock()
	if !ok || client == nil {
		return fmt.Errorf("client not found for JID: %s", jid)
	}

	if !client.IsConnected() {
		return fmt.Errorf("client %s is not connected", jid)
	}

	if !strings.Contains(target, "@") {
		if strings.Contains(target, "-") {
			target = target + "@g.us"
		} else {
			target = target + "@s.whatsapp.net"
		}
	}

	targetJID, err := types.ParseJID(target)
	if err != nil {
		return err
	}

	msg := &waE2E.Message{
		Conversation: proto.String(message),
	}

	ctx := context.Background()
	if cm.sendTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cm.sendTimeout)
		defer cancel()
	}

	typingCtx, typingCancel := context.WithTimeout(context.Background(), 10*time.Second)
	_ = client.SendChatPresence(typingCtx, targetJID, types.ChatPresenceComposing, types.ChatPresenceMediaText)
	typingCancel()

	typingDurationSec := len(message) / 25
	if typingDurationSec < 2 {
		typingDurationSec = 2
	} else if typingDurationSec > 8 {
		typingDurationSec = 8
	}
	cm.sleep(time.Duration(typingDurationSec) * time.Second)

	_, err = client.SendMessage(ctx, targetJID, msg)

	availCtx, availCancel := context.WithTimeout(context.Background(), 5*time.Second)
	_ = client.SendPresence(availCtx, types.PresenceAvailable)
	availCancel()

	return err
}

func (cm *ClientManager) AddClient(client *whatsmeow.Client) {
	if client != nil && client.Store != nil && client.Store.ID != nil {
		cm.mu.Lock()
		cm.clients[client.Store.ID.User] = &liveWAClient{Client: client}
		delete(cm.groupsCache, client.Store.ID.User)
		delete(cm.contactsCache, client.Store.ID.User)
		cm.mu.Unlock()
	}
}

func (cm *ClientManager) SendPresenceState(ctx context.Context, jid string, available bool) error {
	cm.mu.RLock()
	client, ok := cm.clients[jid]
	cm.mu.RUnlock()
	if !ok || client == nil {
		return fmt.Errorf("client not found for JID: %s", jid)
	}

	if !client.IsConnected() {
		return fmt.Errorf("client %s is not connected", jid)
	}

	if ctx == nil {
		ctx = context.Background()
	}
	if cm.sendTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cm.sendTimeout)
		defer cancel()
	}

	presence := types.PresenceUnavailable
	if available {
		presence = types.PresenceAvailable
	}
	return client.SendPresence(ctx, presence)
}

func (cm *ClientManager) Logout(jid string) error {
	cm.mu.RLock()
	client, ok := cm.clients[jid]
	cm.mu.RUnlock()
	if !ok || client == nil {
		return fmt.Errorf("client not found for JID: %s", jid)
	}

	logoutErr := client.Logout(context.Background())
	cm.removeClient(jid)
	cm.triggerOnUnlink(jid)
	if logoutErr != nil {
		return logoutErr
	}
	return nil
}

type GroupInfo struct {
	JID  string `json:"jid"`
	Name string `json:"name"`
}

func (cm *ClientManager) GetJoinedGroups(jid string) ([]GroupInfo, error) {
	cm.mu.RLock()
	client, ok := cm.clients[jid]
	cacheEntry, hasCache := cm.groupsCache[jid]
	cacheTTL := cm.cacheTTL
	queryTimeout := cm.queryTimeout
	cm.mu.RUnlock()
	if !ok || client == nil {
		return nil, fmt.Errorf("client not found for JID: %s", jid)
	}

	if !client.IsConnected() {
		return nil, fmt.Errorf("client %s is not connected", jid)
	}

	now := time.Now()
	if cacheTTL > 0 && hasCache && cacheEntry.expiresAt.After(now) {
		return cloneSlice(cacheEntry.data), nil
	}

	ctx := context.Background()
	if queryTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, queryTimeout)
		defer cancel()
	}

	groups, err := client.GetJoinedGroups(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]GroupInfo, 0, len(groups))
	for _, g := range groups {
		result = append(result, GroupInfo{
			JID:  g.JID.String(),
			Name: g.Name,
		})
	}

	if cacheTTL > 0 {
		cm.mu.Lock()
		cm.groupsCache[jid] = groupCacheEntry{
			data:      result,
			expiresAt: time.Now().Add(cacheTTL),
		}
		cm.mu.Unlock()
	}

	return result, nil
}

type ContactInfo struct {
	JID  string `json:"jid"`
	Name string `json:"name"`
}

func (cm *ClientManager) GetContacts(jid string) ([]ContactInfo, error) {
	cm.mu.RLock()
	client, ok := cm.clients[jid]
	cacheEntry, hasCache := cm.contactsCache[jid]
	cacheTTL := cm.cacheTTL
	queryTimeout := cm.queryTimeout
	cm.mu.RUnlock()
	if !ok || client == nil {
		return nil, fmt.Errorf("client not found for JID: %s", jid)
	}

	if !client.IsConnected() {
		cm.log.Warnf("Client %s is not connected, contacts from local store may be stale", jid)
	}

	now := time.Now()
	if cacheTTL > 0 && hasCache && cacheEntry.expiresAt.After(now) {
		return cloneSlice(cacheEntry.data), nil
	}

	ctx := context.Background()
	if queryTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, queryTimeout)
		defer cancel()
	}

	contacts, err := client.GetAllContacts(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]ContactInfo, 0, len(contacts))
	for contactJID, info := range contacts {
		if contactJID.Server != "s.whatsapp.net" {
			continue
		}
		name := info.PushName
		if name == "" {
			name = info.FullName
		}
		if name == "" {
			name = contactJID.User
		}
		result = append(result, ContactInfo{
			JID:  contactJID.User,
			Name: name,
		})
	}

	slices.SortFunc(result, func(a, b ContactInfo) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})

	if cacheTTL > 0 {
		cm.mu.Lock()
		cm.contactsCache[jid] = contactCacheEntry{
			data:      result,
			expiresAt: time.Now().Add(cacheTTL),
		}
		cm.mu.Unlock()
	}

	return result, nil
}

func (cm *ClientManager) GetLinkQR(client *whatsmeow.Client) (<-chan whatsmeow.QRChannelItem, error) {
	return cm.getLinkQR(&liveWAClient{Client: client})
}

func (cm *ClientManager) getLinkQR(client waClient) (<-chan whatsmeow.QRChannelItem, error) {
	if client.StoreID() == nil {
		qrChan, err := client.GetQRChannel(context.Background())
		if err != nil {
			return nil, err
		}
		if err := client.Connect(); err != nil {
			return nil, err
		}
		return qrChan, nil
	}
	return nil, fmt.Errorf("client already has an ID")
}

func (cm *ClientManager) GetLinkCode(client *whatsmeow.Client, phone string) (string, error) {
	return cm.getLinkCode(&liveWAClient{Client: client}, phone)
}

func (cm *ClientManager) getLinkCode(client waClient, phone string) (string, error) {
	if client.StoreID() == nil {
		if err := client.Connect(); err != nil {
			return "", err
		}

		code, err := client.PairPhone(context.Background(), phone, true, whatsmeow.PairClientChrome, "Chrome (Windows)")
		if err != nil {
			return "", err
		}
		return code, nil
	}
	return "", fmt.Errorf("client already has an ID")
}

func durationFromEnv(key string, fallback int, unit time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return time.Duration(fallback) * unit
	}
	val, err := strconv.Atoi(raw)
	if err != nil || val < 0 {
		return time.Duration(fallback) * unit
	}
	return time.Duration(val) * unit
}

func isClientOutdatedConnectError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "405") || strings.Contains(msg, "client outdated") || strings.Contains(msg, "client is out of date")
}

func (cm *ClientManager) IsConnected(jid string) bool {
	cm.mu.RLock()
	client, ok := cm.clients[jid]
	cm.mu.RUnlock()
	return ok && client != nil && client.IsConnected()
}

func (cm *ClientManager) SendDelay() time.Duration {
	return cm.sendDelay
}

func cloneSlice[T any](in []T) []T {
	if len(in) == 0 {
		return []T{}
	}
	out := make([]T, len(in))
	copy(out, in)
	return out
}

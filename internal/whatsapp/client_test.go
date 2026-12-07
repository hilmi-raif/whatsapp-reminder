package whatsapp

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	waStore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
)

type fakeWAClient struct {
	connected    bool
	storeID      *types.JID
	connectErr   error
	sendErr      error
	logoutErr    error
	presenceErr  error
	groups       []*types.GroupInfo
	groupsErr    error
	contacts     map[types.JID]types.ContactInfo
	contactsErr  error
	qrChan       chan whatsmeow.QRChannelItem
	qrErr        error
	pairCode     string
	pairErr      error
	sentTo       []types.JID
	sentMsgs     []string
	presences    []types.Presence
	chatPresence []types.ChatPresence
	handlers     []whatsmeow.EventHandler
	disconnected bool
}

func (f *fakeWAClient) IsConnected() bool { return f.connected }
func (f *fakeWAClient) Connect() error    { return f.connectErr }
func (f *fakeWAClient) Disconnect()       { f.disconnected = true }
func (f *fakeWAClient) SendMessage(_ context.Context, to types.JID, msg *waE2E.Message, _ ...whatsmeow.SendRequestExtra) (whatsmeow.SendResponse, error) {
	f.sentTo = append(f.sentTo, to)
	if msg != nil && msg.Conversation != nil {
		f.sentMsgs = append(f.sentMsgs, *msg.Conversation)
	}
	return whatsmeow.SendResponse{}, f.sendErr
}
func (f *fakeWAClient) SendChatPresence(_ context.Context, _ types.JID, state types.ChatPresence, _ types.ChatPresenceMedia) error {
	f.chatPresence = append(f.chatPresence, state)
	return nil
}
func (f *fakeWAClient) SendPresence(_ context.Context, state types.Presence) error {
	f.presences = append(f.presences, state)
	return f.presenceErr
}
func (f *fakeWAClient) Logout(_ context.Context) error { return f.logoutErr }
func (f *fakeWAClient) GetJoinedGroups(_ context.Context) ([]*types.GroupInfo, error) {
	return f.groups, f.groupsErr
}
func (f *fakeWAClient) GetQRChannel(_ context.Context) (<-chan whatsmeow.QRChannelItem, error) {
	return f.qrChan, f.qrErr
}
func (f *fakeWAClient) PairPhone(_ context.Context, _ string, _ bool, _ whatsmeow.PairClientType, _ string) (string, error) {
	return f.pairCode, f.pairErr
}
func (f *fakeWAClient) StoreID() *types.JID { return f.storeID }
func (f *fakeWAClient) GetAllContacts(_ context.Context) (map[types.JID]types.ContactInfo, error) {
	return f.contacts, f.contactsErr
}
func (f *fakeWAClient) AddEventHandler(h whatsmeow.EventHandler) uint32 {
	f.handlers = append(f.handlers, h)
	return uint32(len(f.handlers))
}

func newTestClientManager(t *testing.T) *ClientManager {
	t.Helper()
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "whatsapp-reminder.db"))
	t.Setenv("WA_LOG_LEVEL", "ERROR")
	cm, err := NewClientManager()
	if err != nil {
		t.Fatalf("NewClientManager: %v", err)
	}
	t.Cleanup(func() { _ = cm.Close() })
	cm.sleepFn = func(time.Duration) {}
	return cm
}

func TestIsClientOutdatedConnectError(t *testing.T) {
	if isClientOutdatedConnectError(nil) {
		t.Fatal("expected nil error to be false")
	}
	for _, err := range []error{
		errors.New("Client outdated (405) connect failure"),
		errors.New("server returned 405"),
		errors.New("client is out of date"),
	} {
		if !isClientOutdatedConnectError(err) {
			t.Fatalf("isClientOutdatedConnectError(%q) = false, want true", err.Error())
		}
	}
}

func TestRuntimeDisconnectRemovesOnlyRuntimeClient(t *testing.T) {
	cm := &ClientManager{
		clients:       make(map[string]waClient),
		groupsCache:   make(map[string]groupCacheEntry),
		contactsCache: make(map[string]contactCacheEntry),
		log:           waLog.Noop,
	}

	cm.clients["628123456789"] = &fakeWAClient{}
	unlinkedUser := ""
	cm.SetOnUnlink(func(user string) {
		unlinkedUser = user
	})
	cm.handleRuntimeDisconnect("628123456789", "logged_out", true, true)

	if _, ok := cm.clients["628123456789"]; ok {
		t.Fatal("runtime disconnect did not remove client")
	}
	if unlinkedUser != "628123456789" {
		t.Fatalf("expected unlinkedUser to be 628123456789, got %q", unlinkedUser)
	}
}

func TestEnsureClientDoesNotConnectExistingDisconnectedClient(t *testing.T) {
	cm := &ClientManager{
		clients:       make(map[string]waClient),
		groupsCache:   make(map[string]groupCacheEntry),
		contactsCache: make(map[string]contactCacheEntry),
		log:           waLog.Noop,
	}
	cm.clients["628123456789"] = &fakeWAClient{connected: false}

	if err := cm.EnsureClient("628123456789"); err != nil {
		t.Fatalf("EnsureClient() = %v, want nil while whatsmeow owns reconnect", err)
	}
	if err := cm.EnsureClient("  "); err != nil {
		t.Fatalf("EnsureClient(empty) = %v, want nil", err)
	}
}

func TestClientLifecycleAndEventHandling(t *testing.T) {
	cm := newTestClientManager(t)
	if cm.SendDelay() <= 0 {
		t.Fatal("expected positive default SendDelay")
	}
	authClient := cm.GetNewAuthClient()
	if authClient == nil {
		t.Fatal("expected non-nil auth client")
	}
	if !authClient.AutoReconnectHook(errors.New("transient")) {
		t.Fatal("expected auth client transient reconnect hook to return true")
	}
	if authClient.AutoReconnectHook(errors.New("405")) {
		t.Fatal("expected auth client 405 reconnect hook to return false")
	}

	jid := types.NewJID("628111222333", types.DefaultUserServer)
	fc := &fakeWAClient{connected: true, storeID: &jid}
	cm.setupEventHandler(fc)
	cm.mu.Lock()
	cm.clients[jid.User] = fc
	cm.mu.Unlock()

	if !cm.IsConnected(jid.User) {
		t.Fatal("expected IsConnected true")
	}
	if err := cm.EnsureClient(jid.User); err != nil {
		t.Fatalf("EnsureClient connected: %v", err)
	}

	for _, evt := range []interface{}{
		&events.Connected{},
		&events.KeepAliveTimeout{ErrorCount: 1},
		&events.KeepAliveTimeout{ErrorCount: 2},
		&events.KeepAliveRestored{},
		&events.TemporaryBan{},
		&events.ClientOutdated{},
	} {
		fc.handlers[0](evt)
	}

	unlinked := ""
	cm.SetOnUnlink(func(u string) { unlinked = u })
	fc.handlers[0](&events.StreamReplaced{})
	if unlinked != jid.User || cm.IsConnected(jid.User) {
		t.Fatalf("expected StreamReplaced to unlink %q", jid.User)
	}

	nilClient := &fakeWAClient{}
	cm.handleWhatsAppEvent(nilClient, &events.LoggedOut{})
	cm.handleWhatsAppEvent(nilClient, &events.ClientOutdated{})
	cm.handleWhatsAppEvent(fc, &events.LoggedOut{})
}

func TestSendMessagePresenceAndLogout(t *testing.T) {
	cm := newTestClientManager(t)
	jid := types.NewJID("628123", types.DefaultUserServer)
	fc := &fakeWAClient{connected: true, storeID: &jid}
	cm.clients[jid.User] = fc

	if err := cm.SendMessage("missing", "628999", "hi"); err == nil {
		t.Fatal("expected error for missing sender")
	}
	if err := cm.SendMessage(jid.User, "628999", "hi"); err != nil {
		t.Fatalf("SendMessage direct: %v", err)
	}
	if err := cm.SendMessage(jid.User, "120363-999", "group msg with longer typing calculation beyond fifty characters for test"); err != nil {
		t.Fatalf("SendMessage group: %v", err)
	}
	if len(fc.sentTo) != 2 || fc.sentTo[0].Server != "s.whatsapp.net" || fc.sentTo[1].Server != "g.us" {
		t.Fatalf("unexpected sent targets: %+v", fc.sentTo)
	}

	fc.connected = false
	if err := cm.SendMessage(jid.User, "628999", "hi"); err == nil {
		t.Fatal("expected error when disconnected")
	}
	if err := cm.SendPresenceState(context.Background(), jid.User, true); err == nil {
		t.Fatal("expected SendPresenceState error when disconnected")
	}

	fc.connected = true
	if err := cm.SendPresenceState(context.Background(), jid.User, true); err != nil {
		t.Fatalf("SendPresenceState available: %v", err)
	}
	if err := cm.SendPresenceState(context.Background(), jid.User, false); err != nil {
		t.Fatalf("SendPresenceState unavailable: %v", err)
	}
	if err := cm.SendPresenceState(context.Background(), "missing", true); err == nil {
		t.Fatal("expected SendPresenceState error for missing client")
	}

	if err := cm.Logout("missing"); err == nil {
		t.Fatal("expected Logout error for missing client")
	}
	fc.logoutErr = errors.New("logout fail")
	if err := cm.Logout(jid.User); err == nil {
		t.Fatal("expected Logout error propagation")
	}
	cm.clients[jid.User] = &fakeWAClient{connected: true}
	if err := cm.Logout(jid.User); err != nil {
		t.Fatalf("Logout success: %v", err)
	}
}

func TestGroupsContactsCachingAndLinkHelpers(t *testing.T) {
	cm := newTestClientManager(t)
	jid := types.NewJID("628555", types.DefaultUserServer)
	groupJID, _ := types.ParseJID("12036301-123@g.us")
	c1 := types.NewJID("6282", types.DefaultUserServer)
	c2 := types.NewJID("6281", types.DefaultUserServer)
	c3 := types.NewJID("6283", types.DefaultUserServer)
	groupContact := types.NewJID("12036301", "g.us")

	fc := &fakeWAClient{
		connected: true,
		storeID:   &jid,
		groups:    []*types.GroupInfo{{JID: groupJID, GroupName: types.GroupName{Name: "Family"}}},
		contacts: map[types.JID]types.ContactInfo{
			c1:           {PushName: "Zed"},
			c2:           {FullName: "Alpha"},
			c3:           {},
			groupContact: {PushName: "Ignored"},
		},
	}
	cm.clients[jid.User] = fc

	groups, err := cm.GetJoinedGroups(jid.User)
	if err != nil || len(groups) != 1 || groups[0].Name != "Family" {
		t.Fatalf("GetJoinedGroups: %+v err=%v", groups, err)
	}
	fc.groupsErr = errors.New("network")
	cachedGroups, err := cm.GetJoinedGroups(jid.User)
	if err != nil || len(cachedGroups) != 1 {
		t.Fatalf("expected cached groups, got %+v err=%v", cachedGroups, err)
	}

	contacts, err := cm.GetContacts(jid.User)
	if err != nil || len(contacts) != 3 || contacts[0].Name != "6283" || contacts[1].Name != "Alpha" || contacts[2].Name != "Zed" {
		t.Fatalf("unexpected GetContacts: %+v err=%v", contacts, err)
	}
	fc.contactsErr = errors.New("db err")
	cachedContacts, err := cm.GetContacts(jid.User)
	if err != nil || len(cachedContacts) != 3 {
		t.Fatalf("expected cached contacts, got %+v err=%v", cachedContacts, err)
	}

	if _, err := cm.GetJoinedGroups("missing"); err == nil {
		t.Fatal("expected error for missing groups client")
	}
	if _, err := cm.GetContacts("missing"); err == nil {
		t.Fatal("expected error for missing contacts client")
	}
	fc.connected = false
	if _, err := cm.GetJoinedGroups(jid.User); err == nil {
		t.Fatal("expected error for disconnected groups client")
	}

	linkClient := &fakeWAClient{
		qrChan:   make(chan whatsmeow.QRChannelItem),
		pairCode: "1234-5678",
	}
	if _, err := cm.getLinkQR(linkClient); err != nil {
		t.Fatalf("getLinkQR: %v", err)
	}
	if code, err := cm.getLinkCode(linkClient, "62812345678"); err != nil || code != "1234-5678" {
		t.Fatalf("getLinkCode: %q err=%v", code, err)
	}
	linkClient.storeID = &jid
	if _, err := cm.getLinkQR(linkClient); err == nil {
		t.Fatal("expected getLinkQR error when client already has ID")
	}
	if _, err := cm.getLinkCode(linkClient, "62812345678"); err == nil {
		t.Fatal("expected getLinkCode error when client already has ID")
	}

	dev := &waStore.Device{ID: &jid}
	cm.devicesFn = func(context.Context) ([]*waStore.Device, error) {
		return []*waStore.Device{dev, {}}, nil
	}
	cm.clientFactory = func(_ *waStore.Device) waClient {
		return &fakeWAClient{connected: true, storeID: &jid}
	}
	if err := cm.LoadAllClients(); err != nil {
		t.Fatalf("LoadAllClients: %v", err)
	}
	if err := cm.LoadClient("  "); err != nil {
		t.Fatalf("LoadClient empty: %v", err)
	}
	if err := cm.LoadClient("not-found"); err == nil {
		t.Fatal("expected LoadClient error for unknown user")
	}
	if err := cm.LoadClient(jid.User); err != nil {
		t.Fatalf("LoadClient: %v", err)
	}
	cm.devicesFn = func(context.Context) ([]*waStore.Device, error) {
		return nil, errors.New("db err")
	}
	if err := cm.LoadAllClients(); err == nil {
		t.Fatal("expected LoadAllClients error propagation")
	}
	if err := cm.LoadClient(jid.User); err == nil {
		t.Fatal("expected LoadClient error propagation")
	}

	live := &whatsmeow.Client{Store: &waStore.Device{ID: &jid}}
	cm.AddClient(live)
	if len(cloneSlice([]GroupInfo(nil))) != 0 {
		t.Fatal("expected empty clone slices for nil inputs")
	}

	t.Setenv("TEST_SEC", "15")
	if got := durationFromEnv("TEST_SEC", 5, time.Second); got != 15*time.Second {
		t.Fatalf("unexpected durationFromEnv sec: %v", got)
	}
	t.Setenv("TEST_SEC", "-1")
	if got := durationFromEnv("TEST_SEC", 5, time.Second); got != 5*time.Second {
		t.Fatalf("unexpected fallback durationFromEnv: %v", got)
	}
	t.Setenv("TEST_MS", "250")
	if got := durationFromEnv("TEST_MS", 10, time.Millisecond); got != 250*time.Millisecond {
		t.Fatalf("unexpected durationFromEnv ms: %v", got)
	}

	if parseWALogLevel("DEBUG") != slog.LevelDebug ||
		parseWALogLevel("INFO") != slog.LevelInfo ||
		parseWALogLevel("ERROR") != slog.LevelError ||
		parseWALogLevel("UNKNOWN") != slog.LevelWarn {
		t.Fatal("unexpected parseWALogLevel result")
	}
	subLog := newWALogger("wa", slog.LevelWarn).Sub("sub")
	subLog.Debugf("ignored")
	subLog.Infof("ignored")
	subLog.Warnf("warn %d", 1)
	subLog.Errorf("err %d", 2)

	var emptyLive liveWAClient
	if emptyLive.StoreID() != nil {
		t.Fatal("expected nil StoreID on empty liveWAClient")
	}
	cm.clients[jid.User] = &fakeWAClient{connected: true, sendErr: errors.New("send err")}
	if err := cm.SendMessage(jid.User, "bad@jid@extra", "hi"); err == nil {
		t.Fatal("expected parse JID error")
	}
	if err := cm.SendMessage(jid.User, "628123", "hi"); err == nil {
		t.Fatal("expected SendMessage error propagation")
	}

	errQR := &fakeWAClient{qrErr: errors.New("qr fail")}
	if _, err := cm.getLinkQR(errQR); err == nil {
		t.Fatal("expected getLinkQR error")
	}
	errConnQR := &fakeWAClient{qrChan: make(chan whatsmeow.QRChannelItem), connectErr: errors.New("conn fail")}
	if _, err := cm.getLinkQR(errConnQR); err == nil {
		t.Fatal("expected getLinkQR connect error")
	}
	if _, err := cm.getLinkCode(&fakeWAClient{connectErr: errors.New("conn fail")}, "6281"); err == nil {
		t.Fatal("expected getLinkCode connect error")
	}
	if _, err := cm.getLinkCode(&fakeWAClient{pairErr: errors.New("pair fail")}, "6281"); err == nil {
		t.Fatal("expected getLinkCode pair error")
	}

	cm.clientFactory = nil
	realClient := cm.newDeviceClient(&waStore.Device{}, "").(*liveWAClient).Client
	if realClient.AutoReconnectHook(errors.New("405")) {
		t.Fatal("expected unknown client 405 hook to return false")
	}
	if !realClient.AutoReconnectHook(errors.New("transient")) {
		t.Fatal("expected unknown client transient hook to return true")
	}
	realNamed := cm.newDeviceClient(&waStore.Device{ID: &jid}, jid.User).(*liveWAClient).Client
	if realNamed.AutoReconnectHook(errors.New("405")) {
		t.Fatal("expected named client 405 hook to return false")
	}
	if !realNamed.AutoReconnectHook(errors.New("transient")) {
		t.Fatal("expected named client transient hook to return true")
	}
}

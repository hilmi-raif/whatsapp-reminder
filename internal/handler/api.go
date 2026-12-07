package handler

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hilmi-raif/whatsapp-reminder/internal/store"
	"github.com/hilmi-raif/whatsapp-reminder/internal/whatsapp"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
	"github.com/skip2/go-qrcode"
	"go.mau.fi/whatsmeow"
)

const (
	maxJSONBodyBytes      int64 = 1 << 20
	maxMessageChars             = 4000
	settingWALogoutReason       = "wa_logout_reason"
)

type APIError struct {
	Error   string            `json:"error"`
	Details map[string]string `json:"details,omitempty"`
}

func WriteJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func WriteError(w http.ResponseWriter, status int, message string, details map[string]string) {
	WriteJSON(w, status, APIError{Error: message, Details: details})
}

var reminderCronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

var (
	waDirectNumberPattern = regexp.MustCompile(`^\d{6,15}$`)
	waGroupPattern        = regexp.MustCompile(`^\d+-\d+(@g\.us)?$`)
	waJIDPattern          = regexp.MustCompile(`^\d+@(s\.whatsapp\.net|g\.us|broadcast)$`)
)

type WAManager interface {
	IsConnected(jid string) bool
	GetJoinedGroups(jid string) ([]whatsapp.GroupInfo, error)
	GetContacts(jid string) ([]whatsapp.ContactInfo, error)
	Logout(jid string) error
	GetNewAuthClient() *whatsmeow.Client
	GetLinkQR(client *whatsmeow.Client) (<-chan whatsmeow.QRChannelItem, error)
	GetLinkCode(client *whatsmeow.Client, phone string) (string, error)
	AddClient(client *whatsmeow.Client)
}

type APIHandler struct {
	Store       *store.SQLiteStore
	WaMgr       WAManager
	LinkLimiter chan struct{}
}

type reminderInput struct {
	Message    string `json:"message"`
	TargetWa   string `json:"target_wa"`
	Recurrence string `json:"recurrence"`
	MaxRuns    *int   `json:"max_runs"`
}

func parseReminderInput(w http.ResponseWriter, r *http.Request) (reminderInput, time.Time, bool) {
	var req reminderInput
	if !DecodeJSONBody(w, r, &req) {
		return req, time.Time{}, false
	}

	req.Message = strings.TrimSpace(req.Message)
	req.TargetWa = strings.TrimSpace(req.TargetWa)
	req.Recurrence = strings.TrimSpace(req.Recurrence)

	if req.MaxRuns != nil && *req.MaxRuns < 0 {
		WriteError(w, http.StatusBadRequest, "Max runs cannot be negative", map[string]string{"field": "max_runs"})
		return req, time.Time{}, false
	}

	normalizedTargets, err := normalizeReminderTargets(req.TargetWa)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid target format", map[string]string{"field": "target_wa", "detail": err.Error()})
		return req, time.Time{}, false
	}
	req.TargetWa = normalizedTargets

	if req.Message == "" {
		WriteError(w, http.StatusBadRequest, "Message is required", map[string]string{"field": "message"})
		return req, time.Time{}, false
	}
	if len([]rune(req.Message)) > maxMessageChars {
		WriteError(w, http.StatusBadRequest, "Message is too long", map[string]string{"field": "message"})
		return req, time.Time{}, false
	}
	if req.Recurrence == "" {
		WriteError(w, http.StatusBadRequest, "Recurrence is required", map[string]string{"field": "recurrence"})
		return req, time.Time{}, false
	}
	if strings.HasPrefix(req.Recurrence, "plugin:") {
		WriteError(w, http.StatusBadRequest, "Plugin recurrence is not supported", map[string]string{"field": "recurrence"})
		return req, time.Time{}, false
	}

	nextRun, err := nextScheduledTime(req.Recurrence, time.Now())
	if err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid cron expression", map[string]string{"field": "recurrence"})
		return req, time.Time{}, false
	}
	return req, nextRun, true
}

func (h *APIHandler) CreateReminder(w http.ResponseWriter, r *http.Request) {
	req, nextRun, ok := parseReminderInput(w, r)
	if !ok {
		return
	}

	maxRunsVal := 0
	if req.MaxRuns != nil {
		maxRunsVal = *req.MaxRuns
	}

	target := req.TargetWa
	if target == "" {
		target = h.Store.GetWANumber()
	}

	rem := store.Reminder{
		ID:          uuid.Must(uuid.NewV7()),
		Message:     req.Message,
		TargetWa:    target,
		Recurrence:  req.Recurrence,
		ScheduledAt: nextRun,
		IsActive:    true,
		MaxRuns:     maxRunsVal,
	}

	if err := h.Store.CreateReminder(rem); err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to create reminder", nil)
		return
	}

	WriteJSON(w, http.StatusCreated, rem)
}

func (h *APIHandler) ListReminders(w http.ResponseWriter, r *http.Request) {
	cursorStr := r.URL.Query().Get("cursor")
	limitStr := r.URL.Query().Get("limit")
	sortBy := r.URL.Query().Get("sortBy")
	sortOrder := r.URL.Query().Get("order")
	search := r.URL.Query().Get("search")

	limit := 50
	if l, err := strconv.Atoi(limitStr); err == nil && l > 0 && l <= 100 {
		limit = l
	}

	var cursor *uuid.UUID
	if cursorStr != "" {
		parsed, err := uuid.Parse(cursorStr)
		if err == nil {
			cursor = &parsed
		}
	}

	etag := remindersListETag(h.Store.Version(), cursorStr, limit, search, sortBy, sortOrder)
	if match := r.Header.Get("If-None-Match"); match == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	rems, nextCursor, total := h.Store.GetReminders(cursor, limit, search, sortBy, sortOrder)

	w.Header().Set("ETag", etag)

	response := map[string]interface{}{
		"data":        rems,
		"next_cursor": nextCursor,
		"total":       total,
	}

	WriteJSON(w, http.StatusOK, response)
}

func (h *APIHandler) DeleteReminder(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid ID", map[string]string{"field": "id"})
		return
	}

	err = h.Store.DeleteReminder(id)
	if err != nil {
		if errors.Is(err, store.ErrReminderNotFound) {
			WriteError(w, http.StatusNotFound, "Reminder not found", nil)
			return
		}
		WriteError(w, http.StatusInternalServerError, "Failed to delete reminder", nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *APIHandler) DeleteAllReminders(w http.ResponseWriter, r *http.Request) {
	err := h.Store.DeleteAllReminders()
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to delete reminders", nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *APIHandler) UpdateReminder(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid ID", map[string]string{"field": "id"})
		return
	}

	req, nextRun, ok := parseReminderInput(w, r)
	if !ok {
		return
	}

	existing, err := h.Store.GetReminder(id)
	if err != nil {
		if errors.Is(err, store.ErrReminderNotFound) {
			WriteError(w, http.StatusNotFound, "Reminder not found", nil)
			return
		}
		WriteError(w, http.StatusInternalServerError, "Failed to get reminder", nil)
		return
	}

	maxRunsVal := existing.MaxRuns
	if req.MaxRuns != nil {
		maxRunsVal = *req.MaxRuns
	}

	updated := store.Reminder{
		ID:          id,
		Message:     req.Message,
		TargetWa:    req.TargetWa,
		Recurrence:  req.Recurrence,
		ScheduledAt: nextRun,
		IsActive:    existing.IsActive,
		MaxRuns:     maxRunsVal,
		RunCount:    existing.RunCount,
	}

	if err := h.Store.UpdateReminder(id, updated); err != nil {
		if errors.Is(err, store.ErrReminderNotFound) {
			WriteError(w, http.StatusNotFound, "Reminder not found", nil)
			return
		}
		WriteError(w, http.StatusInternalServerError, "Failed to update reminder", nil)
		return
	}

	WriteJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (h *APIHandler) ToggleReminder(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "Invalid ID", map[string]string{"field": "id"})
		return
	}

	rem, err := h.Store.ToggleReminderActive(id)
	if err != nil {
		if errors.Is(err, store.ErrReminderNotFound) {
			WriteError(w, http.StatusNotFound, "Reminder not found", nil)
			return
		}
		if errors.Is(err, store.ErrInvalidRecurrence) {
			WriteError(w, http.StatusBadRequest, "Invalid cron expression", map[string]string{"field": "recurrence"})
			return
		}
		WriteError(w, http.StatusInternalServerError, "Failed to toggle reminder", nil)
		return
	}
	WriteJSON(w, http.StatusOK, rem)
}

func (h *APIHandler) ListGroups(w http.ResponseWriter, r *http.Request) {
	waNumber := h.Store.GetWANumber()
	if waNumber == "" {
		if os.Getenv("DEV_DUMMY_WA") == "true" {
			time.Sleep(500 * time.Millisecond)
			WriteJSON(w, http.StatusOK, []whatsapp.GroupInfo{
				{JID: "120363011122334455@g.us", Name: "Family Group"},
				{JID: "120363044556677889@g.us", Name: "Engineering Standup"},
				{JID: "120363099887766554@g.us", Name: "Homelab Alerts"},
				{JID: "120363077889900112@g.us", Name: "Arisan RT 04"},
				{JID: "120363055443322110@g.us", Name: "Project ReminderIn Dev"},
				{JID: "120363066778899001@g.us", Name: "Weekend Badminton"},
			})
			return
		}
		WriteJSON(w, http.StatusOK, []interface{}{})
		return
	}

	groups, err := h.WaMgr.GetJoinedGroups(waNumber)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}

	WriteJSON(w, http.StatusOK, groups)
}

func (h *APIHandler) ListContacts(w http.ResponseWriter, r *http.Request) {
	waNumber := h.Store.GetWANumber()
	if waNumber == "" {
		if os.Getenv("DEV_DUMMY_WA") == "true" {
			time.Sleep(500 * time.Millisecond)
			WriteJSON(w, http.StatusOK, []whatsapp.ContactInfo{
				{JID: "6281122334455@s.whatsapp.net", Name: "Budi Santoso"},
				{JID: "6281298765432@s.whatsapp.net", Name: "Siti Aminah"},
				{JID: "6281344556677@s.whatsapp.net", Name: "Andi Wijaya"},
				{JID: "6281566778899@s.whatsapp.net", Name: "Dewi Lestari"},
				{JID: "6281788990011@s.whatsapp.net", Name: "Rizky Pratama"},
				{JID: "6281900112233@s.whatsapp.net", Name: "Ibu Rumah"},
			})
			return
		}
		WriteJSON(w, http.StatusOK, []interface{}{})
		return
	}

	contacts, err := h.WaMgr.GetContacts(waNumber)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}

	WriteJSON(w, http.StatusOK, contacts)
}

func (h *APIHandler) GetWAStatus(w http.ResponseWriter, r *http.Request) {
	waNumber := h.Store.GetWANumber()
	if waNumber == "" {
		resp := map[string]interface{}{"status": "not_linked"}
		if os.Getenv("DEV_DUMMY_WA") == "true" {
			resp["dummy_directory"] = true
		}
		WriteJSON(w, http.StatusOK, resp)
		return
	}

	if !h.WaMgr.IsConnected(waNumber) {
		WriteJSON(w, http.StatusOK, map[string]string{"status": "disconnected", "number": waNumber})
		return
	}

	WriteJSON(w, http.StatusOK, map[string]string{"status": "connected", "number": waNumber})
}

func (h *APIHandler) GetWAHealth(w http.ResponseWriter, r *http.Request) {
	waNumber := h.Store.GetWANumber()
	logoutReason := h.Store.GetSetting(settingWALogoutReason)
	connected := false
	if waNumber != "" {
		connected = h.WaMgr.IsConnected(waNumber)
	}
	WriteJSON(w, http.StatusOK, map[string]interface{}{
		"number":        waNumber,
		"connected":     connected,
		"logout_reason": logoutReason,
	})
}

func (h *APIHandler) UnlinkWA(w http.ResponseWriter, r *http.Request) {
	waNumber := h.Store.GetWANumber()
	if waNumber == "" {
		WriteError(w, http.StatusBadRequest, "not linked", nil)
		return
	}

	_ = h.WaMgr.Logout(waNumber)
	if err := h.Store.UpdateWANumber(""); err != nil {
		WriteError(w, http.StatusInternalServerError, "failed to unlink whatsapp", nil)
		return
	}
	_ = h.Store.DeleteSetting(settingWALogoutReason)
	w.WriteHeader(http.StatusNoContent)
}

func (h *APIHandler) replaceLinkedWANumber(newNumber string) error {
	oldNumber := h.Store.GetWANumber()
	if err := h.Store.UpdateWANumber(newNumber); err != nil {
		return err
	}
	_ = h.Store.DeleteSetting(settingWALogoutReason)
	if oldNumber != "" && oldNumber != newNumber {
		_ = h.WaMgr.Logout(oldNumber)
	}
	return nil
}

func (h *APIHandler) prepareLinkStream(w http.ResponseWriter) (http.Flusher, bool) {
	if !h.acquireLinkSlot() {
		WriteError(w, http.StatusTooManyRequests, "Too many active link sessions", nil)
		return nil, false
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	flusher, ok := w.(http.Flusher)
	if !ok {
		h.releaseLinkSlot()
		WriteError(w, http.StatusInternalServerError, "streaming unsupported", nil)
		return nil, false
	}
	return flusher, true
}

func (h *APIHandler) GetQR(w http.ResponseWriter, r *http.Request) {
	flusher, ok := h.prepareLinkStream(w)
	if !ok {
		return
	}
	defer h.releaseLinkSlot()

	client := h.WaMgr.GetNewAuthClient()
	linked := false
	defer func() {
		if !linked {
			client.Disconnect()
		}
	}()

	qrChan, err := h.WaMgr.GetLinkQR(client)
	if err != nil {
		sendSSE(w, flusher, map[string]string{"type": "error", "message": err.Error()})
		return
	}

	if h.handleQRChannelEvents(r.Context(), w, flusher, qrChan, func() (string, bool) {
		if client.Store.ID == nil {
			return "", false
		}
		return client.Store.ID.User, true
	}, func() {
		h.WaMgr.AddClient(client)
	}) {
		linked = true
	}
}

func (h *APIHandler) handleQRChannelEvents(
	ctx context.Context,
	w http.ResponseWriter,
	flusher http.Flusher,
	qrChan <-chan whatsmeow.QRChannelItem,
	resolveUser func() (string, bool),
	onLinked func(),
) bool {
	for {
		select {
		case <-ctx.Done():
			return false
		case evt, ok := <-qrChan:
			if !ok {
				return false
			}
			switch evt.Event {
			case "code":
				qrImage, err := qrCodeDataURI(evt.Code)
				if err != nil {
					sendSSE(w, flusher, map[string]string{"type": "error", "message": "failed to render qr"})
					return false
				}
				sendSSE(w, flusher, map[string]string{"type": "qr", "image": qrImage, "code": evt.Code})
			case "success":
				waNumber, hasID := resolveUser()
				if !hasID {
					sendSSE(w, flusher, map[string]string{"type": "error", "message": "missing linked account"})
					return false
				}
				if err := h.replaceLinkedWANumber(waNumber); err != nil {
					sendSSE(w, flusher, map[string]string{"type": "error", "message": "failed to save linked number"})
					return false
				}
				onLinked()
				sendSSE(w, flusher, map[string]string{"type": "success", "number": waNumber})
				return true
			case "error", "timeout":
				sendSSE(w, flusher, map[string]string{"type": "error", "message": evt.Event})
				return false
			}
		}
	}
}

func (h *APIHandler) GetPairCode(w http.ResponseWriter, r *http.Request) {
	flusher, ok := h.prepareLinkStream(w)
	if !ok {
		return
	}
	defer h.releaseLinkSlot()

	phone := normalizePhone(r.URL.Query().Get("phone"))
	if len(phone) < 8 || len(phone) > 20 {
		sendSSE(w, flusher, map[string]string{"type": "error", "message": "Phone number required"})
		return
	}

	client := h.WaMgr.GetNewAuthClient()
	linked := false
	defer func() {
		if !linked {
			client.Disconnect()
		}
	}()

	ch, err := client.GetQRChannel(r.Context())
	if err != nil {
		sendSSE(w, flusher, map[string]string{"type": "error", "message": err.Error()})
		return
	}

	code, err := h.WaMgr.GetLinkCode(client, phone)
	if err != nil {
		sendSSE(w, flusher, map[string]string{"type": "error", "message": err.Error()})
		return
	}

	sendSSE(w, flusher, map[string]string{"type": "code", "code": code})

	if h.handleQRChannelEvents(r.Context(), w, flusher, ch, func() (string, bool) {
		if client.Store.ID == nil {
			return "", false
		}
		return client.Store.ID.User, true
	}, func() {
		h.WaMgr.AddClient(client)
	}) {
		linked = true
	}
}

func DecodeJSONBody(w http.ResponseWriter, r *http.Request, dst interface{}) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			WriteError(w, http.StatusRequestEntityTooLarge, "Request body too large", nil)
			return false
		}
		WriteError(w, http.StatusBadRequest, "Invalid request body", nil)
		return false
	}

	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		WriteError(w, http.StatusBadRequest, "Invalid request body", nil)
		return false
	}
	return true
}

func nextScheduledTime(recurrence string, requested time.Time) (time.Time, error) {
	sched, err := reminderCronParser.Parse(recurrence)
	if err != nil {
		return time.Time{}, err
	}
	return sched.Next(requested), nil
}

func normalizePhone(input string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return ""
	}

	var b strings.Builder
	b.Grow(len(trimmed))
	for _, r := range trimmed {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func normalizeReminderTargets(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", nil
	}

	targets := store.ParseTargets(input)
	if len(targets) == 0 {
		return "", nil
	}
	for _, target := range targets {
		if !isValidReminderTarget(target) {
			return "", fmt.Errorf("invalid target %q", target)
		}
	}

	return strings.Join(targets, ","), nil
}

func isValidReminderTarget(target string) bool {
	if waDirectNumberPattern.MatchString(target) {
		return true
	}
	if waGroupPattern.MatchString(target) {
		return true
	}
	if waJIDPattern.MatchString(target) {
		return true
	}
	return false
}

func qrCodeDataURI(code string) (string, error) {
	pngBytes, err := qrcode.Encode(code, qrcode.Medium, 256)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes), nil
}

func sendSSE(w http.ResponseWriter, flusher http.Flusher, payload interface{}) {
	body, err := json.Marshal(payload)
	if err != nil {
		body = []byte(`{"type":"error","message":"internal error"}`)
	}
	_, _ = fmt.Fprintf(w, "data: %s\n\n", body)
	flusher.Flush()
}

func remindersListETag(version uint64, cursor string, limit int, search, sortBy, sortOrder string) string {
	raw := fmt.Sprintf(
		"v=%d|c=%s|l=%d|q=%s|s=%s|o=%s",
		version,
		cursor,
		limit,
		search,
		sortBy,
		sortOrder,
	)
	sum := sha256.Sum256([]byte(raw))
	return fmt.Sprintf(`"r%x"`, sum[:8])
}

func (h *APIHandler) acquireLinkSlot() bool {
	if h == nil || h.LinkLimiter == nil {
		return true
	}
	select {
	case h.LinkLimiter <- struct{}{}:
		return true
	default:
		return false
	}
}

func (h *APIHandler) releaseLinkSlot() {
	if h == nil || h.LinkLimiter == nil {
		return
	}
	select {
	case <-h.LinkLimiter:
	default:
	}
}

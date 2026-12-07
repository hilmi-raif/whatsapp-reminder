package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hilmi-raif/whatsapp-reminder/internal/store"
	"github.com/hilmi-raif/whatsapp-reminder/internal/whatsapp"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.mau.fi/whatsmeow"
	waStore "go.mau.fi/whatsmeow/store"
)

type fakeWAManager struct {
	connected bool
	groups    []whatsapp.GroupInfo
	groupsErr error
	contacts  []whatsapp.ContactInfo
	contErr   error
	logoutErr error
	loggedOut []string
	qrChan    chan whatsmeow.QRChannelItem
	qrErr     error
	pairCode  string
	pairErr   error
	added     bool
}

func (f *fakeWAManager) IsConnected(string) bool { return f.connected }
func (f *fakeWAManager) GetJoinedGroups(string) ([]whatsapp.GroupInfo, error) {
	return f.groups, f.groupsErr
}
func (f *fakeWAManager) GetContacts(string) ([]whatsapp.ContactInfo, error) {
	return f.contacts, f.contErr
}
func (f *fakeWAManager) Logout(jid string) error {
	f.loggedOut = append(f.loggedOut, jid)
	return f.logoutErr
}
func (f *fakeWAManager) GetNewAuthClient() *whatsmeow.Client {
	return whatsmeow.NewClient(&waStore.Device{}, nil)
}
func (f *fakeWAManager) GetLinkQR(*whatsmeow.Client) (<-chan whatsmeow.QRChannelItem, error) {
	return f.qrChan, f.qrErr
}
func (f *fakeWAManager) GetLinkCode(*whatsmeow.Client, string) (string, error) {
	return f.pairCode, f.pairErr
}
func (f *fakeWAManager) AddClient(*whatsmeow.Client) { f.added = true }

func newTestAPIHandler(t *testing.T) *APIHandler {
	t.Helper()

	db, err := store.NewSQLiteStore(t.TempDir() + "/whatsapp-reminder.db")
	if err != nil {
		t.Fatalf("new sqlite store: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return &APIHandler{Store: db}
}

func decodeReminderResponse(t *testing.T, rr *httptest.ResponseRecorder) store.Reminder {
	t.Helper()

	var rem store.Reminder
	if err := json.NewDecoder(rr.Body).Decode(&rem); err != nil {
		t.Fatalf("decode reminder response: %v", err)
	}
	return rem
}

func TestCreateRecurringReminderRejectsClientScheduledAt(t *testing.T) {
	h := newTestAPIHandler(t)
	future := time.Date(2027, 7, 6, 0, 0, 0, 0, time.FixedZone("WIB", 7*60*60))
	payload := map[string]string{
		"message":      "test recurring reminder",
		"target_wa":    "6281234567890",
		"recurrence":   "* * * * *",
		"scheduled_at": future.Format(time.RFC3339),
	}
	body, _ := json.Marshal(payload)

	r := httptest.NewRequest(http.MethodPost, "/api/reminders", bytes.NewReader(body))
	rr := httptest.NewRecorder()

	h.CreateReminder(rr, r)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, rr.Code, rr.Body.String())
	}
}

func TestCreateRecurringReminderDoesNotRequireScheduledAt(t *testing.T) {
	h := newTestAPIHandler(t)
	payload := map[string]string{
		"message":    "test recurring reminder",
		"target_wa":  "6281234567890",
		"recurrence": "* * * * *",
	}
	body, _ := json.Marshal(payload)

	before := time.Now()
	r := httptest.NewRequest(http.MethodPost, "/api/reminders", bytes.NewReader(body))
	rr := httptest.NewRecorder()

	h.CreateReminder(rr, r)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, rr.Code, rr.Body.String())
	}
	rem := decodeReminderResponse(t, rr)
	if !rem.ScheduledAt.After(before) {
		t.Fatalf("expected next run after test start, got %s", rem.ScheduledAt)
	}
	if rem.ScheduledAt.After(before.Add(2 * time.Minute)) {
		t.Fatalf("expected next run to be computed from now, got %s", rem.ScheduledAt)
	}
}

func TestCreateReminderRequiresRecurrence(t *testing.T) {
	h := newTestAPIHandler(t)
	payload := map[string]string{
		"message":   "test recurring reminder",
		"target_wa": "6281234567890",
	}
	body, _ := json.Marshal(payload)

	r := httptest.NewRequest(http.MethodPost, "/api/reminders", bytes.NewReader(body))
	rr := httptest.NewRecorder()

	h.CreateReminder(rr, r)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, rr.Code, rr.Body.String())
	}
}

func TestUpdateRecurringReminderRecomputesNextRunFromNow(t *testing.T) {
	h := newTestAPIHandler(t)
	id := uuid.Must(uuid.NewV7())
	future := time.Date(2027, 7, 6, 0, 0, 0, 0, time.FixedZone("WIB", 7*60*60))
	if err := h.Store.CreateReminder(store.Reminder{
		ID:          id,
		Message:     "test recurring reminder",
		TargetWa:    "6281234567890",
		Recurrence:  "0 0 6 7 *",
		ScheduledAt: future,
		IsActive:    true,
	}); err != nil {
		t.Fatalf("create reminder: %v", err)
	}

	payload := map[string]string{
		"message":    "test recurring reminder edited",
		"target_wa":  "6281234567890",
		"recurrence": "* * * * *",
	}
	body, _ := json.Marshal(payload)

	before := time.Now()
	r := httptest.NewRequest(http.MethodPut, "/api/reminders/"+id.String(), bytes.NewReader(body))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id.String())
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
	rr := httptest.NewRecorder()

	h.UpdateReminder(rr, r)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rr.Code, rr.Body.String())
	}
	reminders, _, _ := h.Store.GetReminders(nil, 10, "", "time", "asc")
	if len(reminders) != 1 {
		t.Fatalf("expected 1 reminder, got %d", len(reminders))
	}
	got := reminders[0].ScheduledAt
	if !got.After(before) {
		t.Fatalf("expected next run after test start, got %s", got)
	}
	if got.After(before.Add(2 * time.Minute)) {
		t.Fatalf("expected next run to be recomputed from now, got %s", got)
	}
}

func TestUpdateRecurringReminderDoesNotRequireScheduledAt(t *testing.T) {
	h := newTestAPIHandler(t)
	id := uuid.Must(uuid.NewV7())
	future := time.Date(2027, 7, 6, 0, 0, 0, 0, time.FixedZone("WIB", 7*60*60))
	if err := h.Store.CreateReminder(store.Reminder{
		ID:          id,
		Message:     "test recurring reminder",
		TargetWa:    "6281234567890",
		Recurrence:  "0 0 6 7 *",
		ScheduledAt: future,
		IsActive:    true,
	}); err != nil {
		t.Fatalf("create reminder: %v", err)
	}

	payload := map[string]string{
		"message":    "test recurring reminder edited",
		"target_wa":  "6281234567890",
		"recurrence": "* * * * *",
	}
	body, _ := json.Marshal(payload)

	before := time.Now()
	r := httptest.NewRequest(http.MethodPut, "/api/reminders/"+id.String(), bytes.NewReader(body))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id.String())
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
	rr := httptest.NewRecorder()

	h.UpdateReminder(rr, r)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rr.Code, rr.Body.String())
	}
	reminders, _, _ := h.Store.GetReminders(nil, 10, "", "time", "asc")
	if len(reminders) != 1 {
		t.Fatalf("expected 1 reminder, got %d", len(reminders))
	}
	got := reminders[0].ScheduledAt
	if !got.After(before) {
		t.Fatalf("expected next run after test start, got %s", got)
	}
	if got.After(before.Add(2 * time.Minute)) {
		t.Fatalf("expected next run to be recomputed from now, got %s", got)
	}
}

func TestUpdateReminderRequiresRecurrence(t *testing.T) {
	h := newTestAPIHandler(t)
	id := uuid.Must(uuid.NewV7())
	if err := h.Store.CreateReminder(store.Reminder{
		ID:          id,
		Message:     "test recurring reminder",
		TargetWa:    "6281234567890",
		Recurrence:  "* * * * *",
		ScheduledAt: time.Now().Add(time.Minute),
		IsActive:    true,
	}); err != nil {
		t.Fatalf("create reminder: %v", err)
	}

	payload := map[string]string{
		"message":   "test recurring reminder edited",
		"target_wa": "6281234567890",
	}
	body, _ := json.Marshal(payload)

	r := httptest.NewRequest(http.MethodPut, "/api/reminders/"+id.String(), bytes.NewReader(body))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id.String())
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
	rr := httptest.NewRecorder()

	h.UpdateReminder(rr, r)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, rr.Code, rr.Body.String())
	}
}

func withChiID(r *http.Request, id string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

func TestCreateReminderValidationAndSuccess(t *testing.T) {
	h := newTestAPIHandler(t)
	_ = h.Store.UpdateWANumber("628111222333")

	longMsg := strings.Repeat("x", maxMessageChars+1)
	badCases := []struct {
		name string
		raw  string
		want int
	}{
		{"invalid json", "{bad", http.StatusBadRequest},
		{"trailing json", `{"message":"a","recurrence":"* * * * *"}{"x":1}`, http.StatusBadRequest},
		{"negative max_runs", `{"message":"a","recurrence":"* * * * *","max_runs":-1}`, http.StatusBadRequest},
		{"bad target", `{"message":"a","target_wa":"abc","recurrence":"* * * * *"}`, http.StatusBadRequest},
		{"empty message", `{"message":"   ","recurrence":"* * * * *"}`, http.StatusBadRequest},
		{"too long message", `{"message":"` + longMsg + `","recurrence":"* * * * *"}`, http.StatusBadRequest},
		{"plugin cron", `{"message":"a","recurrence":"plugin:foo"}`, http.StatusBadRequest},
		{"bad cron", `{"message":"a","recurrence":"invalid"}`, http.StatusBadRequest},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/reminders", strings.NewReader(tc.raw))
			rr := httptest.NewRecorder()
			h.CreateReminder(rr, r)
			if rr.Code != tc.want {
				t.Fatalf("%s: expected %d, got %d (%s)", tc.name, tc.want, rr.Code, rr.Body.String())
			}
		})
	}

	r := httptest.NewRequest(http.MethodPost, "/api/reminders", strings.NewReader(`{"message":"hello","recurrence":"*/5 * * * *","max_runs":3}`))
	rr := httptest.NewRecorder()
	h.CreateReminder(rr, r)
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rr.Code, rr.Body.String())
	}
	rem := decodeReminderResponse(t, rr)
	if rem.TargetWa != "628111222333" || rem.MaxRuns != 3 {
		t.Fatalf("unexpected created reminder: %+v", rem)
	}
}

func TestListDeleteToggleAndUpdateHandlers(t *testing.T) {
	h := newTestAPIHandler(t)
	id := uuid.Must(uuid.NewV7())
	_ = h.Store.CreateReminder(store.Reminder{
		ID:          id,
		Message:     "alpha task",
		TargetWa:    "6281234567890",
		Recurrence:  "* * * * *",
		ScheduledAt: time.Now().Add(time.Minute),
		IsActive:    true,
	})

	r := httptest.NewRequest(http.MethodGet, "/api/reminders?limit=10&sortBy=message&order=asc&search=alpha", nil)
	rr := httptest.NewRecorder()
	h.ListReminders(rr, r)
	if rr.Code != http.StatusOK {
		t.Fatalf("ListReminders: expected 200, got %d", rr.Code)
	}
	etag := rr.Header().Get("ETag")
	r304 := httptest.NewRequest(http.MethodGet, "/api/reminders?limit=10&sortBy=message&order=asc&search=alpha", nil)
	r304.Header.Set("If-None-Match", etag)
	rr304 := httptest.NewRecorder()
	h.ListReminders(rr304, r304)
	if rr304.Code != http.StatusNotModified {
		t.Fatalf("expected 304 on ETag match, got %d", rr304.Code)
	}

	rrBad := httptest.NewRecorder()
	h.ToggleReminder(rrBad, withChiID(httptest.NewRequest(http.MethodPatch, "/", nil), "not-uuid"))
	if rrBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on bad toggle id, got %d", rrBad.Code)
	}
	rrMissing := httptest.NewRecorder()
	h.ToggleReminder(rrMissing, withChiID(httptest.NewRequest(http.MethodPatch, "/", nil), uuid.Must(uuid.NewV7()).String()))
	if rrMissing.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on missing toggle id, got %d", rrMissing.Code)
	}
	rrToggle := httptest.NewRecorder()
	h.ToggleReminder(rrToggle, withChiID(httptest.NewRequest(http.MethodPatch, "/", nil), id.String()))
	if rrToggle.Code != http.StatusOK {
		t.Fatalf("expected 200 on toggle, got %d", rrToggle.Code)
	}

	updateBad := []struct {
		id   string
		raw  string
		want int
	}{
		{"bad", `{}`, http.StatusBadRequest},
		{id.String(), `{bad`, http.StatusBadRequest},
		{id.String(), `{"message":"a","target_wa":"bad","recurrence":"* * * * *"}`, http.StatusBadRequest},
		{id.String(), `{"message":"","recurrence":"* * * * *"}`, http.StatusBadRequest},
		{id.String(), `{"message":"` + strings.Repeat("x", maxMessageChars+1) + `","recurrence":"* * * * *"}`, http.StatusBadRequest},
		{id.String(), `{"message":"a","recurrence":"plugin:x"}`, http.StatusBadRequest},
		{id.String(), `{"message":"a","recurrence":"bad"}`, http.StatusBadRequest},
		{uuid.Must(uuid.NewV7()).String(), `{"message":"a","recurrence":"* * * * *"}`, http.StatusNotFound},
		{id.String(), `{"message":"a","recurrence":"* * * * *","max_runs":-2}`, http.StatusBadRequest},
	}
	for _, tc := range updateBad {
		rrUp := httptest.NewRecorder()
		h.UpdateReminder(rrUp, withChiID(httptest.NewRequest(http.MethodPut, "/", strings.NewReader(tc.raw)), tc.id))
		if rrUp.Code != tc.want {
			t.Fatalf("UpdateReminder(%s): expected %d, got %d (%s)", tc.id, tc.want, rrUp.Code, rrUp.Body.String())
		}
	}

	rrDelBad := httptest.NewRecorder()
	h.DeleteReminder(rrDelBad, withChiID(httptest.NewRequest(http.MethodDelete, "/", nil), "bad"))
	if rrDelBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on bad delete id, got %d", rrDelBad.Code)
	}
	rrDelMissing := httptest.NewRecorder()
	h.DeleteReminder(rrDelMissing, withChiID(httptest.NewRequest(http.MethodDelete, "/", nil), uuid.Must(uuid.NewV7()).String()))
	if rrDelMissing.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on missing delete id, got %d", rrDelMissing.Code)
	}
	rrDel := httptest.NewRecorder()
	h.DeleteReminder(rrDel, withChiID(httptest.NewRequest(http.MethodDelete, "/", nil), id.String()))
	if rrDel.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on delete, got %d", rrDel.Code)
	}
	rrDelAll := httptest.NewRecorder()
	h.DeleteAllReminders(rrDelAll, httptest.NewRequest(http.MethodDelete, "/api/reminders", nil))
	if rrDelAll.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on delete all, got %d", rrDelAll.Code)
	}
}

func TestWAEndpointsAndLinkSSE(t *testing.T) {
	h := newTestAPIHandler(t)
	wa := &fakeWAManager{
		connected: false,
		groups:    []whatsapp.GroupInfo{{JID: "120363-1@g.us", Name: "Fam"}},
		contacts:  []whatsapp.ContactInfo{{JID: "6281", Name: "Budi"}},
	}
	h.WaMgr = wa
	h.LinkLimiter = make(chan struct{}, 1)

	rr := httptest.NewRecorder()
	h.GetWAStatus(rr, httptest.NewRequest(http.MethodGet, "/api/wa/status", nil))
	if !strings.Contains(rr.Body.String(), "not_linked") {
		t.Fatalf("expected not_linked, got %s", rr.Body.String())
	}
	rrG := httptest.NewRecorder()
	h.ListGroups(rrG, httptest.NewRequest(http.MethodGet, "/api/wa/groups", nil))
	if strings.TrimSpace(rrG.Body.String()) != "[]" {
		t.Fatalf("expected empty groups, got %s", rrG.Body.String())
	}
	rrC := httptest.NewRecorder()
	h.ListContacts(rrC, httptest.NewRequest(http.MethodGet, "/api/wa/contacts", nil))
	if strings.TrimSpace(rrC.Body.String()) != "[]" {
		t.Fatalf("expected empty contacts, got %s", rrC.Body.String())
	}
	rrUnlinkErr := httptest.NewRecorder()
	h.UnlinkWA(rrUnlinkErr, httptest.NewRequest(http.MethodDelete, "/api/wa", nil))
	if rrUnlinkErr.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when unlinking unlinked WA, got %d", rrUnlinkErr.Code)
	}

	_ = h.Store.UpdateWANumber("628999")
	rrDisc := httptest.NewRecorder()
	h.GetWAStatus(rrDisc, httptest.NewRequest(http.MethodGet, "/api/wa/status", nil))
	if !strings.Contains(rrDisc.Body.String(), "disconnected") {
		t.Fatalf("expected disconnected status, got %s", rrDisc.Body.String())
	}
	wa.connected = true
	rrConn := httptest.NewRecorder()
	h.GetWAStatus(rrConn, httptest.NewRequest(http.MethodGet, "/api/wa/status", nil))
	if !strings.Contains(rrConn.Body.String(), `"connected"`) {
		t.Fatalf("expected connected status, got %s", rrConn.Body.String())
	}
	rrHealth := httptest.NewRecorder()
	h.GetWAHealth(rrHealth, httptest.NewRequest(http.MethodGet, "/api/wa/health", nil))
	if rrHealth.Code != http.StatusOK || !strings.Contains(rrHealth.Body.String(), "628999") {
		t.Fatalf("unexpected health response: %s", rrHealth.Body.String())
	}

	rrGroupsOK := httptest.NewRecorder()
	h.ListGroups(rrGroupsOK, httptest.NewRequest(http.MethodGet, "/api/wa/groups", nil))
	if rrGroupsOK.Code != http.StatusOK || !strings.Contains(rrGroupsOK.Body.String(), "Fam") {
		t.Fatalf("unexpected groups response: %s", rrGroupsOK.Body.String())
	}
	rrContactsOK := httptest.NewRecorder()
	h.ListContacts(rrContactsOK, httptest.NewRequest(http.MethodGet, "/api/wa/contacts", nil))
	if rrContactsOK.Code != http.StatusOK || !strings.Contains(rrContactsOK.Body.String(), "Budi") {
		t.Fatalf("unexpected contacts response: %s", rrContactsOK.Body.String())
	}

	wa.groupsErr = errors.New("boom")
	wa.contErr = errors.New("boom")
	rrGErr := httptest.NewRecorder()
	h.ListGroups(rrGErr, httptest.NewRequest(http.MethodGet, "/api/wa/groups", nil))
	if rrGErr.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on groups err, got %d", rrGErr.Code)
	}
	rrCErr := httptest.NewRecorder()
	h.ListContacts(rrCErr, httptest.NewRequest(http.MethodGet, "/api/wa/contacts", nil))
	if rrCErr.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on contacts err, got %d", rrCErr.Code)
	}

	if err := h.replaceLinkedWANumber("628777"); err != nil {
		t.Fatalf("replaceLinkedWANumber: %v", err)
	}
	rrUnlink := httptest.NewRecorder()
	h.UnlinkWA(rrUnlink, httptest.NewRequest(http.MethodDelete, "/api/wa", nil))
	if rrUnlink.Code != http.StatusNoContent {
		t.Fatalf("expected 204 on UnlinkWA, got %d", rrUnlink.Code)
	}

	wa.qrErr = errors.New("qr init fail")
	rrQR := httptest.NewRecorder()
	h.GetQR(rrQR, httptest.NewRequest(http.MethodGet, "/api/wa/qr", nil))
	if !strings.Contains(rrQR.Body.String(), "qr init fail") {
		t.Fatalf("expected SSE error for GetQR, got %s", rrQR.Body.String())
	}

	rrPairBad := httptest.NewRecorder()
	h.GetPairCode(rrPairBad, httptest.NewRequest(http.MethodGet, "/api/wa/pair?phone=123", nil))
	if !strings.Contains(rrPairBad.Body.String(), "Phone number required") {
		t.Fatalf("expected phone error in GetPairCode, got %s", rrPairBad.Body.String())
	}

	h.LinkLimiter <- struct{}{}
	rr429 := httptest.NewRecorder()
	h.GetQR(rr429, httptest.NewRequest(http.MethodGet, "/api/wa/qr", nil))
	if rr429.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 when LinkLimiter full, got %d", rr429.Code)
	}
	<-h.LinkLimiter

	ch := make(chan whatsmeow.QRChannelItem, 3)
	ch <- whatsmeow.QRChannelItem{Event: "code", Code: "TEST-QR"}
	ch <- whatsmeow.QRChannelItem{Event: "success"}
	close(ch)
	rrStream := httptest.NewRecorder()
	linked := h.handleQRChannelEvents(context.Background(), rrStream, rrStream, ch, func() (string, bool) {
		return "628555", true
	}, func() { wa.added = true })
	if !linked || !wa.added || !strings.Contains(rrStream.Body.String(), `"type":"qr"`) || !strings.Contains(rrStream.Body.String(), `"type":"success"`) {
		t.Fatalf("unexpected SSE stream handling: linked=%v body=%s", linked, rrStream.Body.String())
	}

	chTimeout := make(chan whatsmeow.QRChannelItem, 2)
	chTimeout <- whatsmeow.QRChannelItem{Event: "success"}
	rrMissingID := httptest.NewRecorder()
	if h.handleQRChannelEvents(context.Background(), rrMissingID, rrMissingID, chTimeout, func() (string, bool) { return "", false }, func() {}) {
		t.Fatal("expected false when missing Store ID")
	}
	chTimeout <- whatsmeow.QRChannelItem{Event: "timeout"}
	rrTimeout := httptest.NewRecorder()
	if h.handleQRChannelEvents(context.Background(), rrTimeout, rrTimeout, chTimeout, func() (string, bool) { return "", false }, func() {}) {
		t.Fatal("expected false on timeout")
	}

	_ = h.Store.UpdateWANumber("")
	t.Setenv("DEV_DUMMY_WA", "true")
	rrStatusDummy := httptest.NewRecorder()
	h.GetWAStatus(rrStatusDummy, httptest.NewRequest(http.MethodGet, "/api/wa/status", nil))
	if !strings.Contains(rrStatusDummy.Body.String(), `"dummy_directory":true`) {
		t.Fatalf("expected dummy_directory flag, got %s", rrStatusDummy.Body.String())
	}
	rrDummyGroups := httptest.NewRecorder()
	h.ListGroups(rrDummyGroups, httptest.NewRequest(http.MethodGet, "/api/wa/groups", nil))
	if !strings.Contains(rrDummyGroups.Body.String(), "Family Group") {
		t.Fatalf("expected dummy groups, got %s", rrDummyGroups.Body.String())
	}
	rrDummyContacts := httptest.NewRecorder()
	h.ListContacts(rrDummyContacts, httptest.NewRequest(http.MethodGet, "/api/wa/contacts", nil))
	if !strings.Contains(rrDummyContacts.Body.String(), "Budi Santoso") {
		t.Fatalf("expected dummy contacts, got %s", rrDummyContacts.Body.String())
	}

	qrCh := make(chan whatsmeow.QRChannelItem, 1)
	qrCh <- whatsmeow.QRChannelItem{Event: "code", Code: "QRDATA"}
	close(qrCh)
	wa.qrErr = nil
	wa.qrChan = qrCh
	rrQRHappy := httptest.NewRecorder()
	h.GetQR(rrQRHappy, httptest.NewRequest(http.MethodGet, "/api/wa/qr", nil))
	if !strings.Contains(rrQRHappy.Body.String(), `"type":"qr"`) {
		t.Fatalf("expected qr event in GetQR, got %s", rrQRHappy.Body.String())
	}

	h.LinkLimiter <- struct{}{}
	rrPair429 := httptest.NewRecorder()
	h.GetPairCode(rrPair429, httptest.NewRequest(http.MethodGet, "/api/wa/pair?phone=+628123456789", nil))
	if rrPair429.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on GetPairCode, got %d", rrPair429.Code)
	}
	<-h.LinkLimiter

	wa.pairErr = errors.New("pair failed")
	rrPairErr := httptest.NewRecorder()
	h.GetPairCode(rrPairErr, httptest.NewRequest(http.MethodGet, "/api/wa/pair?phone=+628123456789", nil))
	if !strings.Contains(rrPairErr.Body.String(), "pair failed") {
		t.Fatalf("expected pair error SSE, got %s", rrPairErr.Body.String())
	}

	wa.pairErr = nil
	wa.pairCode = "ABCD-EFGH"
	ctxPair, cancelPair := context.WithCancel(context.Background())
	cancelPair()
	rrPairOK := httptest.NewRecorder()
	h.GetPairCode(rrPairOK, httptest.NewRequest(http.MethodGet, "/api/wa/pair?phone=+628123456789", nil).WithContext(ctxPair))
	if !strings.Contains(rrPairOK.Body.String(), `"type":"error"`) && !strings.Contains(rrPairOK.Body.String(), `"type":"code"`) {
		t.Fatalf("unexpected GetPairCode response: %s", rrPairOK.Body.String())
	}

	if !isValidReminderTarget("120363-1@g.us") || !isValidReminderTarget("62812@s.whatsapp.net") {
		t.Fatal("expected group & JID targets to validate")
	}
	if normalizePhone("  ") != "" {
		t.Fatal("expected empty normalizePhone")
	}
	h.ListReminders(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/reminders?cursor="+uuid.Must(uuid.NewV7()).String(), nil))

	var nilHandler *APIHandler
	if !nilHandler.acquireLinkSlot() {
		t.Fatal("expected nil handler acquireLinkSlot true")
	}
	nilHandler.releaseLinkSlot()
}

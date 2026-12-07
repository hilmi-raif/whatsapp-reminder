package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hilmi-raif/whatsapp-reminder/internal/store"

	"github.com/google/uuid"
)

type fakeReminderStore struct {
	waNumber    string
	settings    map[string]string
	setErr      error
	due         []store.Reminder
	marks       map[string]bool
	hasMarkErr  error
	putMarkErr  error
	processErrs []error
}

func (f *fakeReminderStore) GetWANumber() string          { return f.waNumber }
func (f *fakeReminderStore) GetSetting(key string) string { return f.settings[key] }
func (f *fakeReminderStore) SetSetting(key, val string) error {
	if f.setErr != nil {
		return f.setErr
	}
	if f.settings == nil {
		f.settings = map[string]string{}
	}
	f.settings[key] = val
	return nil
}
func (f *fakeReminderStore) ProcessDueReminders(sendFn func(rem store.Reminder) error) {
	for _, rem := range f.due {
		f.processErrs = append(f.processErrs, sendFn(rem))
	}
}
func (f *fakeReminderStore) markKey(id uuid.UUID, at time.Time, target string) string {
	return id.String() + "|" + at.Format(time.RFC3339Nano) + "|" + target
}
func (f *fakeReminderStore) HasTargetDispatchMark(id uuid.UUID, at time.Time, target string) (bool, error) {
	if f.hasMarkErr != nil {
		return false, f.hasMarkErr
	}
	return f.marks[f.markKey(id, at, target)], nil
}
func (f *fakeReminderStore) PutTargetDispatchMark(id uuid.UUID, at time.Time, target string, _ time.Time) error {
	if f.putMarkErr != nil {
		return f.putMarkErr
	}
	if f.marks == nil {
		f.marks = map[string]bool{}
	}
	f.marks[f.markKey(id, at, target)] = true
	return nil
}

type fakeWAMessenger struct {
	connected   bool
	ensureErr   error
	ensured     []string
	sendErrs    map[string]error
	sent        []string
	sendDelay   time.Duration
	presences   []bool
	presenceErr error
}

func (f *fakeWAMessenger) IsConnected(string) bool { return f.connected }
func (f *fakeWAMessenger) EnsureClient(u string) error {
	f.ensured = append(f.ensured, u)
	return f.ensureErr
}
func (f *fakeWAMessenger) SendMessage(_, target, msg string) error {
	f.sent = append(f.sent, target+":"+msg)
	return f.sendErrs[target]
}
func (f *fakeWAMessenger) SendPresenceState(_ context.Context, _ string, available bool) error {
	f.presences = append(f.presences, available)
	return f.presenceErr
}
func (f *fakeWAMessenger) SendDelay() time.Duration { return f.sendDelay }

func TestNewSchedulerAndStopIdempotent(t *testing.T) {
	scheduler := NewScheduler(nil, nil)

	if scheduler.keepaliveStop == nil {
		t.Fatal("keepaliveStop channel is nil")
	}
	if scheduler.healthStop == nil {
		t.Fatal("healthStop channel is nil")
	}

	scheduler.Stop()
	scheduler.Stop()
}

func TestSchedulerProcessRemindersHealthAndKeepalive(t *testing.T) {
	remID := uuid.Must(uuid.NewV7())
	dueAt := time.Now().Add(-time.Minute).UTC()

	fs := &fakeReminderStore{}
	fw := &fakeWAMessenger{}
	s := NewScheduler(fs, fw)
	s.sleepFn = func(time.Duration) {}
	s.processReminders()
	s.checkWAHealth()
	s.checkAndSendSmartKeepalive()

	fs.waNumber = "628111"
	fw.ensureErr = errors.New("not found")
	s.processReminders()
	s.checkWAHealth()
	if len(fw.ensured) != 2 {
		t.Fatalf("expected 2 recovery attempts, got %d", len(fw.ensured))
	}

	fw.connected = true
	fw.sendDelay = 50 * time.Millisecond
	fs.marks = map[string]bool{fs.markKey(remID, dueAt, "628222"): true}
	fw.sendErrs = map[string]error{"628444": errors.New("send err")}
	fs.due = []store.Reminder{{
		ID:          remID,
		Message:     "ping",
		TargetWa:    "628222,628333,628444",
		Recurrence:  "*/5 * * * *",
		ScheduledAt: dueAt,
	}}
	s.processReminders()
	if len(fw.sent) != 2 || len(fs.processErrs) != 1 || fs.processErrs[0] == nil {
		t.Fatalf("unexpected delivery state: sent=%v errs=%v", fw.sent, fs.processErrs)
	}

	fs.due = []store.Reminder{{ID: uuid.Must(uuid.NewV7()), Message: "self", TargetWa: "", Recurrence: "* * * * *", ScheduledAt: dueAt}}
	fs.processErrs = nil
	fw.sent = nil
	s.processReminders()
	if len(fw.sent) != 1 || fw.sent[0] != "628111:self" || fs.processErrs[0] != nil {
		t.Fatalf("unexpected self-target send: sent=%v errs=%v", fw.sent, fs.processErrs)
	}

	s.checkAndSendSmartKeepalive()
	if len(fw.presences) != 2 || !fw.presences[0] || fw.presences[1] || fs.settings["wa_last_keepalive_time"] == "" {
		t.Fatalf("unexpected smart keepalive result: presences=%v settings=%v", fw.presences, fs.settings)
	}
	fw.presences = nil
	s.checkAndSendSmartKeepalive()
	if len(fw.presences) != 0 {
		t.Fatalf("expected recent keepalive to skip, got %v", fw.presences)
	}

	fs.settings["wa_last_keepalive_time"] = ""
	fw.presenceErr = errors.New("offline")
	s.checkAndSendSmartKeepalive()

	s.running.Store(true)
	s.processReminders()
	s.running.Store(false)

	if randomSendDelay(0) != 0 || randomSendDelay(time.Second) < time.Second {
		t.Fatal("unexpected randomSendDelay bounds")
	}

	s.Start()
	s.Stop()
}

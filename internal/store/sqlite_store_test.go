package store

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func newTestSQLiteStore(t *testing.T) *SQLiteStore {
	t.Helper()

	s, err := NewSQLiteStore(t.TempDir() + "/whatsapp-reminder.db")
	if err != nil {
		t.Fatalf("new sqlite store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestGetRemindersSkipsCorruptRows(t *testing.T) {
	s := newTestSQLiteStore(t)
	validID := uuid.Must(uuid.NewV7())
	validTime := time.Now().Add(time.Minute)

	_, err := s.db.Exec(
		"INSERT INTO reminders (id, message, target_wa, recurrence, scheduled_at, is_active) VALUES (?, ?, ?, ?, ?, ?)",
		validID.String(), "valid reminder", "6281234567890", "* * * * *", validTime, 1,
	)
	if err != nil {
		t.Fatalf("insert valid reminder: %v", err)
	}
	_, err = s.db.Exec(
		"INSERT INTO reminders (id, message, target_wa, recurrence, scheduled_at, is_active) VALUES (?, ?, ?, ?, ?, ?)",
		"not-a-uuid", "invalid uuid reminder", "6281234567890", "* * * * *", validTime, 1,
	)
	if err != nil {
		t.Fatalf("insert invalid uuid reminder: %v", err)
	}
	_, err = s.db.Exec(
		"INSERT INTO reminders (id, message, target_wa, recurrence, scheduled_at, is_active) VALUES (?, ?, ?, ?, ?, ?)",
		uuid.Must(uuid.NewV7()).String(), "invalid time reminder", "6281234567890", "* * * * *", "not-a-time", 1,
	)
	if err != nil {
		t.Fatalf("insert invalid time reminder: %v", err)
	}

	reminders, _, _ := s.GetReminders(nil, 10, "", "time", "asc")
	if len(reminders) != 1 {
		t.Fatalf("expected 1 valid reminder, got %d", len(reminders))
	}
	if reminders[0].ID != validID {
		t.Fatalf("expected valid reminder %s, got %s", validID, reminders[0].ID)
	}
}

func TestProcessDueRemindersSkipsCorruptRows(t *testing.T) {
	s := newTestSQLiteStore(t)
	dueTime := time.Now().Add(-time.Minute)

	_, err := s.db.Exec(
		"INSERT INTO reminders (id, message, target_wa, recurrence, scheduled_at, is_active) VALUES (?, ?, ?, ?, ?, ?)",
		"not-a-uuid", "invalid uuid reminder", "6281234567890", "* * * * *", dueTime, 1,
	)
	if err != nil {
		t.Fatalf("insert invalid uuid reminder: %v", err)
	}
	_, err = s.db.Exec(
		"INSERT INTO reminders (id, message, target_wa, recurrence, scheduled_at, is_active) VALUES (?, ?, ?, ?, ?, ?)",
		uuid.Must(uuid.NewV7()).String(), "invalid time reminder", "6281234567890", "* * * * *", "not-a-time", 1,
	)
	if err != nil {
		t.Fatalf("insert invalid time reminder: %v", err)
	}

	called := false
	s.ProcessDueReminders(func(rem Reminder) error {
		called = true
		return nil
	})

	if called {
		t.Fatal("expected corrupt reminders to be skipped")
	}
}

func TestToggleReminderActiveDisablesActiveReminder(t *testing.T) {
	s := newTestSQLiteStore(t)
	id := uuid.Must(uuid.NewV7())
	scheduledAt := time.Now().Add(time.Hour).Truncate(time.Second)

	if err := s.CreateReminder(Reminder{
		ID:          id,
		Message:     "test recurring reminder",
		TargetWa:    "6281234567890",
		Recurrence:  "* * * * *",
		ScheduledAt: scheduledAt,
		IsActive:    true,
	}); err != nil {
		t.Fatalf("create reminder: %v", err)
	}

	if _, err := s.ToggleReminderActive(id); err != nil {
		t.Fatalf("toggle reminder: %v", err)
	}

	reminders, _, _ := s.GetReminders(nil, 10, "", "time", "asc")
	if len(reminders) != 1 {
		t.Fatalf("expected 1 reminder, got %d", len(reminders))
	}
	if reminders[0].IsActive {
		t.Fatal("expected reminder to be inactive")
	}
	if !reminders[0].ScheduledAt.Equal(scheduledAt) {
		t.Fatalf("expected scheduled_at to stay %s, got %s", scheduledAt, reminders[0].ScheduledAt)
	}
}

func TestToggleReminderActiveRecalculatesWhenEnablingRecurring(t *testing.T) {
	s := newTestSQLiteStore(t)
	id := uuid.Must(uuid.NewV7())
	staleTime := time.Date(2027, 7, 6, 0, 0, 0, 0, time.UTC)

	if err := s.CreateReminder(Reminder{
		ID:          id,
		Message:     "test recurring reminder",
		TargetWa:    "6281234567890",
		Recurrence:  "* * * * *",
		ScheduledAt: staleTime,
		IsActive:    false,
	}); err != nil {
		t.Fatalf("create reminder: %v", err)
	}

	before := time.Now()
	if _, err := s.ToggleReminderActive(id); err != nil {
		t.Fatalf("toggle reminder: %v", err)
	}

	reminders, _, _ := s.GetReminders(nil, 10, "", "time", "asc")
	if len(reminders) != 1 {
		t.Fatalf("expected 1 reminder, got %d", len(reminders))
	}
	if !reminders[0].IsActive {
		t.Fatal("expected reminder to be active")
	}
	if !reminders[0].ScheduledAt.After(before) {
		t.Fatalf("expected recalculated scheduled_at after test start, got %s", reminders[0].ScheduledAt)
	}
	if reminders[0].ScheduledAt.After(before.Add(2 * time.Minute)) {
		t.Fatalf("expected scheduled_at to be recalculated from now, got %s", reminders[0].ScheduledAt)
	}
}

func TestToggleReminderActiveRejectsInvalidRecurrenceWhenEnabling(t *testing.T) {
	s := newTestSQLiteStore(t)
	id := uuid.Must(uuid.NewV7())
	staleTime := time.Date(2027, 7, 6, 0, 0, 0, 0, time.UTC)

	if err := s.CreateReminder(Reminder{
		ID:          id,
		Message:     "test recurring reminder",
		TargetWa:    "6281234567890",
		Recurrence:  "not a cron",
		ScheduledAt: staleTime,
		IsActive:    false,
	}); err != nil {
		t.Fatalf("create reminder: %v", err)
	}

	if _, err := s.ToggleReminderActive(id); !errors.Is(err, ErrInvalidRecurrence) {
		t.Fatalf("expected ErrInvalidRecurrence, got %v", err)
	}

	reminders, _, _ := s.GetReminders(nil, 10, "", "time", "asc")
	if len(reminders) != 1 {
		t.Fatalf("expected 1 reminder, got %d", len(reminders))
	}
	if reminders[0].IsActive {
		t.Fatal("expected reminder to remain inactive")
	}
	if !reminders[0].ScheduledAt.Equal(staleTime) {
		t.Fatalf("expected scheduled_at to stay %s, got %s", staleTime, reminders[0].ScheduledAt)
	}
}

func TestMaxRunsDeactivation(t *testing.T) {
	s := newTestSQLiteStore(t)
	id := uuid.Must(uuid.NewV7())
	dueTime := time.Now().Add(-time.Minute)

	if err := s.CreateReminder(Reminder{
		ID:          id,
		Message:     "max runs test",
		TargetWa:    "6281234567890",
		Recurrence:  "* * * * *",
		ScheduledAt: dueTime,
		IsActive:    true,
		MaxRuns:     2,
		RunCount:    1,
	}); err != nil {
		t.Fatalf("create reminder: %v", err)
	}

	s.ProcessDueReminders(func(rem Reminder) error {
		return nil
	})

	updated, err := s.GetReminder(id)
	if err != nil {
		t.Fatalf("get reminder: %v", err)
	}

	if updated.RunCount != 2 {
		t.Fatalf("expected run_count=2, got %d", updated.RunCount)
	}
	if updated.IsActive {
		t.Fatal("expected reminder to be deactivated after reaching max_runs")
	}
}

func TestToggleResetsRunCount(t *testing.T) {
	s := newTestSQLiteStore(t)
	id := uuid.Must(uuid.NewV7())
	dueTime := time.Now().Add(-time.Minute)

	if err := s.CreateReminder(Reminder{
		ID:          id,
		Message:     "toggle reset test",
		TargetWa:    "6281234567890",
		Recurrence:  "* * * * *",
		ScheduledAt: dueTime,
		IsActive:    false,
		MaxRuns:     5,
		RunCount:    5,
	}); err != nil {
		t.Fatalf("create reminder: %v", err)
	}

	if _, err := s.ToggleReminderActive(id); err != nil {
		t.Fatalf("toggle active: %v", err)
	}

	updated, err := s.GetReminder(id)
	if err != nil {
		t.Fatalf("get reminder: %v", err)
	}

	if !updated.IsActive {
		t.Fatal("expected reminder to be active")
	}
	if updated.RunCount != 0 {
		t.Fatalf("expected run_count to reset to 0, got %d", updated.RunCount)
	}
}

func TestSettingsAndWALogoutReason(t *testing.T) {
	s := newTestSQLiteStore(t)

	if got := s.GetWANumber(); got != "" {
		t.Fatalf("expected empty wa_number, got %q", got)
	}
	if err := s.UpdateWANumber("628111222333"); err != nil {
		t.Fatalf("update wa number: %v", err)
	}
	if got := s.GetWANumber(); got != "628111222333" {
		t.Fatalf("expected 628111222333, got %q", got)
	}

	if err := s.SetSetting("wa_logout_reason", "stream replaced"); err != nil {
		t.Fatalf("set logout reason: %v", err)
	}
	if got := s.GetSetting("wa_logout_reason"); got != "stream replaced" {
		t.Fatalf("expected stream replaced, got %q", got)
	}
	if err := s.DeleteSetting("wa_logout_reason"); err != nil {
		t.Fatalf("delete logout reason: %v", err)
	}
	if got := s.GetSetting("wa_logout_reason"); got != "" {
		t.Fatalf("expected cleared logout reason, got %q", got)
	}
}

func TestCRUDAndGetRemindersSortingSearchPagination(t *testing.T) {
	s := newTestSQLiteStore(t)
	base := time.Now().Add(time.Hour).UTC().Truncate(time.Second)

	items := []Reminder{
		{ID: uuid.Must(uuid.NewV7()), Message: "Charlie", TargetWa: "6283", Recurrence: "0 9 * * *", ScheduledAt: base.Add(3 * time.Minute), IsActive: true},
		{ID: uuid.Must(uuid.NewV7()), Message: "Alpha", TargetWa: "6281", Recurrence: "0 7 * * *", ScheduledAt: base.Add(1 * time.Minute), IsActive: true},
		{ID: uuid.Must(uuid.NewV7()), Message: "Bravo", TargetWa: "6282", Recurrence: "0 8 * * *", ScheduledAt: base.Add(2 * time.Minute), IsActive: true},
	}
	for _, it := range items {
		if err := s.CreateReminder(it); err != nil {
			t.Fatalf("create reminder: %v", err)
		}
	}

	if err := s.UpdateReminder(items[1].ID, Reminder{
		Message:     "Alpha Updated",
		TargetWa:    "6281",
		Recurrence:  "*/15 * * * *",
		ScheduledAt: base.Add(5 * time.Minute),
		MaxRuns:     4,
	}); err != nil {
		t.Fatalf("update reminder: %v", err)
	}
	if err := s.UpdateReminder(uuid.Must(uuid.NewV7()), Reminder{}); !errors.Is(err, ErrReminderNotFound) {
		t.Fatalf("expected ErrReminderNotFound on update missing, got %v", err)
	}
	if _, err := s.GetReminder(uuid.Must(uuid.NewV7())); !errors.Is(err, ErrReminderNotFound) {
		t.Fatalf("expected ErrReminderNotFound on get missing, got %v", err)
	}

	rems, next, total := s.GetReminders(nil, 2, "", "message", "asc")
	if total != 3 || len(rems) != 2 || next == "" || rems[0].Message != "Alpha Updated" {
		t.Fatalf("unexpected page 1: total=%d len=%d next=%q first=%q", total, len(rems), next, rems[0].Message)
	}
	cursorID := uuid.MustParse(next)
	page2, next2, total2 := s.GetReminders(&cursorID, 2, "", "message", "asc")
	if total2 != 3 || len(page2) != 1 || next2 != "" || page2[0].Message != "Charlie" {
		t.Fatalf("unexpected page 2: total=%d len=%d next=%q", total2, len(page2), next2)
	}

	defaultOrder, _, _ := s.GetReminders(nil, 0, "", "", "")
	if len(defaultOrder) != 3 {
		t.Fatalf("expected 3 items with default limit, got %d", len(defaultOrder))
	}
	targetFiltered, _, targetTotal := s.GetReminders(nil, 200, "Charlie", "target", "desc")
	if targetTotal != 1 || len(targetFiltered) != 1 || targetFiltered[0].Message != "Charlie" {
		t.Fatalf("expected filtered Charlie, got total=%d len=%d", targetTotal, len(targetFiltered))
	}
	filtered, _, fTotal := s.GetReminders(nil, 10, "Bravo", "recurrence", "asc")
	if fTotal != 1 || len(filtered) != 1 || filtered[0].Message != "Bravo" {
		t.Fatalf("expected filtered Bravo, got total=%d len=%d", fTotal, len(filtered))
	}

	if err := s.DeleteReminder(uuid.Must(uuid.NewV7())); !errors.Is(err, ErrReminderNotFound) {
		t.Fatalf("expected ErrReminderNotFound on delete missing, got %v", err)
	}
	if err := s.DeleteReminder(items[2].ID); err != nil {
		t.Fatalf("delete reminder: %v", err)
	}
	if err := s.DeleteAllReminders(); err != nil {
		t.Fatalf("delete all reminders: %v", err)
	}
	afterClear, _, clearTotal := s.GetReminders(nil, 10, "", "time", "asc")
	if clearTotal != 0 || len(afterClear) != 0 {
		t.Fatalf("expected empty table after DeleteAllReminders, got total=%d", clearTotal)
	}
}

func TestTargetDispatchMarksAndDueProcessingVariants(t *testing.T) {
	s := newTestSQLiteStore(t)
	idOneTime := uuid.Must(uuid.NewV7())
	idBadCron := uuid.Must(uuid.NewV7())
	idRetry := uuid.Must(uuid.NewV7())
	dueAt := time.Now().Add(-time.Minute).UTC().Truncate(time.Second)

	if _, err := s.HasTargetDispatchMark(idOneTime, dueAt, ""); err == nil {
		t.Fatal("expected error for empty target in HasTargetDispatchMark")
	}
	if err := s.PutTargetDispatchMark(idOneTime, dueAt, "", dueAt); err == nil {
		t.Fatal("expected error for empty target in PutTargetDispatchMark")
	}

	for _, rem := range []Reminder{
		{ID: idOneTime, Message: "once", TargetWa: "62811", Recurrence: "", ScheduledAt: dueAt, IsActive: true},
		{ID: idBadCron, Message: "bad cron", TargetWa: "62822", Recurrence: "not-a-cron", ScheduledAt: dueAt, IsActive: true},
		{ID: idRetry, Message: "retry", TargetWa: "62833", Recurrence: "0 * * * *", ScheduledAt: dueAt, IsActive: true},
	} {
		if err := s.CreateReminder(rem); err != nil {
			t.Fatalf("create %s: %v", rem.Message, err)
		}
	}

	if err := s.PutTargetDispatchMark(idOneTime, dueAt, "62811", dueAt); err != nil {
		t.Fatalf("put dispatch mark: %v", err)
	}
	marked, err := s.HasTargetDispatchMark(idOneTime, dueAt, "62811")
	if err != nil || !marked {
		t.Fatalf("expected mark to exist, marked=%v err=%v", marked, err)
	}
	if miss, err := s.HasTargetDispatchMark(idRetry, dueAt, "62899"); err != nil || miss {
		t.Fatalf("expected missing dispatch mark, miss=%v err=%v", miss, err)
	}
	if _, err := s.ToggleReminderActive(uuid.Must(uuid.NewV7())); !errors.Is(err, ErrReminderNotFound) {
		t.Fatalf("expected ErrReminderNotFound on toggle missing, got %v", err)
	}

	s.ProcessDueReminders(func(rem Reminder) error {
		if rem.ID == idRetry {
			return errors.New("temporary wa failure")
		}
		return nil
	})

	if r, _ := s.GetReminder(idOneTime); r.IsActive {
		t.Fatal("expected one-time reminder to deactivate after due run")
	}
	if r, _ := s.GetReminder(idBadCron); r.IsActive {
		t.Fatal("expected invalid-cron due reminder to deactivate")
	}
	if r, _ := s.GetReminder(idRetry); !r.IsActive || r.RunCount != 0 {
		t.Fatalf("expected failed reminder to remain active with run_count=0, got active=%v runs=%d", r.IsActive, r.RunCount)
	}
}

func TestStoreHelpersAndCountCacheEviction(t *testing.T) {
	s := newTestSQLiteStore(t)

	for i := 0; i <= countCacheMaxEntries; i++ {
		s.putCachedTotal("search-"+string(rune('A'+i%26))+time.Duration(i).String(), s.Version(), i)
	}
	if len(s.countCache) > countCacheMaxEntries {
		t.Fatalf("countCache exceeded max entries: %d", len(s.countCache))
	}

	t.Setenv("REMINDER_DUE_BATCH_LIMIT", "150")
	if got := dueReminderBatchLimit(); got != 150 {
		t.Fatalf("expected 150, got %d", got)
	}
	t.Setenv("REMINDER_DUE_BATCH_LIMIT", "99999")
	if got := dueReminderBatchLimit(); got != maxDueReminderBatchLimit {
		t.Fatalf("expected max %d, got %d", maxDueReminderBatchLimit, got)
	}
	t.Setenv("REMINDER_DUE_BATCH_LIMIT", "bad")
	if got := dueReminderBatchLimit(); got != defaultDueReminderBatchLimit {
		t.Fatalf("expected default %d, got %d", defaultDueReminderBatchLimit, got)
	}

	if _, err := parseReminderTime(""); err == nil {
		t.Fatal("expected error for empty time")
	}
	if _, err := parseReminderTime("2026-12-07 10:00:00"); err != nil {
		t.Fatalf("expected valid sqlite datetime: %v", err)
	}

	targets := ParseTargets(" 6281 , 6282, 6281 , ")
	if len(targets) != 2 || targets[0] != "6281" || targets[1] != "6282" {
		t.Fatalf("unexpected ParseTargets result: %v", targets)
	}
}

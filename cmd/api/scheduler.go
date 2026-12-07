package main

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hilmi-raif/whatsapp-reminder/internal/store"

	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
)

type ReminderStore interface {
	GetWANumber() string
	GetSetting(key string) string
	SetSetting(key, value string) error
	ProcessDueReminders(sendFn func(rem store.Reminder) error)
	HasTargetDispatchMark(reminderID uuid.UUID, scheduledAt time.Time, target string) (bool, error)
	PutTargetDispatchMark(reminderID uuid.UUID, scheduledAt time.Time, target string, now time.Time) error
}

type WAMessenger interface {
	IsConnected(jid string) bool
	EnsureClient(user string) error
	SendMessage(jid, target, message string) error
	SendPresenceState(ctx context.Context, jid string, available bool) error
	SendDelay() time.Duration
}

type Scheduler struct {
	cron          *cron.Cron
	store         ReminderStore
	waMgr         WAMessenger
	running       atomic.Bool
	keepaliveStop chan struct{}
	healthStop    chan struct{}
	stopOnce      sync.Once
	sleepFn       func(time.Duration)
}

func NewScheduler(store ReminderStore, waMgr WAMessenger) *Scheduler {
	c := cron.New(cron.WithSeconds())
	return &Scheduler{
		cron:          c,
		store:         store,
		waMgr:         waMgr,
		keepaliveStop: make(chan struct{}),
		healthStop:    make(chan struct{}),
	}
}

func (s *Scheduler) sleep(d time.Duration) {
	if s.sleepFn != nil {
		s.sleepFn(d)
		return
	}
	time.Sleep(d)
}

func (s *Scheduler) Start() {
	_, err := s.cron.AddFunc("0 * * * * *", s.processReminders)
	if err != nil {
		slog.Error("failed to schedule reminders", "err", err)
		return
	}

	s.cron.Start()
	go s.healthCheckLoop()
	go s.smartKeepaliveLoop()

	slog.Info("scheduler started", "reminders_cron", "1m", "health_check", "5m")
}

func (s *Scheduler) Stop() {
	s.stopOnce.Do(func() {
		close(s.healthStop)
		close(s.keepaliveStop)
		s.cron.Stop()
	})
}

func (s *Scheduler) processReminders() {
	if !s.running.CompareAndSwap(false, true) {
		return
	}
	defer s.running.Store(false)

	jitter := time.Duration(rand.Intn(16)) * time.Second
	s.sleep(jitter)

	waNumber := s.store.GetWANumber()
	if waNumber == "" {
		return
	}

	if !s.waMgr.IsConnected(waNumber) {
		if ensureErr := s.waMgr.EnsureClient(waNumber); ensureErr != nil {
			slog.Warn("WA recovery failed on reminder tick", "number", waNumber, "err", ensureErr)
		}
		return
	}

	s.store.ProcessDueReminders(func(rem store.Reminder) error {
		targets := store.ParseTargets(rem.TargetWa)
		if len(targets) == 0 {
			targets = []string{waNumber}
		}

		var lastErr error
		failed := 0
		dispatchAt := time.Now()
		for i, target := range targets {
			sent, err := s.store.HasTargetDispatchMark(rem.ID, rem.ScheduledAt, target)
			if err != nil {
				slog.Error("failed to read dispatch mark", "reminder_id", rem.ID, "target", target, "err", err)
				return err
			}
			if sent {
				continue
			}

			err = s.waMgr.SendMessage(waNumber, target, rem.Message)
			if err != nil {
				slog.Error("failed to send reminder", "reminder_id", rem.ID, "target", target, "err", err)
				lastErr = err
				failed++
				continue
			}

			if err := s.store.PutTargetDispatchMark(rem.ID, rem.ScheduledAt, target, dispatchAt); err != nil {
				slog.Error("failed to save dispatch mark", "reminder_id", rem.ID, "target", target, "err", err)
				return err
			}

			slog.Info("reminder sent", "reminder_id", rem.ID, "target", target)

			if delay := randomSendDelay(s.waMgr.SendDelay()); delay > 0 && i < len(targets)-1 {
				extraDelay := time.Duration(rand.Intn(6)+3) * time.Second
				s.sleep(delay + extraDelay)
			}
		}

		if failed > 0 {
			slog.Warn("reminder had partial delivery failure", "reminder_id", rem.ID, "failed", failed, "total", len(targets), "err", lastErr)
			if lastErr == nil {
				return fmt.Errorf("%d reminder target deliveries failed", failed)
			}
			return fmt.Errorf("%d reminder target deliveries failed: %w", failed, lastErr)
		}
		return nil
	})
}

func (s *Scheduler) smartKeepaliveLoop() {
	startupJitter := time.Duration(rand.Intn(10)+5) * time.Minute

	startupTimer := time.NewTimer(startupJitter)
	select {
	case <-startupTimer.C:
	case <-s.keepaliveStop:
		startupTimer.Stop()
		return
	}

	for {
		s.checkAndSendSmartKeepalive()

		dailyJitter := time.Duration(rand.Intn(8)+20) * time.Hour
		timer := time.NewTimer(dailyJitter)
		select {
		case <-timer.C:
		case <-s.keepaliveStop:
			timer.Stop()
			return
		}
	}
}

func (s *Scheduler) checkAndSendSmartKeepalive() {
	waNumber := s.store.GetWANumber()
	if waNumber == "" {
		return
	}

	lastPingStr := s.store.GetSetting("wa_last_keepalive_time")
	var lastPing time.Time

	if lastPingStr != "" {
		parsed, err := time.Parse(time.RFC3339, lastPingStr)
		if err == nil {
			lastPing = parsed
		}
	}

	targetDuration := time.Duration(120+rand.Intn(96)) * time.Hour

	if lastPing.IsZero() || time.Since(lastPing) >= targetDuration {
		if s.waMgr.IsConnected(waNumber) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			if err := s.waMgr.SendPresenceState(ctx, waNumber, true); err != nil {
				slog.Warn("smart keepalive failed to send available presence", "err", err)
				return
			}

			s.sleep(time.Duration(rand.Intn(30)+15) * time.Second)

			unavailableCtx, unavailableCancel := context.WithTimeout(context.Background(), 10*time.Second)
			if err := s.waMgr.SendPresenceState(unavailableCtx, waNumber, false); err != nil {
				slog.Warn("smart keepalive failed to send unavailable presence", "err", err)
			}
			unavailableCancel()

			if err := s.store.SetSetting("wa_last_keepalive_time", time.Now().Format(time.RFC3339)); err != nil {
				slog.Warn("smart keepalive failed to save state", "err", err)
			} else {
				slog.Debug("smart keepalive updated", "number", waNumber)
			}
		}
	}
}

func (s *Scheduler) healthCheckLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.checkWAHealth()
		case <-s.healthStop:
			return
		}
	}
}

func (s *Scheduler) checkWAHealth() {
	waNumber := s.store.GetWANumber()
	if waNumber == "" {
		return
	}
	if s.waMgr.IsConnected(waNumber) {
		return
	}
	if err := s.waMgr.EnsureClient(waNumber); err != nil {
		slog.Warn("WA health recovery failed", "number", waNumber, "err", err)
	}
}

func randomSendDelay(base time.Duration) time.Duration {
	if base <= 0 {
		return 0
	}
	return base + time.Duration(rand.Int63n(int64(base)+1))
}

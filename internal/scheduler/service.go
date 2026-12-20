package scheduler

import (
	"context"
	"log/slog"
	"time"

	"github.com/hendra/taskflow/internal/retry"
	"github.com/hendra/taskflow/internal/store"
	"github.com/robfig/cron/v3"
)

type Service struct {
	store  *store.Store
	logger *slog.Logger
	poll   time.Duration
}

func New(st *store.Store, logger *slog.Logger, poll time.Duration) *Service {
	if poll <= 0 {
		poll = time.Second
	}
	return &Service{store: st, logger: logger, poll: poll}
}

func (s *Service) Run(ctx context.Context) error {
	ticker := time.NewTicker(s.poll)
	defer ticker.Stop()
	s.logger.Info("scheduler started", "poll", s.poll.String())
	for {
		if err := s.tick(ctx); err != nil && ctx.Err() == nil {
			s.logger.Error("scheduler tick error", "error", err)
		}
		select {
		case <-ctx.Done():
			s.logger.Info("scheduler stopped")
			return nil
		case <-ticker.C:
		}
	}
}

func (s *Service) tick(ctx context.Context) error {
	now := time.Now().UTC()
	// promote due jobs
	_, _ = s.store.PromoteDueJobs(ctx)
	// recover expired leases
	n, err := s.store.RecoverExpiredLeases(ctx, nil)
	if err != nil {
		s.logger.Error("recover expired leases failed", "error", err)
	} else if n > 0 {
		s.logger.Warn("recovered expired leases", "count", n)
	}

	// process schedules
	schedules, err := s.store.DueSchedules(ctx, 50)
	if err != nil {
		return err
	}
	for _, sc := range schedules {
		if err := s.processSchedule(ctx, sc, now); err != nil {
			s.logger.Error("schedule processing failed", "schedule_id", sc.ID, "error", err)
		}
	}

	// advance workflow steps: enqueue ready steps for running runs
	s.advanceWorkflows(ctx)
	return nil
}

func (s *Service) processSchedule(ctx context.Context, sc store.Schedule, now time.Time) error {
	if sc.NextRunAt == nil {
		return nil
	}
	scheduledAt := sc.NextRunAt.UTC()

	// Missed-run handling
	if scheduledAt.Before(now.Add(-1 * time.Minute)) {
		if sc.CatchupPolicy == "skip_all" {
			_, _ = s.store.RecordScheduleOccurrence(ctx, sc.ID, sc.ProjectID, scheduledAt, "missed", nil, "missed; catchup_policy=skip_all")
			next, err := nextCronAfterNow(sc.CronExpr, sc.Timezone, now)
			if err != nil {
				s.logger.Error("schedule next cron failed", "schedule", sc.ID, "error", err)
				return nil
			}
			return s.store.AdvanceSchedule(ctx, sc.ProjectID, sc.ID, &now, &scheduledAt, &next)
		}
		// catchup_one: fallthrough to submit this one occurrence, then advance to next after now
	}

	job, err := s.store.CreateJob(ctx, store.CreateJobParams{
		ProjectID: sc.ProjectID, QueueName: sc.QueueName, Type: sc.JobType, Payload: sc.Payload,
		MaxAttempts: sc.MaxAttempts, TimeoutSeconds: sc.TimeoutSeconds, RunAt: now, CreatedBy: "schedule:" + sc.ID.String(),
	})
	if err != nil {
		s.logger.Warn("schedule job create failed", "schedule", sc.ID, "error", err)
		_, _ = s.store.RecordScheduleOccurrence(ctx, sc.ID, sc.ProjectID, scheduledAt, "error", nil, err.Error())
	} else {
		_, _ = s.store.RecordScheduleOccurrence(ctx, sc.ID, sc.ProjectID, scheduledAt, "submitted", &job.ID, "")
	}

	base := scheduledAt
	if sc.CatchupPolicy == "catchup_one" && scheduledAt.Before(now.Add(-1*time.Minute)) {
		// after catching up one, skip to next future
		n, err := nextCronAfterNow(sc.CronExpr, sc.Timezone, now)
		if err != nil {
			s.logger.Error("schedule next cron failed", "schedule", sc.ID, "error", err)
			return nil
		}
		return s.store.AdvanceSchedule(ctx, sc.ProjectID, sc.ID, &now, &scheduledAt, &n)
	}
	next, err := nextCron(sc.CronExpr, sc.Timezone, base)
	if err != nil {
		s.logger.Error("schedule next cron failed", "schedule", sc.ID, "error", err)
		return nil
	}
	return s.store.AdvanceSchedule(ctx, sc.ProjectID, sc.ID, &now, &scheduledAt, &next)
}

func nextCron(expr, tz string, from time.Time) (time.Time, error) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.Time{}, err
	}
	parser := cron.NewParser(cron.SecondOptional | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)
	sched, err := parser.Parse(expr)
	if err != nil {
		return time.Time{}, err
	}
	return sched.Next(from.In(loc)).UTC(), nil
}

func (s *Service) advanceWorkflows(ctx context.Context) {
	// find ready steps across runs (simple global scan)
	steps, err := s.store.ClaimReadyWorkflowSteps(ctx, 100)
	if err != nil {
		return
	}
	for _, st := range steps {
		// Ensure run is still running
		run, err := s.store.GetWorkflowRun(ctx, st.ProjectID, st.RunID)
		if err != nil || run.Status != "running" {
			continue
		}
		job, err := s.store.CreateJob(ctx, store.CreateJobParams{
			ProjectID: st.ProjectID, QueueName: "default", Type: st.JobType, Payload: st.Input,
			MaxAttempts: st.MaxAttempts, TimeoutSeconds: st.TimeoutSeconds, RunAt: time.Now().UTC(),
			CreatedBy: "workflow:" + st.RunID.String(),
		})
		if err != nil {
			continue
		}
		if err := s.store.MarkWorkflowStepRunning(ctx, st.ID, job.ID); err != nil {
			s.logger.Warn("mark workflow step running failed", "step_id", st.ID, "error", err)
		}
	}
	_ = retry.Default() // keep import used; retry package used elsewhere
}

func nextCronAfterNow(expr, tz string, now time.Time) (time.Time, error) {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return time.Time{}, err
	}
	parser := cron.NewParser(cron.SecondOptional | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)
	sched, err := parser.Parse(expr)
	if err != nil {
		return time.Time{}, err
	}
	return sched.Next(now.In(loc)).UTC(), nil
}

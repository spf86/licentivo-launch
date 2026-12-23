package app

import (
	"context"
	"sync"
	"time"

	"licentivo-launch/internal/storage"
)

type workerID int

const (
	eventWorker workerID = iota
	reconciliationWorker
	authorizationWorker
	refundWorker
	identityWorker
	translationWorker
	transitionWorker
	migrationWorker
	workerCount
)

type commerceRuntime struct {
	payments sync.Map // order ID -> completion channel, never held across different orders
	mu       sync.Mutex
	progress [workerCount]workerProgress
}

func (r *commerceRuntime) lockPayment(ctx context.Context, orderID string) (func(), error) {
	done := make(chan struct{})
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		current, busy := r.payments.LoadOrStore(orderID, done)
		if !busy {
			return func() {
				r.payments.Delete(orderID)
				close(done)
			}, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-current.(chan struct{}):
		}
	}
}

type workerProgress struct {
	heartbeat time.Time
	state     string
	failures  uint64
}

func (r *commerceRuntime) failed(id workerID) {
	r.mu.Lock()
	r.progress[id].failures++
	r.mu.Unlock()
}

func (r *commerceRuntime) mark(id workerID, state string) {
	r.mu.Lock()
	r.progress[id].heartbeat = now()
	r.progress[id].state = state
	r.mu.Unlock()
}

func (r *commerceRuntime) snapshot() [workerCount]workerProgress {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.progress
}

type commerceWorker struct {
	key, label string
	interval   time.Duration
	run        func(context.Context) error
}

func (s *Service) commerceWorkers() [workerCount]commerceWorker {
	return [workerCount]commerceWorker{
		eventWorker:          {"payments", "支付回调", time.Second, s.drainFinancialQueue(eventWorker, 10, s.ProcessPaymentEvent)},
		reconciliationWorker: {"reconciliation", "支付对账", 10 * time.Second, s.processOutstandingPayments},
		authorizationWorker:  {"authorization", "授权同步", time.Second, s.drainFinancialQueue(authorizationWorker, 20, s.ProcessAuthorization)},
		refundWorker:         {"refunds", "退款处理", 3 * time.Second, s.ProcessRefunds},
		identityWorker:       {"identity", "身份撤销", 2 * time.Second, s.commerce.drainQueue(identityWorker, 10, s.ProcessIdentityRevocation)},
		translationWorker:    {"translations", "内容翻译", 5 * time.Second, s.commerce.drainQueue(translationWorker, 1, s.ProcessTranslation)},
		transitionWorker:     {"coverage", "权益到期与切换", 2 * time.Second, s.ProcessCoverageTransitions},
		migrationWorker:      {"migration", "历史授权迁移", 2 * time.Second, s.queueLaunchMigrations},
	}
}

// A batch may span more than one network round trip. Recheck before each
// claim so a newly started recovery pauses the rest of the batch.
func (s *Service) drainFinancialQueue(id workerID, limit int, process func(context.Context) (bool, error)) func(context.Context) error {
	return s.commerce.drainQueue(id, limit, func(ctx context.Context) (bool, error) {
		if paused, err := s.recoveryState(ctx); err != nil || paused {
			return false, err
		}
		return process(ctx)
	})
}

// Each queue has exactly one synchronous consumer per process. Ticks that
// accumulate during a slow provider call never start overlapping batches.
func (r *commerceRuntime) drainQueue(id workerID, limit int, process func(context.Context) (bool, error)) func(context.Context) error {
	return func(ctx context.Context) error {
		for i := 0; i < limit; i++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			handled, err := process(ctx)
			if err != nil || !handled {
				return err
			}
			// A healthy batch may take several minutes across many remote calls.
			r.mark(id, "running")
		}
		return nil
	}
}

func (s *Service) runCommerceWorker(ctx context.Context, id workerID, job commerceWorker) {
	ticker := time.NewTicker(job.interval)
	defer ticker.Stop()
	s.commerce.mark(id, "idle")
	defer s.commerce.mark(id, "stopped")
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if ctx.Err() != nil {
			return
		}
		// Only identity invalidation can run during post-restore review.
		// Check independently, so a failed check cannot enable another queue.
		if id != identityWorker {
			paused, err := s.recoveryState(ctx)
			if err != nil {
				s.commerce.failed(id)
				s.commerce.mark(id, "failed")
				continue
			}
			if paused {
				s.commerce.mark(id, "paused")
				continue
			}
		}
		s.commerce.mark(id, "running")
		err := job.run(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			s.commerce.failed(id)
			s.commerce.mark(id, "failed")
		} else {
			s.commerce.mark(id, "idle")
		}
	}
}

// RunCommerce owns the workers' lifetime. Mail and AI already have their
// own runners. Device releases are executed directly by Licentivo.
func (s *Service) RunCommerce(ctx context.Context) {
	var workers sync.WaitGroup
	for id, job := range s.commerceWorkers() {
		workers.Go(func() { s.runCommerceWorker(ctx, workerID(id), job) })
	}
	defer workers.Wait()

	heartbeat := time.NewTicker(15 * time.Second)
	prune := time.NewTicker(10 * time.Minute)
	defer heartbeat.Stop()
	defer prune.Stop()
	writeHeartbeat := func() {
		at := now()
		_ = s.db.WithContext(ctx).Model(&storage.RuntimeStatus{}).Where("id = ?", 1).
			Updates(map[string]any{"commerce_heartbeat": at, "updated_at": at}).Error
	}
	writeHeartbeat()
	s.pruneExpiredAuthRecords(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			writeHeartbeat()
		case <-prune.C:
			s.pruneExpiredAuthRecords(ctx)
		}
	}
}

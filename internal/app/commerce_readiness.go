package app

import (
	"context"
	"time"
)

// Worker heartbeats and error counters belong to the serving process. Queue
// depths and review counts are read from MySQL only on an operations request.
type CommerceWorkerStatus struct {
	Key       string     `json:"key"`
	Label     string     `json:"label"`
	State     string     `json:"state"`
	Heartbeat *time.Time `json:"heartbeat,omitempty"`
	Failures  uint64     `json:"failures"`
	Queued    int64      `json:"queued"`
	Review    int64      `json:"review"`
}

func (s *Service) commerceHealth(ctx context.Context, at time.Time) ([]CommerceWorkerStatus, error) {
	// One statement gives a consistent snapshot without scanning any job bodies.
	var counts []struct {
		Kind           string
		Queued, Review int64
	}
	err := s.db.WithContext(ctx).Raw(`
		SELECT 'payments' AS kind, COUNT(CASE WHEN status <> 'review' THEN 1 END) AS queued,
			COUNT(CASE WHEN status = 'review' THEN 1 END) AS review
			FROM payment_events WHERE status IN ('pending','running','review')
		UNION ALL SELECT 'reconciliation', COUNT(*), 0 FROM payments
			WHERE status IN ('creating','pending','unknown') AND (next_check_at IS NULL OR next_check_at <= ?)
		UNION ALL SELECT 'authorization', COUNT(CASE WHEN status <> 'manual_review' THEN 1 END),
			COUNT(CASE WHEN status = 'manual_review' THEN 1 END)
			FROM sync_tasks WHERE status IN ('pending','running','retrying','manual_review')
		UNION ALL SELECT 'refunds', COUNT(CASE WHEN review_required = false THEN 1 END),
			COUNT(CASE WHEN review_required = true THEN 1 END)
			FROM refunds WHERE status IN ('pending','unknown') AND approved_at IS NOT NULL
		UNION ALL SELECT 'identity', COUNT(CASE WHEN status <> 'manual_review' THEN 1 END),
			COUNT(CASE WHEN status = 'manual_review' THEN 1 END)
			FROM launch_outbox WHERE status IN ('pending','running','retrying','manual_review')
		UNION ALL SELECT 'translations', COUNT(CASE WHEN status <> 'manual_review' THEN 1 END),
			COUNT(CASE WHEN status = 'manual_review' THEN 1 END)
			FROM translation_tasks WHERE status IN ('pending','running','retrying','manual_review')
		UNION ALL SELECT 'coverage', COUNT(*), 0 FROM entitlements
			WHERE next_transition_at <= ? AND status <> 'revoked'
		UNION ALL SELECT 'migration', COUNT(*), 0 FROM entitlements
			WHERE launch_purchase_ref IS NULL AND applied_version > 0 AND status <> 'revoked'`, at, at).Scan(&counts).Error
	if err != nil {
		return nil, ErrStorage
	}
	progress := s.commerce.snapshot()
	result := make([]CommerceWorkerStatus, 0, workerCount)
	for id, job := range s.commerceWorkers() {
		p := progress[id]
		row := CommerceWorkerStatus{Key: job.key, Label: job.label, State: p.state, Failures: p.failures}
		if p.heartbeat.IsZero() {
			row.State = "starting"
		} else {
			row.Heartbeat = &p.heartbeat
			limit := time.Minute
			if p.state == "running" {
				// A translation may spend two minutes on the provider.
				limit = 3 * time.Minute
			}
			if at.Sub(p.heartbeat) >= limit {
				row.State = "stalled"
			}
		}
		for _, c := range counts {
			if c.Kind == job.key {
				row.Queued, row.Review = c.Queued, c.Review
				break
			}
		}
		result = append(result, row)
	}
	return result, nil
}

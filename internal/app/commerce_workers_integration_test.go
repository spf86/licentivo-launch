package app

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"
	"licentivo-launch/internal/ports"
	"licentivo-launch/internal/security"
	"licentivo-launch/internal/storage"
)

type stalledTranslation struct {
	contentTranslationStub
	started chan struct{}
	calls   atomic.Int32
}

func (d *stalledTranslation) Translate(ctx context.Context, _, _ string, _ []string) ([]string, error) {
	if d.calls.Add(1) == 1 {
		close(d.started)
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

// Use the real scheduler, payment fixtures, HTTP bridge and MySQL ledger. No
// task is completed by the test calling a processor in the scheduler's place.
func testCommerceIsolation(t *testing.T, db *gorm.DB, cfg Config, customer, admin Principal, peer *purchasePeer, first, second storage.PlanVersion) {
	ctx := context.Background()
	slow := &stalledTranslation{started: make(chan struct{})}
	cfg.TranslationFactory = func(string, string) (ports.Translator, error) { return slow, nil }
	s, err := New(ctx, db, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveTranslationSettings(ctx, admin, TranslationSettingsInput{Edition: "free", SourceLocale: "zh-CN", APIKey: "worker-test"}); err != nil {
		t.Fatal(err)
	}
	checkout := func(plan storage.PlanVersion) storage.Payment {
		t.Helper()
		key, err := security.ID()
		if err != nil {
			t.Fatal(err)
		}
		order, err := s.CreateOrder(ctx, customer, CheckoutInput{ProductID: plan.ProductID, PlanVersionID: plan.ID, Provider: "stripe", Environment: "sandbox", IdempotencyKey: key})
		if err != nil {
			t.Fatal(err)
		}
		var payment storage.Payment
		if err := db.First(&payment, "order_id = ?", order.ID).Error; err != nil {
			t.Fatal(err)
		}
		return payment
	}
	webhook, scheduled := checkout(first), checkout(second)
	setPause := func(paused bool) {
		t.Helper()
		if err := db.Model(&storage.InstanceSettings{}).Where("id = 1").Update("recovery_required", paused).Error; err != nil {
			t.Fatal(err)
		}
	}
	setPause(true)
	defer setPause(false)
	workerCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); s.RunCommerce(workerCtx) }()
	shutdown := func() {
		t.Helper()
		stop()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("commerce workers did not exit on cancellation")
		}
	}
	defer shutdown()
	wait := func(name string, timeout time.Duration, condition func() bool) {
		t.Helper()
		deadline := time.Now().Add(timeout)
		for !condition() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s, worker status: %+v", name, s.commerce.snapshot())
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	wait("restore gate", 4*time.Second, func() bool {
		p := s.commerce.snapshot()
		return p[eventWorker].state == "paused" && p[authorizationWorker].state == "paused" && p[transitionWorker].state == "paused"
	})
	if p := s.commerce.snapshot()[identityWorker]; p.state == "paused" || p.heartbeat.IsZero() {
		t.Fatal("recovery blocked identity invalidation")
	}
	setPause(false)
	select {
	case <-slow.started:
	case <-time.After(8 * time.Second):
		t.Fatal("translation was not claimed")
	}
	eventID, err := security.ID()
	if err != nil {
		t.Fatal(err)
	}
	event := ports.VerifiedEvent{ID: eventID, Kind: "checkout.session.completed", ResourceID: *webhook.ExternalCheckoutID, Environment: ports.Sandbox}
	if err := db.Create(&storage.PaymentEvent{ID: eventID, AccountID: webhook.AccountID, ExternalEventID: eventID,
		Kind: event.Kind, BodyHash: securityDigest(marshal(event)), VerifiedPayload: marshal(event), Status: "pending",
		VerifiedAt: now(), AvailableAt: now().Add(-time.Second)}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&scheduled).Update("next_check_at", now().Add(-time.Second)).Error; err != nil {
		t.Fatal(err)
	}
	// The licensing peer only reports applied after receiving the snapshot.
	wait("verified callback, scheduled settlement and both authorizations", 19*time.Second, func() bool {
		peer.mu.Lock()
		for id, snapshot := range peer.events {
			if snapshot.LaunchProductID == first.ProductID || snapshot.LaunchProductID == second.ProductID {
				peer.states[id] = "applied"
			}
		}
		peer.mu.Unlock()
		var count int64
		if err := db.Model(&storage.Entitlement{}).Where("product_id IN ? AND status = 'active' AND desired_version = 1 AND applied_version = 1", []string{first.ProductID, second.ProductID}).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		return count == 2
	})
	var receipt storage.PaymentEvent
	if err := db.First(&receipt, "id = ?", eventID).Error; err != nil || receipt.Status != "processed" {
		t.Fatal("webhook was not processed", err, receipt.Status)
	}
	request, err := s.RequestRefund(ctx, customer, webhook.OrderID, "isolated worker refund")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ApproveRefund(ctx, admin, request.ID, "isolated worker approval"); err != nil {
		t.Fatal(err)
	}
	wait("refund while DeepL is blocked", 7*time.Second, func() bool {
		var row storage.Order
		return db.First(&row, "id = ?", webhook.OrderID).Error == nil && row.Status == "refunded"
	})
	report, err := s.OperationalReadiness(ctx, admin, "")
	if err != nil || len(report.Workers) != int(workerCount) {
		t.Fatalf("worker queue statistics: %v %+v", err, report.Workers)
	}
	tr := report.Workers[translationWorker]
	if tr.State != "running" || tr.Queued < 1 || tr.Heartbeat == nil || slow.calls.Load() != 1 {
		t.Fatalf("translation consumer overlapped or stalled unexpectedly: %+v, calls=%d", tr, slow.calls.Load())
	}
	var interrupted storage.TranslationTask
	if err := db.First(&interrupted, "status = 'running'").Error; err != nil {
		t.Fatal(err)
	}
	shutdown()
	var held int64
	if err := db.Model(&storage.TranslationTask{}).Where("status = 'running' OR attempts <> 0 OR lease_token IS NOT NULL").Count(&held).Error; err != nil || held != 0 {
		t.Fatal("shutdown lost a translation claim or consumed a retry", held, err)
	}
	if err := db.First(&interrupted, "id = ?", interrupted.ID).Error; err != nil || interrupted.Status != "pending" || interrupted.AvailableAt.After(now()) {
		t.Fatal("translation was not released for restart", err)
	}
	// Put the interrupted row at the head of the fixture's existing backlog.
	if err := db.Model(&interrupted).Update("available_at", now().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	cfg.TranslationFactory = func(string, string) (ports.Translator, error) { return contentTranslationStub{}, nil }
	restarted, err := New(ctx, db, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if handled, err := restarted.ProcessTranslation(ctx); err != nil || !handled {
		t.Fatal("restart did not claim translation", err)
	}
	var completed storage.TranslationTask
	if err := db.First(&completed, "id = ?", interrupted.ID).Error; err != nil || completed.Status != "succeeded" || completed.Attempts != 1 {
		t.Fatal("interrupted translation did not finish after restart", completed.Status, err)
	}
}

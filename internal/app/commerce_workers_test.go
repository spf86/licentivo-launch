package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestPaymentLockSerializesOnlyMatchingOrders(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var runtime commerceRuntime
		release, err := runtime.lockPayment(t.Context(), "a")
		if err != nil {
			t.Fatal(err)
		}
		waiting, cancel := context.WithCancel(t.Context())
		defer cancel()
		resumed := make(chan error, 1)
		go func() {
			unlock, err := runtime.lockPayment(waiting, "a")
			if err == nil {
				unlock()
			}
			resumed <- err
		}()
		synctest.Wait()
		select {
		case <-resumed:
			t.Fatal("same order admitted a second reconciliation")
		default:
		}
		other, err := runtime.lockPayment(t.Context(), "b")
		if err != nil {
			t.Fatal(err)
		}
		other()
		cancel()
		if err := <-resumed; !errors.Is(err, context.Canceled) {
			t.Fatal("waiter did not cancel", err)
		}
		go func() {
			unlock, err := runtime.lockPayment(t.Context(), "a")
			if err == nil {
				unlock()
			}
			resumed <- err
		}()
		synctest.Wait()
		release()
		if err := <-resumed; err != nil {
			t.Fatal(err)
		}
		if _, exists := runtime.payments.Load("a"); exists {
			t.Fatal("completed payment retained a lock")
		}
	})
}

func TestCommerceTickerNeverOverlapsOrLosesShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var s Service
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		var wg sync.WaitGroup
		calls := 0
		job := commerceWorker{interval: time.Second, run: func(ctx context.Context) error {
			calls++
			if calls == 1 {
				return errors.New("temporary failure")
			}
			<-ctx.Done()
			return ctx.Err()
		}}
		wg.Go(func() { s.runCommerceWorker(ctx, identityWorker, job) })
		synctest.Wait()
		time.Sleep(time.Second)
		synctest.Wait()
		if p := s.commerce.snapshot()[identityWorker]; p.state != "failed" || p.failures != 1 {
			t.Fatalf("missing failure: %+v", p)
		}
		time.Sleep(20 * time.Second)
		synctest.Wait()
		if calls != 2 || s.commerce.snapshot()[identityWorker].state != "running" {
			t.Fatal("overlapping or abandoned worker", calls)
		}
		stop()
		wg.Wait()
		if p := s.commerce.snapshot()[identityWorker]; p.state != "stopped" || p.failures != 1 {
			t.Fatalf("unclean stop: %+v", p)
		}
	})
}

func TestQueueBatchStopsOnEmptyErrorCancellationOrLimit(t *testing.T) {
	for _, test := range []struct {
		name string
		want int
		err  error
	}{
		{"empty", 1, nil}, {"error", 1, errors.New("provider error")}, {"cancel", 1, context.Canceled}, {"full", 3, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			calls := 0
			var runtime commerceRuntime
			run := runtime.drainQueue(eventWorker, 3, func(context.Context) (bool, error) {
				calls++
				switch test.name {
				case "empty":
					return false, nil
				case "error":
					return true, test.err
				case "cancel":
					stop()
				}
				return true, nil
			})
			if err := run(ctx); !errors.Is(err, test.err) || calls != test.want {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
}

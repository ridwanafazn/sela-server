//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/modules/job"
)

func TestWorkerRunConcurrentClaimsEachJobOnce(t *testing.T) {
	router, db := newAPI(t, testConfig())
	user := newTestUser(t, router)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	queue := job.NewQueue(db.Gorm)
	const jobs = 10
	for index := 0; index < jobs; index++ {
		payload, err := json.Marshal(map[string]int{"index": index})
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		key := uuid.NewString()
		if _, _, err := queue.EnqueueIdempotent(ctx, &job.Job{
			UserID:         &user.User.ID,
			JobType:        "test.concurrency",
			Payload:        payload,
			IdempotencyKey: &key,
			RunAt:          time.Now().UTC(),
			MaxAttempts:    1,
		}); err != nil {
			t.Fatalf("enqueue job: %v", err)
		}
	}

	var processed atomic.Int32
	var mu sync.Mutex
	seen := make(map[string]bool, jobs)
	done := make(chan struct{}, jobs)
	worker := job.NewWorker(queue, map[string]job.Handler{
		"test.concurrency": job.HandlerFunc(func(ctx context.Context, claimed *job.Job) error {
			mu.Lock()
			if seen[claimed.ID] {
				t.Errorf("job %s was claimed twice", claimed.ID)
			}
			seen[claimed.ID] = true
			mu.Unlock()
			time.Sleep(20 * time.Millisecond)
			processed.Add(1)
			done <- struct{}{}
			return nil
		}),
	}, fmt.Sprintf("concurrency-test-%d", time.Now().UnixNano()), 10*time.Millisecond, testLogger())

	workerErr := make(chan error, 1)
	go func() {
		workerErr <- worker.RunConcurrent(ctx, 4)
	}()

	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for index := 0; index < jobs; index++ {
		select {
		case <-done:
		case <-timeout.C:
			t.Fatalf("timed out after %d/%d jobs", processed.Load(), jobs)
		}
	}
	cancel()
	select {
	case err := <-workerErr:
		if err != nil {
			t.Fatalf("worker returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not stop after cancellation")
	}

	if got := processed.Load(); got != jobs {
		t.Fatalf("processed = %d, want %d", got, jobs)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != jobs {
		t.Fatalf("unique jobs = %d, want %d", len(seen), jobs)
	}
}

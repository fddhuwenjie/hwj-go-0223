package crowdfund

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"testing"
	"time"
)

type manualClock struct {
	mu  sync.RWMutex
	now time.Time
}

func (c *manualClock) Now() time.Time      { c.mu.RLock(); defer c.mu.RUnlock(); return c.now }
func (c *manualClock) Set(value time.Time) { c.mu.Lock(); c.now = value; c.mu.Unlock() }

func newProject(t *testing.T, target int64) (*Service, *manualClock, time.Time) {
	t.Helper()
	start := time.Date(2035, 4, 5, 6, 7, 8, 0, time.UTC)
	deadline := start.Add(time.Hour)
	clock := &manualClock{now: start}
	service := NewService(clock)
	if _, err := service.CreateProject("project-1", target, deadline); err != nil {
		t.Fatal(err)
	}
	return service, clock, deadline
}

func TestPledgeAdjustmentWithdrawalAndReplay(t *testing.T) {
	service, _, _ := newProject(t, 1000)
	first, err := service.AdjustPledge("project-1", "alice", "req-1", 700)
	if err != nil || first.AmountCents != 700 {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	replayed, err := service.AdjustPledge("project-1", "alice", "req-1", 700)
	if err != nil || replayed != first {
		t.Fatalf("replay=%+v err=%v", replayed, err)
	}
	if _, err := service.AdjustPledge("project-1", "alice", "req-1", 800); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("conflict=%v", err)
	}
	if _, err := service.AdjustPledge("project-1", "alice", "req-2", -200); err != nil {
		t.Fatal(err)
	}
	withdrawn, err := service.Withdraw("project-1", "alice", "withdraw-1")
	if err != nil || withdrawn.AmountCents != 0 {
		t.Fatalf("withdraw=%+v err=%v", withdrawn, err)
	}
	project, _ := service.GetProject("project-1")
	if project.TotalCents != 0 || len(project.Pledges) != 0 {
		t.Fatalf("project=%+v", project)
	}
}

func TestDeadlineBoundaryAndDeterministicSettlement(t *testing.T) {
	service, clock, deadline := newProject(t, 1000)
	_, _ = service.AdjustPledge("project-1", "zoe", "z", 400)
	_, _ = service.AdjustPledge("project-1", "alice", "a", 600)
	clock.Set(deadline)
	if _, err := service.AdjustPledge("project-1", "bob", "late", 100); !errors.Is(err, ErrDeadlinePassed) {
		t.Fatalf("late=%v", err)
	}
	settled, err := service.Settle("project-1", "settle-1")
	if err != nil || settled.Status != StatusSucceeded {
		t.Fatalf("settled=%+v err=%v", settled, err)
	}
	if len(settled.CollectionList) != 2 || settled.CollectionList[0].UserID != "alice" || settled.CollectionList[1].UserID != "zoe" {
		t.Fatalf("collection=%+v", settled.CollectionList)
	}
	replayed, err := service.Settle("project-1", "another-request")
	if err != nil || replayed.SettledAt != settled.SettledAt {
		t.Fatalf("replay=%+v err=%v", replayed, err)
	}
}

func TestFailedSettlementHasNoCollection(t *testing.T) {
	service, clock, deadline := newProject(t, 1000)
	_, _ = service.AdjustPledge("project-1", "alice", "a", 400)
	clock.Set(deadline)
	settled, err := service.Settle("project-1", "settle")
	if err != nil || settled.Status != StatusFailed || settled.CollectionList != nil {
		t.Fatalf("settled=%+v err=%v", settled, err)
	}
}

func TestProjectTotalCannotOverflow(t *testing.T) {
	service, _, _ := newProject(t, math.MaxInt64)
	if _, err := service.AdjustPledge("project-1", "alice", "a", math.MaxInt64); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AdjustPledge("project-1", "bob", "b", 1); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("overflow adjustment error = %v", err)
	}
	project, err := service.GetProject("project-1")
	if err != nil || project.TotalCents != math.MaxInt64 {
		t.Fatalf("project=%+v err=%v", project, err)
	}
}

func TestConcurrentPledgesAndSettlementReplay(t *testing.T) {
	service, clock, deadline := newProject(t, 2000)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := service.AdjustPledge("project-1", fmt.Sprintf("user-%02d", i), fmt.Sprintf("req-%02d", i), 100); err != nil {
				t.Errorf("adjust %d: %v", i, err)
			}
		}(i)
	}
	wg.Wait()
	clock.Set(deadline)
	results := make(chan Settlement, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			value, err := service.Settle("project-1", fmt.Sprintf("settle-%d", i))
			if err != nil {
				t.Errorf("settle: %v", err)
				return
			}
			results <- value
		}(i)
	}
	wg.Wait()
	close(results)
	var first *Settlement
	for value := range results {
		if value.Status != StatusSucceeded || value.TotalCents != 2000 || len(value.CollectionList) != 20 {
			t.Fatalf("value=%+v", value)
		}
		if first == nil {
			copy := value
			first = &copy
		} else if value.SettledAt != first.SettledAt {
			t.Fatal("settlement was not idempotent")
		}
	}
}

func TestWithdrawDeadlineBoundaryPreservesPledge(t *testing.T) {
	service, clock, deadline := newProject(t, 1000)
	if _, err := service.AdjustPledge("project-1", "alice", "req-1", 500); err != nil {
		t.Fatal(err)
	}
	clock.Set(deadline)
	// At the deadline instant all pledge changes must be rejected.
	if _, err := service.Withdraw("project-1", "alice", "withdraw-1"); !errors.Is(err, ErrDeadlinePassed) {
		t.Fatalf("want deadline_passed at boundary, got %v", err)
	}
	// The failed request must not have modified state: pledge and total stay intact.
	project, _ := service.GetProject("project-1")
	if len(project.Pledges) != 1 || project.Pledges[0].AmountCents != 500 || project.TotalCents != 500 {
		t.Fatalf("state changed after failed withdraw: %+v", project)
	}
}

func TestWithdrawBeforeDeadlineAndIdempotentReplay(t *testing.T) {
	service, clock, deadline := newProject(t, 1000)
	if _, err := service.AdjustPledge("project-1", "alice", "req-1", 500); err != nil {
		t.Fatal(err)
	}
	clock.Set(deadline.Add(-time.Millisecond))
	first, err := service.Withdraw("project-1", "alice", "withdraw-1")
	if err != nil || first.AmountCents != 0 {
		t.Fatalf("withdraw=%+v err=%v", first, err)
	}
	project, _ := service.GetProject("project-1")
	if len(project.Pledges) != 0 || project.TotalCents != 0 {
		t.Fatalf("project=%+v", project)
	}
	// Idempotent replay of the same withdraw request returns the same result.
	replayed, err := service.Withdraw("project-1", "alice", "withdraw-1")
	if err != nil || replayed != first {
		t.Fatalf("replay=%+v err=%v", replayed, err)
	}
}

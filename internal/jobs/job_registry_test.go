package jobs

import (
	"math"
	"testing"
	"time"
)

func TestRegister_Collisions_SkipsActiveAndRetainedIDs(t *testing.T) {
	registry := newJobRegistry(drawSequence(t, math.MaxUint32, 0, 1, math.MaxUint32, 0, 1, 27))
	now := time.Now()
	registerJob(t, &registry, now, "ffffffff")
	registerJob(t, &registry, now, "00000000")
	retained := registerJob(t, &registry, now, "00000001")
	retained.completedAt = now.Add(-logRetention)
	retained.job.Delivery = Accepted
	retained.job.Result.State = Finished

	registerJob(t, &registry, now, "0000001b")
	for _, id := range []string{"ffffffff", "00000000", "00000001"} {
		if _, err := registry.find(id, id); err != nil {
			t.Fatal("lost a reserved ID")
		}
	}
}

func TestRegister_ExpiredJob_ReusesIDAfterPruningBeforeAllocation(t *testing.T) {
	registry := newJobRegistry(drawSequence(t, 42, 42))
	now := time.Now()
	expired := registerJob(t, &registry, now, "0000002a")
	expired.completedAt = now.Add(-logRetention - time.Nanosecond)
	expired.job.Delivery = Accepted
	expired.job.Result.State = Finished

	next := &execution{thread: "another"}
	if err := registry.register(t.Context(), next, now, fixtureLog{}); err != nil || next.job.ID != expired.job.ID {
		t.Fatal("expired ID was not released during registration")
	}
	if _, err := registry.find(expired.thread, expired.job.ID); err == nil || registry.latest[expired.thread] != nil {
		t.Fatal("previous thread retained access")
	}
	if stored, err := registry.find(next.thread, next.job.ID); err != nil || stored != next {
		t.Fatal("new thread cannot access reused ID")
	}
}

func registerJob(t *testing.T, registry *jobRegistry, now time.Time, expected string) *execution {
	t.Helper()
	entry := &execution{thread: expected, job: Job{Delivery: Pending, Result: Result{State: Running}}}
	if err := registry.register(t.Context(), entry, now, fixtureLog{}); err != nil || entry.job.ID != expected {
		t.Fatalf("expected %s, got %s (%v)", expected, entry.job.ID, err)
	}
	return entry
}

func TestRegister_ConstantCollision_LeavesOriginalJobIntact(t *testing.T) {
	registry := newJobRegistry(func() uint32 { return 42 })
	now := time.Now()
	original := registerJob(t, &registry, now, "0000002a")
	if err := registry.register(t.Context(), &execution{thread: "other"}, now, fixtureLog{}); err == nil {
		t.Fatal("accepted a duplicate ID")
	}
	if stored, err := registry.find(original.thread, original.job.ID); err != nil || stored != original {
		t.Fatal("collision replaced original job")
	}
}

func drawSequence(t *testing.T, values ...uint32) func() uint32 {
	t.Helper()
	return func() uint32 {
		t.Helper()
		if len(values) == 0 {
			t.Fatal("unexpected extra ID draw")
		}
		value := values[0]
		values = values[1:]
		return value
	}
}

func TestRegister_IDUsedByAnotherProcess_RetriesReservation(t *testing.T) {
	registry := newJobRegistry(drawSequence(t, 42, 17))
	entry := &execution{thread: "origin"}
	err := registry.register(t.Context(), entry, time.Now(), fixtureLog{occupied: "0000002a"})
	if err != nil || entry.job.ID != "00000011" {
		t.Fatal("failed to reserve a different file")
	}
}

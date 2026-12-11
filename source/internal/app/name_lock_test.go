package app

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestNameLockerSerialisesSameName(t *testing.T) {
	var locks nameLocker

	unlockFirst, err := locks.Lock(context.Background(), "report.txt")
	if err != nil {
		t.Fatal(err)
	}

	acquired := make(chan func(), 1)
	go func() {
		unlock, lockErr := locks.Lock(context.Background(), "report.txt")
		if lockErr == nil {
			acquired <- unlock
		}
	}()

	select {
	case unlock := <-acquired:
		unlock()
		t.Fatal("second lock acquired before first was released")
	case <-time.After(50 * time.Millisecond):
	}

	unlockFirst()

	select {
	case unlock := <-acquired:
		unlock()
	case <-time.After(time.Second):
		t.Fatal("second lock did not acquire after first was released")
	}
}

func TestNameLockerAllowsDifferentNames(t *testing.T) {
	var locks nameLocker

	unlock, err := locks.Lock(context.Background(), "one.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()

	otherUnlock, err := locks.Lock(context.Background(), "two.txt")
	if err != nil {
		t.Fatalf("different filename was blocked: %v", err)
	}
	otherUnlock()
}

func TestNameLockerHonoursCancelledContext(t *testing.T) {
	var locks nameLocker

	unlock, err := locks.Lock(context.Background(), "report.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = locks.Lock(ctx, "report.txt")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}

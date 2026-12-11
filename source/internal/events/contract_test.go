//go:build acceptance

package events

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func event(n string) Event {
	return Event{ID: n, Kind: "file.added", Origin: "node-a", Name: n + ".txt"}
}

func receive(t *testing.T, s *Subscription, want Event) {
	t.Helper()
	select {
	case got, ok := <-s.C:
		if !ok || got != want {
			t.Fatalf("event got=%+v open=%v want=%+v", got, ok, want)
		}
	case <-time.After(time.Second):
		t.Fatal("event delivery timed out")
	}
}

func TestTwoSubscribersAndTopics(t *testing.T) {
	b, _ := New(2)
	defer b.Close()
	a, e := b.Subscribe("file.added")
	if e != nil {
		t.Fatal(e)
	}
	c, e := b.Subscribe("file.added")
	if e != nil {
		t.Fatal(e)
	}
	other, e := b.Subscribe("peer.expired")
	if e != nil {
		t.Fatal(e)
	}
	d, e := b.Publish(event("one"))
	if e != nil || d != (Delivery{Delivered: 2}) {
		t.Fatalf("delivery %+v %v", d, e)
	}
	receive(t, a, event("one"))
	receive(t, c, event("one"))
	select {
	case <-other.C:
		t.Fatal("wrong topic delivered")
	default:
	}
}

func TestSlowSubscriberDropsNewest(t *testing.T) {
	b, _ := New(1)
	defer b.Close()
	s, e := b.Subscribe("file.added")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = b.Publish(event("first")); e != nil {
		t.Fatal(e)
	}
	result := make(chan Delivery, 1)
	failure := make(chan error, 1)
	go func() { d, e := b.Publish(event("second")); result <- d; failure <- e }()
	select {
	case d := <-result:
		if e := <-failure; e != nil || d != (Delivery{Dropped: 1}) {
			t.Fatalf("drop %+v %v", d, e)
		}
	case <-time.After(time.Second):
		t.Fatal("slow consumer blocked publisher")
	}
	receive(t, s, event("first"))
}

func TestCancelAndCloseAreIdempotent(t *testing.T) {
	b, _ := New(1)
	s, e := b.Subscribe("file.added")
	if e != nil {
		t.Fatal(e)
	}
	s.Cancel()
	s.Cancel()
	select {
	case _, ok := <-s.C:
		if ok {
			t.Fatal("cancel left channel open")
		}
	case <-time.After(time.Second):
		t.Fatal("cancel did not close")
	}
	if e = b.Close(); e != nil {
		t.Fatal(e)
	}
	if e = b.Close(); e != nil {
		t.Fatal(e)
	}
	if _, e = b.Publish(event("late")); !errors.Is(e, ErrClosed) {
		t.Fatalf("publish after close: %v", e)
	}
	if _, e = b.Subscribe("file.added"); !errors.Is(e, ErrClosed) {
		t.Fatalf("subscribe after close: %v", e)
	}
}

func TestPublishCancelCloseConcurrent(t *testing.T) {
	b, err := New(8)
	if err != nil {
		t.Fatal(err)
	}

	sub, err := b.Subscribe("file.added")
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	failures := make(chan error, 20)

	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()

			_, publishErr := b.Publish(event("concurrent-" + strconv.Itoa(n)))
			if publishErr != nil && !errors.Is(publishErr, ErrClosed) {
				failures <- publishErr
			}

			sub.Cancel()

			if closeErr := b.Close(); closeErr != nil {
				failures <- closeErr
			}
		}(i)
	}

	wg.Wait()
	close(failures)

	for err := range failures {
		t.Errorf("unexpected concurrent operation error: %v", err)
	}

	deadline := time.NewTimer(time.Second)
	defer deadline.Stop()

	for {
		select {
		case _, ok := <-sub.C:
			if !ok {
				goto channelClosed
			}
		case <-deadline.C:
			t.Fatal("subscription channel did not close after concurrent shutdown")
		}
	}

channelClosed:
	if _, err := b.Publish(event("after-close")); !errors.Is(err, ErrClosed) {
		t.Fatalf("publish after concurrent shutdown = %v, want ErrClosed", err)
	}

	if _, err := b.Subscribe("file.added"); !errors.Is(err, ErrClosed) {
		t.Fatalf("subscribe after concurrent shutdown = %v, want ErrClosed", err)
	}

	if err := b.Close(); err != nil {
		t.Fatalf("repeated Close: %v", err)
	}
}

func TestInvalidEventRejected(t *testing.T) {
	b, _ := New(1)
	defer b.Close()
	if _, e := b.Subscribe(""); e == nil {
		t.Fatal("empty topic accepted")
	}
	if _, e := b.Publish(Event{}); e == nil {
		t.Fatal("empty event accepted")
	}
}

func TestForwardDeliversThenCancels(t *testing.T) {
	b, _ := New(2)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sent := make(chan Event, 1)
	done := make(chan error, 1)
	go func() {
		done <- b.Forward(ctx, "file.added", func(ctx context.Context, e Event) error {
			select {
			case sent <- e:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	// Publish until the worker has subscribed; this is bounded and does not require
	// an implementation-specific sleep to assume goroutine scheduling order.
	deadline := time.NewTimer(time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	sequence := 0
	for {
		select {
		case <-tick.C:
			sequence++
			_, _ = b.Publish(event("forward-" + strconv.Itoa(sequence)))
		case got := <-sent:
			if got.Kind != "file.added" ||
				got.Origin != "node-a" ||
				got.ID == "" ||
				got.Name != got.ID+".txt" {
				t.Fatal("forward changed event")
			}
			cancel()
			select {
			case <-done:
				return
			case <-time.After(time.Second):
				t.Fatal("forward ignored cancellation")
			}
		case e := <-done:
			t.Fatalf("forward stopped early: %v", e)
		case <-deadline.C:
			t.Fatal("forward did not deliver")
		}
	}
}

func TestForwardDropHandlerContinuesAfterFailedEvent(t *testing.T) {
	b, err := New(4)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	sub, err := b.Subscribe("file.added")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dropped := make(chan Event, 1)
	delivered := make(chan Event, 1)
	done := make(chan error, 1)
	firstAttempts := 0

	go func() {
		done <- b.ForwardSubscriptionWithDropHandler(
			ctx,
			sub,
			func(_ context.Context, e Event) error {
				if e.ID == "failed-event" {
					firstAttempts++
					return errors.New("peer unavailable")
				}
				delivered <- e
				return nil
			},
			func(e Event, deliveryErr error) {
				if deliveryErr == nil {
					t.Error("drop handler received nil error")
				}
				dropped <- e
			},
		)
	}()

	_, err = b.Publish(Event{
		ID: "failed-event", Kind: "file.added", Origin: "node-a", Name: "failed.txt",
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = b.Publish(Event{
		ID: "next-event", Kind: "file.added", Origin: "node-a", Name: "next.txt",
	})
	if err != nil {
		t.Fatal(err)
	}

	select {
	case e := <-dropped:
		if e.ID != "failed-event" {
			t.Fatalf("dropped event ID = %q, want failed-event", e.ID)
		}
	case <-time.After(time.Second):
		t.Fatal("failed event was not reported as dropped")
	}

	select {
	case e := <-delivered:
		if e.ID != "next-event" {
			t.Fatalf("next delivered event ID = %q, want next-event", e.ID)
		}
	case <-time.After(time.Second):
		t.Fatal("forwarder did not continue to the next event")
	}

	if firstAttempts != forwardMaxAttempts {
		t.Fatalf("failed event attempts = %d, want %d", firstAttempts, forwardMaxAttempts)
	}

	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("forwarder error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("forwarder did not stop after cancellation")
	}
}

func TestCapacityBoundaries(t *testing.T) {
	for _, capacity := range []int{1, 1024} {
		b, err := New(capacity)
		if err != nil {
			t.Fatalf("New(%d): %v", capacity, err)
		}
		if err := b.Close(); err != nil {
			t.Fatal(err)
		}
	}

	for _, capacity := range []int{0, -1, 1025} {
		if b, err := New(capacity); err == nil || b != nil {
			t.Fatalf("New(%d) = (%v, %v), want error and nil bus", capacity, b, err)
		}
	}
}

func TestInvalidEventFieldsRejected(t *testing.T) {
	b, err := New(2)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	valid := event("valid")
	cases := []struct {
		name  string
		event Event
	}{
		{"empty ID", Event{Kind: valid.Kind, Origin: valid.Origin, Name: valid.Name}},
		{"whitespace ID", Event{ID: " padded ", Kind: valid.Kind, Origin: valid.Origin, Name: valid.Name}},
		{"oversized ID", Event{ID: strings.Repeat("x", 129), Kind: valid.Kind, Origin: valid.Origin, Name: valid.Name}},
		{"empty topic", Event{ID: valid.ID, Origin: valid.Origin, Name: valid.Name}},
		{"whitespace topic", Event{ID: valid.ID, Kind: " file.added", Origin: valid.Origin, Name: valid.Name}},
		{"invalid origin", Event{ID: valid.ID, Kind: valid.Kind, Origin: "bad origin", Name: valid.Name}},
		{"empty name", Event{ID: valid.ID, Kind: valid.Kind, Origin: valid.Origin}},
		{"path name", Event{ID: valid.ID, Kind: valid.Kind, Origin: valid.Origin, Name: "../secret.txt"}},
		{"oversized name", Event{ID: valid.ID, Kind: valid.Kind, Origin: valid.Origin, Name: strings.Repeat("x", 129)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := b.Publish(tc.event); err == nil {
				t.Fatal("invalid event was accepted")
			}
		})
	}
}

func TestDroppedEventIsRememberedAsDuplicate(t *testing.T) {
	b, err := New(1)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	sub, err := b.Subscribe("file.added")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := b.Publish(event("fills-queue")); err != nil {
		t.Fatal(err)
	}

	dropped := event("dropped-event")
	result, err := b.Publish(dropped)
	if err != nil || result != (Delivery{Dropped: 1}) {
		t.Fatalf("first publication = %+v, %v; want one drop", result, err)
	}

	result, err = b.Publish(dropped)
	if err != nil || result != (Delivery{Duplicate: true}) {
		t.Fatalf("duplicate publication = %+v, %v; want duplicate", result, err)
	}

	receive(t, sub, event("fills-queue"))
}

func TestForwardStopsWhenBusCloses(t *testing.T) {
	b, err := New(1)
	if err != nil {
		t.Fatal(err)
	}

	sub, err := b.Subscribe("file.added")
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		done <- b.ForwardSubscription(
			context.Background(),
			sub,
			func(context.Context, Event) error {
				return nil
			},
		)
	}()

	if err := b.Close(); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("forward returned %v after bus close; want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("forwarder did not stop after bus close")
	}
}

func TestBufferedEventsDrainAfterCancelAndClose(t *testing.T) {
	tests := []struct {
		name     string
		shutDown func(*Bus, *Subscription)
	}{
		{
			name: "cancel",
			shutDown: func(_ *Bus, sub *Subscription) {
				sub.Cancel()
			},
		},
		{
			name: "close",
			shutDown: func(b *Bus, _ *Subscription) {
				if err := b.Close(); err != nil {
					t.Fatalf("Close: %v", err)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := New(1)
			if err != nil {
				t.Fatal(err)
			}
			defer b.Close()

			sub, err := b.Subscribe("file.added")
			if err != nil {
				t.Fatal(err)
			}

			want := event("buffered-" + tt.name)
			delivery, err := b.Publish(want)
			if err != nil {
				t.Fatal(err)
			}
			if delivery != (Delivery{Delivered: 1}) {
				t.Fatalf("Publish delivery = %+v, want one delivered event", delivery)
			}

			tt.shutDown(b, sub)

			select {
			case got, ok := <-sub.C:
				if !ok {
					t.Fatal("channel closed before buffered event was drained")
				}
				if got != want {
					t.Fatalf("received event = %+v, want %+v", got, want)
				}
			case <-time.After(time.Second):
				t.Fatal("buffered event was not available after shutdown")
			}

			select {
			case _, ok := <-sub.C:
				if ok {
					t.Fatal("received an unexpected event after draining buffer")
				}
			case <-time.After(time.Second):
				t.Fatal("channel did not close after buffered event was drained")
			}
		})
	}
}

func TestPublishWhileSubscribersJoinAndLeave(t *testing.T) {
	b, err := New(8)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	const iterations = 100

	start := make(chan struct{})
	failures := make(chan error, 1)

	var wg sync.WaitGroup

	// Publish events continuously while subscriptions are created
	// and cancelled.
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start

		for i := 0; i < iterations; i++ {
			_, err := b.Publish(event("join-leave-" + strconv.Itoa(i)))
			if err != nil {
				select {
				case failures <- err:
				default:
				}
				return
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start

		for i := 0; i < iterations; i++ {
			sub, err := b.Subscribe("file.added")
			if err != nil {
				select {
				case failures <- err:
				default:
				}
				return
			}
			sub.Cancel()
		}
	}()

	close(start)
	wg.Wait()

	select {
	case err := <-failures:
		t.Fatalf("concurrent publication or subscription failed: %v", err)
	default:
	}
}

func TestTwentyEventsFastAndSlowSubscribers(t *testing.T) {
	b, err := New(4)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	fastA, err := b.Subscribe("file.added")
	if err != nil {
		t.Fatal(err)
	}
	fastB, err := b.Subscribe("file.added")
	if err != nil {
		t.Fatal(err)
	}
	slow, err := b.Subscribe("file.added")
	if err != nil {
		t.Fatal(err)
	}

	const total = 20
	var fastACount, fastBCount, slowDelivered, slowDropped int

	for i := 0; i < total; i++ {
		e := event("twenty-" + strconv.Itoa(i))
		delivery, err := b.Publish(e)
		if err != nil {
			t.Fatal(err)
		}
		wantDelivered, wantDropped := 3, 0
		if i >= 4 {
			wantDelivered, wantDropped = 2, 1
		}
		if delivery.Delivered != wantDelivered || delivery.Dropped != wantDropped {
			t.Fatalf("publish %d: delivery=%+v, want %d delivered and %d dropped",
				i, delivery, wantDelivered, wantDropped)
		}

		receive(t, fastA, e)
		fastACount++
		receive(t, fastB, e)
		fastBCount++
	}

	for i := 0; i < 4; i++ {
		got, ok := <-slow.C
		if !ok || got != event("twenty-"+strconv.Itoa(i)) {
			t.Fatalf("slow subscriber event %d: got=%+v open=%v", i, got, ok)
		}
		slowDelivered++
	}

	// The slow queue was full for the remaining 16 publications.
	slowDropped = total - slowDelivered

	if fastACount != total || fastBCount != total {
		t.Fatalf("fast counts = %d and %d, want %d each", fastACount, fastBCount, total)
	}
	if slowDelivered != 4 || slowDropped != 16 {
		t.Fatalf("slow counts = %d delivered, %d dropped; want 4 and 16", slowDelivered, slowDropped)
	}
}

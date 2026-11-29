package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"example.edu/6cc545/cw1/internal/config"
	"example.edu/6cc545/cw1/internal/events"
	"example.edu/6cc545/cw1/internal/model"
	"example.edu/6cc545/cw1/internal/state"
)

func TestForwardEventToPeers(t *testing.T) {
	var received events.Event

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/events" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected content type: %s", r.Header.Get("Content-Type"))
		}

		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Errorf("decode event: %v", err)
		}

		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	registry := state.NewRegistry()

	peer := model.Peer{
		ID:          "node-b",
		HTTPAddress: server.Listener.Addr().String(),
		GRPCAddress: "127.0.0.1:9092",
		Status:      "online",
	}

	if err := registry.Add(peer); err != nil {
		t.Fatal(err)
	}

	event := events.Event{
		ID:     "event-1",
		Kind:   "file.added",
		Origin: "node-a",
		Name:   "notes.txt",
	}

	if err := forwardEventToPeers(
		context.Background(),
		registry,
		"node-a",
		event,
		config.Config{},
	); err != nil {
		t.Fatalf("forward event: %v", err)
	}

	if received != event {
		t.Fatalf("received event = %+v, want %+v", received, event)
	}
}

func TestForwardEventSkipsLocalNode(t *testing.T) {
	requests := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	registry := state.NewRegistry()

	peer := model.Peer{
		ID:          "node-a",
		HTTPAddress: server.Listener.Addr().String(),
		GRPCAddress: "127.0.0.1:9091",
		Status:      "online",
	}

	if err := registry.Add(peer); err != nil {
		t.Fatal(err)
	}

	event := events.Event{
		ID:     "event-2",
		Kind:   "file.added",
		Origin: "node-a",
		Name:   "diagram.txt",
	}

	if err := forwardEventToPeers(
		context.Background(),
		registry,
		"node-a",
		event,
		config.Config{},
	); err != nil {
		t.Fatalf("forward event: %v", err)
	}

	if requests != 0 {
		t.Fatalf("expected no HTTP requests to the local node, got %d", requests)
	}
}

func TestForwardEventRejectsUnsuccessfulPeerResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	registry := state.NewRegistry()

	peer := model.Peer{
		ID:          "node-b",
		HTTPAddress: server.Listener.Addr().String(),
		GRPCAddress: "127.0.0.1:9092",
		Status:      "online",
	}

	if err := registry.Add(peer); err != nil {
		t.Fatal(err)
	}

	event := events.Event{
		ID:     "event-3",
		Kind:   "file.added",
		Origin: "node-a",
		Name:   "notes.txt",
	}

	err := forwardEventToPeers(
		context.Background(),
		registry,
		"node-a",
		event,
		config.Config{},
	)

	if err == nil {
		t.Fatal("expected an error for HTTP 503 response")
	}
}

func TestForwardEventDoesNotRelayRemoteOrigin(t *testing.T) {
	requests := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	registry := state.NewRegistry()
	if err := registry.Add(model.Peer{
		ID:          "node-c",
		HTTPAddress: server.Listener.Addr().String(),
		GRPCAddress: "127.0.0.1:9093",
		Status:      "online",
	}); err != nil {
		t.Fatal(err)
	}

	event := events.Event{
		ID:     "event-from-node-b",
		Kind:   "file.added",
		Origin: "node-b",
		Name:   "notes.txt",
	}

	if err := forwardEventToPeers(
		context.Background(), registry, "node-a", event, config.Config{},
	); err != nil {
		t.Fatalf("forward remote event: %v", err)
	}

	if requests != 0 {
		t.Fatalf("remote-origin event was forwarded %d times; want 0", requests)
	}
}

func TestForwardEventAttemptsRemainingPeersAfterFailure(t *testing.T) {
	goodPeerRequests := 0

	failingServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer failingServer.Close()

	goodServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		goodPeerRequests++
		w.WriteHeader(http.StatusAccepted)
	}))
	defer goodServer.Close()

	registry := state.NewRegistry()

	peers := []model.Peer{
		{
			ID:          "node-b",
			HTTPAddress: failingServer.Listener.Addr().String(),
			GRPCAddress: "127.0.0.1:9092",
			Status:      "online",
		},
		{
			ID:          "node-c",
			HTTPAddress: goodServer.Listener.Addr().String(),
			GRPCAddress: "127.0.0.1:9093",
			Status:      "online",
		},
	}

	for _, peer := range peers {
		if err := registry.Add(peer); err != nil {
			t.Fatal(err)
		}
	}

	event := events.Event{
		ID:     "event-multi-peer",
		Kind:   "file.added",
		Origin: "node-a",
		Name:   "notes.txt",
	}

	err := forwardEventToPeers(
		context.Background(), registry, "node-a", event, config.Config{},
	)

	if err == nil {
		t.Fatal("expected an error for the failed peer")
	}

	if goodPeerRequests != 1 {
		t.Fatalf("successful peer received %d requests; want 1", goodPeerRequests)
	}
}


func TestForwardEventToPeersStopsWhenContextIsCancelled(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
	}))
	defer server.Close()

	registry := state.NewRegistry()
	if err := registry.Add(model.Peer{
		ID:          "node-b",
		HTTPAddress: server.Listener.Addr().String(),
		GRPCAddress: "127.0.0.1:9092",
		Status:      "online",
	}); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)

	go func() {
		done <- forwardEventToPeers(
			ctx,
			registry,
			"node-a",
			events.Event{
				ID:     "cancel-event",
				Kind:   "file.added",
				Origin: "node-a",
				Name:   "notes.txt",
			},
			config.Config{},
		)
	}()

	select {
	case <-started:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("peer did not receive the forwarding request")
	}

	cancel()

	select {
	case err := <-done:
		close(release)
		if err == nil {
			t.Fatal("expected an error after cancelling the request")
		}
	case <-time.After(time.Second):
		close(release)
		t.Fatal("forwarding did not stop after context cancellation")
	}
}

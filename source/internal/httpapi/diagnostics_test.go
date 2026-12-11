package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"example.edu/6cc545/cw1/internal/membership"
	"example.edu/6cc545/cw1/internal/model"
	"example.edu/6cc545/cw1/internal/observability"
	"example.edu/6cc545/cw1/internal/state"
	"example.edu/6cc545/cw1/internal/storage"
)

func TestFinal_DiagnosticSnapshot(t *testing.T) {
	store, err := storage.New(t.TempDir(), 1024)
	if err != nil {
		t.Fatalf("create storage: %v", err)
	}

	for _, name := range []string{"alpha.txt", "beta.txt", "gamma.txt"} {
		content := []byte("diagnostic test content: " + name)
		sum := sha256.Sum256(content)

		if _, err := store.Put(
			context.Background(),
			name,
			bytes.NewReader(content),
			int64(len(content)),
			hex.EncodeToString(sum[:]),
		); err != nil {
			t.Fatalf("store %q: %v", name, err)
		}
	}

	registry := state.NewRegistry()
	for _, id := range []string{"node-b", "node-c"} {
		peer := model.Peer{
			ID:          id,
			HTTPAddress: "https://" + id + ":9444",
			GRPCAddress: id + ":9443",
			Status:      "online",
		}
		if err := registry.Add(peer); err != nil {
			t.Fatalf("register %s: %v", id, err)
		}
	}

	table, err := membership.NewPersistent(8, 5*time.Second, filepath.Join(t.TempDir(), "membership.json"))
	if err != nil {
		t.Fatalf("create persistent membership table: %v", err)
	}

	now := time.Now()
	announcements := []membership.Announcement{
		{ID: "node-b", Address: "https://node-b:9444", Incarnation: 1, Sequence: 1},
		{ID: "node-c", Address: "https://node-c:9444", Incarnation: 1, Sequence: 1},
		{ID: "node-old", Address: "https://node-old:9444", Incarnation: 1, Sequence: 1},
	}
	for _, announcement := range announcements {
		if err := table.Accept(announcement, announcement.ID, now); err != nil {
			t.Fatalf("accept membership for %s: %v", announcement.ID, err)
		}
	}

	expired := table.Expire(now.Add(6 * time.Second))
	if len(expired) != 3 {
		t.Fatalf("expired peers = %v, want all three expired", expired)
	}

	// Reannounce the two live peers after expiry.
	for i, id := range []string{"node-b", "node-c"} {
		announcement := membership.Announcement{
			ID: id, Address: "https://" + id + ":9444",
			Incarnation: 1, Sequence: 2,
		}
		if err := table.Accept(announcement, id, now.Add(7*time.Second)); err != nil {
			t.Fatalf("refresh membership for %s: %v", id, err)
		}
		_ = i
	}

	counters := &observability.Counters{}
	counters.EventReceived()
	counters.EventReceived()
	counters.EventReceived()
	counters.TransferFinished(nil)
	counters.TransferFinished(nil)
	counters.TransferFinished(errors.New("simulated transfer failure"))
	counters.MembershipAccepted()
	counters.MembershipAccepted()
	counters.MembershipAccepted()
	counters.MembershipAccepted()
	counters.MembershipAccepted()
	counters.MembershipExpired(3)

	request := httptest.NewRequest(http.MethodGet, "/v1/diagnostics", nil)
	response := httptest.NewRecorder()

	Diagnostics("node-a", store, registry, table, counters).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("GET /v1/diagnostics status = %d, want %d; body: %s",
			response.Code, http.StatusOK, response.Body.String())
	}

	var got struct {
		NodeID string `json:"node_id"`
		Peers  struct {
			Known  int `json:"known"`
			Active int `json:"active"`
		} `json:"peers"`
		Files struct {
			Count int `json:"count"`
		} `json:"files"`
		Events struct {
			Received uint64 `json:"received"`
		} `json:"events"`
		Transfers struct {
			Attempted uint64 `json:"attempted"`
			Succeeded uint64 `json:"succeeded"`
			Failed    uint64 `json:"failed"`
		} `json:"transfers"`
		Membership struct {
			Active      int    `json:"active"`
			Known       int    `json:"known"`
			Accepted    uint64 `json:"accepted"`
			Expired     uint64 `json:"expired"`
			Incarnation uint64 `json:"incarnation"`
		} `json:"membership"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode diagnostics response: %v", err)
	}

	if got.NodeID != "node-a" {
		t.Errorf("node_id = %q, want node-a", got.NodeID)
	}
	if got.Peers.Known != 2 || got.Peers.Active != 2 {
		t.Errorf("peers = %+v, want known=2 active=2", got.Peers)
	}
	if got.Files.Count != 3 {
		t.Errorf("files.count = %d, want 3", got.Files.Count)
	}
	if got.Events.Received != 3 {
		t.Errorf("events.received = %d, want 3", got.Events.Received)
	}
	if got.Transfers.Attempted != 3 || got.Transfers.Succeeded != 2 || got.Transfers.Failed != 1 {
		t.Errorf("transfers = %+v, want attempted=3 succeeded=2 failed=1", got.Transfers)
	}
	if got.Membership.Active != 2 || got.Membership.Known != 3 ||
		got.Membership.Accepted != 5 || got.Membership.Expired != 3 ||
		got.Membership.Incarnation != 1 {
		t.Errorf("membership = %+v, want active=2 known=3 accepted=5 expired=3 incarnation=1",
			got.Membership)
	}
}

func TestDiagnosticsRejectsNonGET(t *testing.T) {
	handler := Diagnostics("node-a", nil, nil, nil, nil)
	request := httptest.NewRequest(http.MethodPost, "/v1/diagnostics", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /v1/diagnostics status = %d, want %d",
			response.Code, http.StatusMethodNotAllowed)
	}
	if response.Header().Get("Allow") != http.MethodGet {
		t.Errorf("Allow header = %q, want GET", response.Header().Get("Allow"))
	}
}

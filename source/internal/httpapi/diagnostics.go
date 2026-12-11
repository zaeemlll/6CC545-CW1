package httpapi

import (
	"net/http"
	"time"

	"example.edu/6cc545/cw1/internal/membership"
	"example.edu/6cc545/cw1/internal/observability"
	"example.edu/6cc545/cw1/internal/state"
	"example.edu/6cc545/cw1/internal/storage"
)

type diagnosticCount struct {
	Count int `json:"count"`
}

type diagnosticPeers struct {
	Known  int `json:"known"`
	Active int `json:"active"`
}

type diagnosticEvents struct {
	Received uint64 `json:"received"`
}

type diagnosticTransfers struct {
	Attempted uint64 `json:"attempted"`
	Succeeded uint64 `json:"succeeded"`
	Failed    uint64 `json:"failed"`
}

type diagnosticMembership struct {
	Active      int    `json:"active"`
	Known       int    `json:"known"`
	Accepted    uint64 `json:"accepted"`
	Expired     uint64 `json:"expired"`
	Incarnation uint64 `json:"incarnation"`
}

type diagnosticResponse struct {
	NodeID     string               `json:"node_id"`
	Peers      diagnosticPeers      `json:"peers"`
	Files      diagnosticCount      `json:"files"`
	Events     diagnosticEvents     `json:"events"`
	Transfers  diagnosticTransfers  `json:"transfers"`
	Membership diagnosticMembership `json:"membership"`
}

// Diagnostics reports a live snapshot of this node's operational state.
func Diagnostics(
	nodeID string,
	store *storage.Store,
	registry *state.Registry,
	table *membership.Table,
	counters *observability.Counters,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			ErrorJSON(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}

		if store == nil || registry == nil {
			ErrorJSON(w, http.StatusServiceUnavailable, "diagnostics_unavailable")
			return
		}

		files, err := store.Snapshot()
		if err != nil {
			ErrorJSON(w, http.StatusServiceUnavailable, "storage_unavailable")
			return
		}

		counterSnapshot := counters.Snapshot()
		knownPeers := registry.Snapshot()

		activePeers := 0
		membershipKnown := 0
		incarnation := uint64(0)

		if table != nil {
			activePeers = len(table.ActiveSnapshot(time.Now()))
			membershipKnown = len(table.Watermarks())
			incarnation = table.Incarnation()
		}

		response := diagnosticResponse{
			NodeID: nodeID,
			Peers: diagnosticPeers{
				Known:  len(knownPeers),
				Active: activePeers,
			},
			Files: diagnosticCount{
				Count: len(files),
			},
			Events: diagnosticEvents{
				Received: counterSnapshot.EventsReceived,
			},
			Transfers: diagnosticTransfers{
				Attempted: counterSnapshot.TransfersAttempted,
				Succeeded: counterSnapshot.TransfersSucceeded,
				Failed:    counterSnapshot.TransfersFailed,
			},
			Membership: diagnosticMembership{
				Active:      activePeers,
				Known:       membershipKnown,
				Accepted:    counterSnapshot.MembershipAccepted,
				Expired:     counterSnapshot.MembershipExpired,
				Incarnation: incarnation,
			},
		}

		WriteJSON(w, http.StatusOK, response)
	}
}

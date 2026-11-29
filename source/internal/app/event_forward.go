package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"example.edu/6cc545/cw1/internal/config"
	"example.edu/6cc545/cw1/internal/events"
	"example.edu/6cc545/cw1/internal/security"
	"example.edu/6cc545/cw1/internal/state"
)

func forwardEventToPeers(
	ctx context.Context,
	registry *state.Registry,
	nodeID string,
	event events.Event,
	c config.Config,
) error {
	if ctx == nil {
		return fmt.Errorf("forward context is nil")
	}
	if registry == nil {
		return fmt.Errorf("peer registry is nil")
	}

	// Only the originating node forwards an event.
	// Received peer announcements must not be rebroadcast.
	if event.Origin != nodeID {
		return nil
	}

	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode event: %w", err)
	}

	var failures []error

	for _, peer := range registry.Snapshot() {
		if err := ctx.Err(); err != nil {
			failures = append(failures, err)
			break
		}

		// Do not send an event back to this node.
		if peer.ID == nodeID {
			continue
		}

		if err := peer.Validate(); err != nil {
			failures = append(failures, fmt.Errorf("invalid peer %s: %w", peer.ID, err))
			continue
		}

		targetURL := "http://" + peer.HTTPAddress + "/v1/events"
		client := &http.Client{Timeout: 2 * time.Second}

		var transport *http.Transport
		if c.SecurityMode == "required" {
			tlsConfig, err := security.ClientTLS(
				c.TLSCertFile,
				c.TLSKeyFile,
				c.CAFile,
				peer.ID,
			)
			if err != nil {
				failures = append(failures, fmt.Errorf("configure TLS for peer %s: %w", peer.ID, err))
				continue
			}

			transport = &http.Transport{TLSClientConfig: tlsConfig}
			client.Transport = transport
			targetURL = strings.TrimRight(peer.HTTPAddress, "/") + "/v1/peer/announce"
		}

		req, err := http.NewRequestWithContext(
			ctx,
			http.MethodPost,
			targetURL,
			bytes.NewReader(body),
		)
		if err != nil {
			if transport != nil {
				transport.CloseIdleConnections()
			}
			failures = append(failures, fmt.Errorf("create event request for peer %s: %w", peer.ID, err))
			continue
		}

		req.Header.Set("Content-Type", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			if transport != nil {
				transport.CloseIdleConnections()
			}
			failures = append(failures, fmt.Errorf("send event to peer %s: %w", peer.ID, err))
			continue
		}

		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		if transport != nil {
			transport.CloseIdleConnections()
		}

		if resp.StatusCode != http.StatusAccepted &&
			resp.StatusCode != http.StatusOK {
			failures = append(failures, fmt.Errorf(
				"peer %s rejected event with HTTP %d",
				peer.ID,
				resp.StatusCode,
			))
		}
	}

	return errors.Join(failures...)
}

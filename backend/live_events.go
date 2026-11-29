package main

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lib/pq"
)

// Update notifications carry no private data. Clients fetch authorized data
// through existing APIs after each signal. Connections are bounded per process.
type liveUpdateHub struct {
	mu      sync.Mutex
	clients map[int64]map[chan struct{}]struct{}
	total   int
}

func newLiveUpdateHub() *liveUpdateHub {
	return &liveUpdateHub{clients: make(map[int64]map[chan struct{}]struct{})}
}
func (h *liveUpdateHub) subscribe(userID int64) (chan struct{}, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.total >= 100 || len(h.clients[userID]) >= 4 {
		return nil, false
	}
	ch := make(chan struct{}, 1)
	if h.clients[userID] == nil {
		h.clients[userID] = make(map[chan struct{}]struct{})
	}
	h.clients[userID][ch] = struct{}{}
	h.total++
	return ch, true
}
func (h *liveUpdateHub) unsubscribe(userID int64, ch chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.clients[userID][ch]; ok {
		delete(h.clients[userID], ch)
		h.total--
	}
	if len(h.clients[userID]) == 0 {
		delete(h.clients, userID)
	}
}
func (h *liveUpdateHub) signal(userID int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.clients[userID] {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
func (h *liveUpdateHub) signalAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, clients := range h.clients {
		for ch := range clients {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
}

var liveUpdates *liveUpdateHub

func startLiveUpdates(ctx context.Context, databaseURL string) (*pq.Listener, error) {
	listener := pq.NewListener(databaseURL, time.Second, 30*time.Second, nil)
	if err := listener.Listen("referbridge_live_update"); err != nil {
		listener.Close()
		return nil, err
	}
	hub := newLiveUpdateHub()
	liveUpdates = hub
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-listener.Notify:
				if !ok {
					return
				}
				if event == nil {
					hub.signalAll()
					continue
				}
				id, err := strconv.ParseInt(event.Extra, 10, 64)
				if err == nil && id > 0 {
					hub.signal(id)
				}
			}
		}
	}()
	return listener, nil
}

func liveUpdateStream(w http.ResponseWriter, r *http.Request, userID int64) {
	hub := liveUpdates
	if hub == nil {
		fail(w, 503, "Live updates unavailable")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		fail(w, 503, "Live updates unavailable")
		return
	}
	ch, ok := hub.subscribe(userID)
	if !ok {
		fail(w, 503, "Live updates temporarily busy")
		return
	}
	defer hub.unsubscribe(userID, ch)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
		return
	}
	flusher.Flush()
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-deadline.C:
			return
		case <-ch:
			// Recheck the session before every signal, including after revocation.
			var active bool
			token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			err := db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token=$1 AND s.user_id=$2 AND s.expires>now() AND u.email_verified_at IS NOT NULL AND u.suspended_at IS NULL AND u.deleted_at IS NULL)`, tokenDigest(token), userID).Scan(&active)
			if err != nil || !active {
				return
			}
			if _, err = fmt.Fprint(w, "event: update\ndata: {}\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

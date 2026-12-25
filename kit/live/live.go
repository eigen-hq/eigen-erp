// Package live tells open pages what changed, over server-sent events.
package live

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Event is one piece of news. Name says what sort, To whose it is; empty: everyone's.
type Event struct {
	Name string
	To   string
	Data any
}

// Hub hands events to the open pages.
type Hub struct {
	mu   sync.Mutex
	subs map[chan Event]string
}

func New() *Hub { return &Hub{subs: map[chan Event]string{}} }

// Send never waits: a page that does not keep up is cut off and comes back fresh.
func (h *Hub) Send(e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c, sub := range h.subs {
		if e.To != "" && e.To != sub {
			continue
		}
		select {
		case c <- e:
		default:
			delete(h.subs, c)
			close(c)
		}
	}
}

// Here says whether this person has a page open.
func (h *Hub) Here(sub string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, s := range h.subs {
		if s == sub {
			return true
		}
	}
	return false
}

// Serve streams to one page until it closes.
func (h *Hub) Serve(w http.ResponseWriter, r *http.Request, sub string) {
	c := make(chan Event, 256)
	h.mu.Lock()
	h.subs[c] = sub
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if _, ok := h.subs[c]; ok {
			delete(h.subs, c)
			close(c)
		}
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	out := http.NewResponseController(w)
	// Whose news this is: tabs share one connection, and someone else may sign in meanwhile.
	who, _ := json.Marshal(map[string]string{"who": sub})
	fmt.Fprintf(w, "retry: 2000\nevent: hello\ndata: %s\n\n", who)
	_ = out.Flush()
	beat := time.NewTicker(20 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-beat.C:
			if _, err := fmt.Fprint(w, ": \n\n"); err != nil {
				return
			}
		case e, ok := <-c:
			if !ok {
				return
			}
			b, err := json.Marshal(e.Data)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Name, b); err != nil {
				return
			}
		}
		_ = out.Flush()
	}
}

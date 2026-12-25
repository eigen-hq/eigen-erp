// Package live tells open pages what changed, over server-sent events.
package live

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// Event is one piece of news. Name says what sort, To whose it is; empty: everyone's, but for Not.
type Event struct {
	Name    string
	To, Not string
	Data    any
}

// Hub hands events to the open pages.
type Hub struct {
	mu     sync.Mutex
	subs   map[chan Event]string
	closed bool
	said   atomic.Int64
}

func New() *Hub {
	h := &Hub{subs: map[chan Event]string{}}
	h.said.Store(time.Now().UnixMilli()) // higher than before the program started anew
	return h
}

// Said is the number of the last piece of news. What is read now holds everything up to it. A page compares
// it with the number its connection begins at: news from in between it has not heard, and reads again.
func (h *Hub) Said() int64 { return h.said.Load() }

// Beat is how often a connection shows that it lives, and looks whether its person is still signed in.
var Beat = 20 * time.Second

// Send never waits: a page that does not keep up is cut off and comes back fresh.
func (h *Hub) Send(e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.said.Add(1)
	for c, sub := range h.subs {
		if e.To != "" && e.To != sub || e.Not != "" && e.Not == sub {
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

// Close ends every connection: the program stops, and waits for nobody who only listens.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for c := range h.subs {
		delete(h.subs, c)
		close(c)
	}
}

// Serve streams to one page until it closes, or until there says that they are no longer signed in.
func (h *Hub) Serve(w http.ResponseWriter, r *http.Request, sub string, there func() bool) {
	c := make(chan Event, 256)
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		w.WriteHeader(http.StatusServiceUnavailable) // the page tries again, and finds the next one
		return
	}
	h.subs[c] = sub
	said := h.Said()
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
	who, _ := json.Marshal(map[string]any{"who": sub, "said": said})
	fmt.Fprintf(w, "retry: 2000\nevent: hello\ndata: %s\n\n", who)
	_ = out.Flush()
	beat := time.NewTicker(Beat)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-beat.C:
			if !there() {
				return
			}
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

package node

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

func (n *Node) routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /", n.web)
	mux.HandleFunc("GET /healthz", n.health)
	mux.HandleFunc("POST /house/post", n.accept)
	mux.HandleFunc("GET /api/view", n.member(func(w http.ResponseWriter, r *http.Request) {
		v, _ := n.Watch()
		reply(w, http.StatusOK, v)
	}))
	mux.HandleFunc("GET /api/events", n.member(n.events))
	mux.HandleFunc("POST /api/press", n.member(n.pressed))
	return mux
}

// member passes requests to a seated member when this device has no seat, so
// a screen in the public gallery shows the same House.
func (n *Node) member(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		n.mu.Lock()
		phase, guide := n.view.Phase, n.guide
		n.mu.Unlock()
		if phase != "gallery" || guide == "" || r.Header.Get("X-Forwarded-For") != "" {
			h(w, r)
			return
		}
		p := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: guide})
		p.FlushInterval = -1
		p.ServeHTTP(w, r)
	}
}

// health says whether this program is working, not whether the House has a
// quorum. If losing the network made a device unhealthy, an update sent
// during an outage would be rolled back for no reason.
func (n *Node) health(w http.ResponseWriter, r *http.Request) {
	if late := time.Since(time.UnixMilli(n.pulse.Load())); late > 5*time.Second {
		http.Error(w, fmt.Sprintf("the loop last ran %s ago", late.Round(time.Second)), http.StatusServiceUnavailable)
		return
	}
	io.WriteString(w, "ok\n")
}

func (n *Node) accept(w http.ResponseWriter, r *http.Request) {
	var e envelope
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&e); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	select {
	case n.inbox <- e:
	case <-r.Context().Done():
	}
}

func (n *Node) pressed(w http.ResponseWriter, r *http.Request) {
	// A custom header makes browsers ask first, so other websites cannot press the switch.
	if r.Header.Get("X-Switch") == "" {
		http.Error(w, "send the header X-Switch: 1", http.StatusForbidden)
		return
	}
	v, _ := n.Watch()
	switch {
	case v.Phase != "sitting":
		reply(w, http.StatusServiceUnavailable, map[string]string{"error": "The House has not convened."})
	case v.Speaker == 0:
		reply(w, http.StatusServiceUnavailable, map[string]string{"error": fmt.Sprintf("No quorum: %d of %d members are here and %d are needed.", len(v.Present), v.Seats, v.Quorum)})
	default:
		select {
		case n.presses <- struct{}{}:
			reply(w, http.StatusAccepted, map[string]bool{"ok": true})
		default:
			reply(w, http.StatusTooManyRequests, map[string]string{"error": "Order! One at a time."})
		}
	}
}

func (n *Node) events(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	out := http.NewResponseController(w)
	alive := time.NewTicker(10 * time.Second)
	defer alive.Stop()
	for {
		v, changed := n.Watch()
		b, _ := json.Marshal(v)
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil || out.Flush() != nil {
			return
		}
		for waiting := true; waiting; {
			select {
			case <-changed:
				waiting = false
			case <-alive.C:
				if _, err := io.WriteString(w, ": still here\n\n"); err != nil || out.Flush() != nil {
					return
				}
			case <-r.Context().Done():
				return
			}
		}
	}
}

// post delivers mail to one member, in order.
func (n *Node) post(ctx context.Context, letters <-chan letter) {
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 1, IdleConnTimeout: 30 * time.Second}}
	for {
		select {
		case <-ctx.Done():
			client.CloseIdleConnections()
			return
		case l := <-letters:
			b, _ := json.Marshal(l.body)
			req, err := http.NewRequestWithContext(ctx, "POST", "http://"+l.to+"/house/post", bytes.NewReader(b))
			if err != nil {
				continue
			}
			resp, err := client.Do(req)
			if err != nil {
				continue // consensus repeats whatever got lost
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	}
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/https-shubhamsahu/lamp-parliament/internal/node"
	"github.com/https-shubhamsahu/lamp-parliament/web"
)

// preview runs a whole House on one computer: the same program once per seat,
// talking over local sockets. Its page has a plug for every member.
func preview(ctx context.Context) error {
	cfg, err := settings()
	if err != nil {
		return err
	}
	if os.Getenv("SEATS") == "" {
		cfg.Seats = 5
	}
	if err := os.MkdirAll(os.TempDir(), 0o1777); err != nil { // the container image has no /tmp
		return err
	}
	dir, err := os.MkdirTemp("", "lamp-parliament")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	p := &plugs{ctx: ctx, cfg: cfg, dir: dir, off: make([]func(), cfg.Seats), nodes: make([]*node.Node, cfg.Seats)}
	for i := range p.off {
		if err := p.plug(i); err != nil {
			return err
		}
	}
	defer func() {
		for i := range p.off {
			p.unplug(i)
		}
	}()
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", p.page())
	mux.HandleFunc("POST /preview/{seat}/{state}", p.set)
	mux.HandleFunc("/", p.forward)
	srv := &http.Server{Addr: fmt.Sprintf(":%d", cfg.Port), Handler: mux}
	go func() { <-ctx.Done(); srv.Close() }()
	log.Printf("A House of %d on this computer: http://localhost:%d", cfg.Seats, cfg.Port)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		return err
	}
	return nil
}

type plugs struct {
	ctx   context.Context
	cfg   node.Config
	dir   string
	mu    sync.Mutex
	off   []func()     // nil: unplugged
	nodes []*node.Node // the last program each device ran
}

func (p *plugs) port(i int) int { return p.cfg.Port + 1 + i }

func (p *plugs) plug(i int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.off[i] != nil {
		return nil
	}
	c := p.cfg
	c.Port, c.Dir = p.port(i), filepath.Join(p.dir, strconv.Itoa(i))
	c.Beacons = nil
	for j := range p.off {
		if j != i {
			c.Beacons = append(c.Beacons, fmt.Sprintf("127.0.0.1:%d", p.port(j)))
		}
	}
	n, err := node.New(c, web.Handler())
	if err != nil {
		return err
	}
	p.nodes[i] = n
	ctx, cancel := context.WithCancel(p.ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := n.Run(ctx); err != nil {
			log.Printf("device %d: %v", i+1, err)
		}
	}()
	p.off[i] = func() { cancel(); <-done }
	return nil
}

func (p *plugs) unplug(i int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.off[i] != nil {
		p.off[i]()
		p.off[i] = nil
	}
}

func (p *plugs) set(w http.ResponseWriter, r *http.Request) {
	i := p.device(r.PathValue("seat"))
	if i < 0 || r.Header.Get("X-Switch") == "" {
		http.Error(w, "nobody has that seat", http.StatusBadRequest)
		return
	}
	if r.PathValue("state") == "off" {
		p.unplug(i)
	} else if err := p.plug(i); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// device finds who sits in a seat, also after it lost power.
func (p *plugs) device(seat string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, n := range p.nodes {
		if v, _ := n.Watch(); v.Me > 0 && strconv.Itoa(v.Me) == seat {
			return i
		}
	}
	return -1
}

// forward sends a request to the first device that has power.
func (p *plugs) forward(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	alive := -1
	for i, off := range p.off {
		if off != nil {
			alive = i
			break
		}
	}
	p.mu.Unlock()
	if alive < 0 {
		web.Handler().ServeHTTP(w, r)
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", p.port(alive))})
	proxy.FlushInterval = -1
	proxy.ErrorLog = log.New(discard{}, "", 0) // devices lose power all the time here
	proxy.ServeHTTP(w, r)
}

type discard struct{}

func (discard) Write(b []byte) (int, error) { return len(b), nil }

func (p *plugs) page() http.Handler {
	h := web.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "preview", Value: "1", Path: "/", SameSite: http.SameSiteStrictMode})
		h.ServeHTTP(w, r)
	})
}

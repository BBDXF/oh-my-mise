package daemon

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/netx"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/internal/server"
)

// Run is the whole daemon: Web/API server, the optional local CONNECT proxy (net.hosts_ip) and the
// scheduler that keeps caches fresh with the single cache.ttl. It blocks until ctx is cancelled and
// removes daemon.json on the way out, so a foreground `omm serve` leaves nothing behind.
func Run(ctx context.Context, version, addr string, logf func(string, ...any)) error {
	if i, ok := Running(); ok {
		return fmt.Errorf("an omm daemon is already running (pid %d, http://%s)", i.PID, i.Addr)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if addr == "" {
		addr = cfg.Web.Listen
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("cannot listen on %s (change web.listen): %w", addr, err)
	}
	actual := ln.Addr().String()
	token := server.NewToken()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	srv := server.New(ctx, actual, token, version)
	hp := &proxyManager{logf: logf}
	srv.OnConfigChange = func() { hp.reconcile(ctx) }
	srv.Shutdown = cancel
	hp.reconcile(ctx)
	go schedule(ctx, logf, hp)

	if err := WriteInfo(Info{PID: pid(), Addr: actual, Token: token, Started: time.Now()}); err != nil {
		return err
	}
	defer RemoveInfo()
	defer hp.stop()
	logf("omm daemon listening on http://%s", actual)
	hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sc, c := context.WithTimeout(context.Background(), 3*time.Second)
		defer c()
		_ = hs.Shutdown(sc)
	}()
	if err := hs.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// LoginURL is the URL that logs a browser in (sets the token cookie).
func (i Info) LoginURL() string { return "http://" + i.Addr + "/?token=" + i.Token }

// proxyManager keeps the local CONNECT proxy in line with net.hosts_ip / proxy_listen / upstream_proxy.
type proxyManager struct {
	mu   sync.Mutex
	srv  *http.Server
	sig  string
	logf func(string, ...any)
}

func (p *proxyManager) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.srv != nil {
		_ = p.srv.Close()
		p.srv, p.sig = nil, ""
	}
}

func (p *proxyManager) reconcile(ctx context.Context) {
	cfg, err := config.Load()
	if err != nil {
		return
	}
	want := ""
	if cfg.Net.HostsIP {
		want = cfg.Net.ProxyListen + "|" + cfg.Net.UpstreamProxy
	}
	p.mu.Lock()
	cur := p.sig
	p.mu.Unlock()
	if want == cur {
		return
	}
	p.stop()
	if want == "" {
		return
	}
	hosts, err := netx.FetchHosts(ctx, cfg.Net)
	if err != nil {
		p.logf("hosts: %v (using cached list if any)", err)
		hosts = netx.LoadHosts()
	}
	ln, err := net.Listen("tcp", cfg.Net.ProxyListen)
	if err != nil {
		p.logf("proxy: cannot listen on %s: %v", cfg.Net.ProxyListen, err)
		return
	}
	px := &netx.Proxy{Hosts: hosts, Upstream: cfg.Net.UpstreamProxy, Log: p.logf}
	hs := &http.Server{Handler: px, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = hs.Serve(ln) }()
	p.mu.Lock()
	p.srv, p.sig = hs, want
	p.mu.Unlock()
	p.logf("proxy on http://%s (%d hosts)", cfg.Net.ProxyListen, len(hosts))
}

// schedule refreshes stale caches on a timer (never when cache.ttl = "0", which means manual only).
func schedule(ctx context.Context, logf func(string, ...any), hp *proxyManager) {
	tick := time.NewTicker(10 * time.Minute)
	defer tick.Stop()
	run := func() {
		cfg, err := config.Load()
		if err != nil || cfg.CacheTTL() == 0 {
			return
		}
		if err := refresh.Run(ctx, cfg, nil, false, func(f string, a ...any) { logf("refresh: "+f, a...) }); err != nil {
			logf("refresh: %v", err)
		}
		hp.reconcile(ctx)
	}
	select {
	case <-time.After(5 * time.Second):
		run()
	case <-ctx.Done():
		return
	}
	for {
		select {
		case <-tick.C:
			run()
		case <-ctx.Done():
			return
		}
	}
}

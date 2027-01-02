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

// proxyManager keeps the local gateway in line with the network plan: hosts_ip, proxy_listen,
// the resolved upstream proxy (config or inherited env), hosts cache and mirror cache.
type proxyManager struct {
	opMu sync.Mutex
	mu   sync.Mutex
	srv  *http.Server
	px   *netx.Proxy
	sig  string
	logf func(string, ...any)
}

func (p *proxyManager) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.srv != nil {
		_ = p.srv.Close()
	}
	p.srv, p.px, p.sig = nil, nil, ""
}

func syncMiseConf(cfg config.Config, logf func(string, ...any)) {
	var best []netx.Mirror
	if res, ok := netx.LoadResult(); ok {
		best = netx.Usable(res, cfg.Net.MirrorMax)
	}
	if err := netx.ApplyMise(cfg.Net, best); err != nil {
		logf("mise net config: %v", err)
	}
}

func (p *proxyManager) reconcile(ctx context.Context) {
	p.opMu.Lock()
	defer p.opMu.Unlock()
	cfg, err := config.Load()
	if err != nil {
		return
	}
	// Keep mise's managed url_replacements consistent with the current plan (even when no proxy restart is needed).
	syncMiseConf(cfg, p.logf)

	upstream, _ := netx.UpstreamProxy(cfg.Net)
	want := ""
	if cfg.Net.HostsIP {
		want = netx.LocalProxyURL(cfg.Net) + "|" + cfg.Net.ProxyListen + "|" + upstream
	}
	p.mu.Lock()
	cur := p.sig
	existing := p.px
	p.mu.Unlock()
	if want != cur {
		p.stop()
		if want == "" {
			return
		}
		hosts := netx.LoadHosts()
		if len(hosts) == 0 {
			fetched, err := netx.FetchHosts(ctx, cfg.Net)
			if err != nil {
				p.logf("hosts: %v (using cached list if any)", err)
			}
			hosts = fetched
		}
		ln, err := net.Listen("tcp", cfg.Net.ProxyListen)
		if err != nil {
			p.logf("proxy: cannot listen on %s: %v", cfg.Net.ProxyListen, err)
			return
		}
		px := &netx.Proxy{
			Hosts:    hosts,
			Upstream: upstream,
			Log:      p.logf,
			MirrorSource: func() []string {
				c, err := config.Load()
				if err != nil {
					return nil
				}
				return netx.GatewayMirrorURLs(c.Net)
			},
		}
		hs := &http.Server{Handler: px, ReadHeaderTimeout: 10 * time.Second}
		go func() { _ = hs.Serve(ln) }()
		p.mu.Lock()
		p.srv, p.px, p.sig = hs, px, want
		p.mu.Unlock()
		if upstream != "" {
			p.logf("proxy on %s (%d hosts, upstream %s)", cfg.Net.ProxyListen, len(hosts), upstream)
		} else {
			p.logf("proxy on %s (%d hosts, direct)", cfg.Net.ProxyListen, len(hosts))
		}
		return
	}
	if existing != nil && cfg.Net.HostsIP {
		if hosts := netx.LoadHosts(); len(hosts) > 0 {
			existing.SetHosts(hosts, upstream)
		}
	}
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

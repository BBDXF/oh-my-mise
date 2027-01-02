package cli

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/netx"
	"github.com/BBDXF/oh-my-mise/internal/service"
	"github.com/spf13/cobra"
)

func applyMirrors(c *cobra.Command, cfg config.Config, force bool) error {
	return service.ApplyMirrors(c.Context(), cfg, force, c.OutOrStdout())
}

func netCmd() *cobra.Command {
	n := &cobra.Command{Use: "net", Short: "Optional China-env network helpers (all off by default)"}

	n.AddCommand(&cobra.Command{Use: "probe", Short: "Fetch the mirror list, health-check, rank, and re-apply", RunE: func(c *cobra.Command, _ []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		res, err := netx.Probe(c.Context(), cfg.Net)
		if err != nil {
			return err
		}
		printMirrors(c, res)
		if cfg.Net.Mirrors {
			return applyMirrors(c, cfg, false)
		}
		return nil
	}})

	n.AddCommand(&cobra.Command{Use: "status", Short: "Show enabled helpers and the cached mirror ranking", RunE: func(c *cobra.Command, _ []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		w := c.OutOrStdout()
		fmt.Fprintf(w, "mirrors: %v   hosts_ip: %v   upstream_proxy: %q\n", cfg.Net.Mirrors, cfg.Net.HostsIP, cfg.Net.UpstreamProxy)
		if up, src := netx.UpstreamProxy(cfg.Net); up != "" {
			fmt.Fprintf(w, "effective upstream: %s (%s)\n", up, src)
		} else {
			fmt.Fprintln(w, "effective upstream: none (direct)")
		}
		if cfg.Net.HostsIP {
			fmt.Fprintf(w, "github gateway: %s (upstream > hosts > mirrors)\n", netx.GatewayBase(cfg.Net))
		}
		if _, err := os.Stat(netx.MiseConfFile()); err == nil {
			fmt.Fprintln(w, "mise conf:", netx.MiseConfFile())
		}
		if res, ok := netx.LoadResult(); ok {
			printMirrors(c, res)
		} else {
			fmt.Fprintln(w, "no probe results yet (run `omm net probe`)")
		}
		return nil
	}})

	for _, v := range []bool{true, false} {
		on := v
		use, short := "disable <mirrors|hosts>", "Disable a helper"
		if on {
			use, short = "enable <mirrors|hosts>", "Enable a helper (mirrors: write mise url_replacements; hosts: use `omm net proxy`)"
		}
		n.AddCommand(&cobra.Command{Use: use, Short: short, Args: cobra.ExactArgs(1), ValidArgs: []string{"mirrors", "hosts"}, RunE: func(c *cobra.Command, a []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			switch a[0] {
			case "mirrors":
				cfg.Net.Mirrors = on
			case "hosts":
				cfg.Net.HostsIP = on
			default:
				return fmt.Errorf("unknown helper %q (mirrors|hosts)", a[0])
			}
			if err := cfg.Save(); err != nil {
				return err
			}
			notifyDaemonReconcile(c.Context())
			if a[0] == "mirrors" {
				return applyMirrors(c, cfg, on)
			}
			if on {
				fmt.Fprintln(c.OutOrStdout(), "hosts_ip enabled: mise GitHub downloads use the local gateway (upstream > hosts > mirrors); start the daemon or run `omm net proxy`")
			}
			return nil
		}})
	}

	n.AddCommand(&cobra.Command{Use: "proxy", Short: "Run the local CONNECT proxy with GitHub IP override (no MITM)", RunE: func(c *cobra.Command, _ []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		w := c.OutOrStdout()
		hosts, err := netx.FetchHosts(c.Context(), cfg.Net)
		if err != nil {
			fmt.Fprintln(w, "warning:", err)
		}
		up, src := netx.UpstreamProxy(cfg.Net)
		upDesc := "direct"
		if up != "" {
			upDesc = "upstream " + up + " (" + src + ")"
		}
		fmt.Fprintf(w, "%d hosts loaded; gateway on %s; %s; fallback order: upstream > hosts > mirrors\n", len(hosts), netx.LocalProxyURL(cfg.Net), upDesc)
		p := &netx.Proxy{
			Hosts:    hosts,
			Upstream: up,
			Log:      func(f string, a ...any) { fmt.Fprintf(w, f+"\n", a...) },
			MirrorSource: func() []string {
				c, err := config.Load()
				if err != nil {
					return nil
				}
				return netx.GatewayMirrorURLs(c.Net)
			},
		}
		srv := &http.Server{Addr: cfg.Net.ProxyListen, Handler: p}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		go func() { <-ctx.Done(); srv.Close() }()
		if err := srv.ListenAndServe(); err != http.ErrServerClosed {
			return err
		}
		return nil
	}})
	return n
}

func printMirrors(c *cobra.Command, r netx.Result) {
	w := c.OutOrStdout()
	fmt.Fprintf(w, "probed %s, %d candidates\n", r.ProbedAt.Format("2006-01-02 15:04:05"), len(r.Mirrors))
	for i, m := range r.Mirrors {
		st := "FAIL"
		if m.OK && m.ReleaseOK {
			st = "ok  "
		} else if m.OK {
			st = "raw "
		}
		extra := ""
		if m.Err != "" {
			extra = "  " + m.Err
		}
		fmt.Fprintf(w, "%2d. %s %5dms %-8s %s%s\n", i+1, st, m.LatencyMS, m.Source, m.URL, extra)
		if i >= 14 {
			fmt.Fprintf(w, "    ... %d more\n", len(r.Mirrors)-i-1)
			break
		}
	}
}

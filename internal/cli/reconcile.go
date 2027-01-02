package cli

import (
	"context"

	"github.com/BBDXF/oh-my-mise/internal/daemon"
)

// notifyDaemonReconcile tells a running daemon to re-read config/network state after a CLI change.
// Without a daemon this is a no-op.
func notifyDaemonReconcile(ctx context.Context) {
	if dc := daemon.Connect(); dc != nil {
		_ = dc.Reconcile(ctx)
	}
}

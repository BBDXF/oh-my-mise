package cli

import (
	"fmt"
	"os"

	"github.com/BBDXF/oh-my-mise/internal/config"
	"github.com/BBDXF/oh-my-mise/internal/refresh"
	"github.com/BBDXF/oh-my-mise/internal/selfupdate"
	"github.com/spf13/cobra"
)

func selfUpdateCmd() *cobra.Command {
	var check, force bool
	cmd := &cobra.Command{
		Use:   "self-update",
		Short: "Update omm to the latest GitHub release (checksum-verified; your data is not touched)",
		RunE: func(c *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			o := selfupdate.Options{Repo: os.Getenv("OMM_UPDATE_REPO"), Current: Version, Rewrite: refresh.Rewriter(cfg), Force: force,
				Logf: func(f string, a ...any) { fmt.Fprintf(c.ErrOrStderr(), f+"\n", a...) }}
			w := c.OutOrStdout()
			if check {
				tag, newer, err := selfupdate.Check(c.Context(), o)
				if err != nil {
					return err
				}
				if newer {
					fmt.Fprintf(w, "update available: %s (running %s); run `omm self-update`\n", tag, Version)
				} else {
					fmt.Fprintf(w, "up to date (%s; latest release %s)\n", Version, tag)
				}
				return nil
			}
			tag, err := selfupdate.Apply(c.Context(), o)
			if err != nil {
				return err
			}
			fmt.Fprintf(w, "updated to %s; restart a running daemon with `omm daemon stop && omm daemon start`\n", tag)
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "only check whether a newer release exists")
	cmd.Flags().BoolVar(&force, "force", false, "also replace a development build / reinstall the same version")
	return cmd
}

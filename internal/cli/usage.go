package cli

import (
	"fmt"

	"github.com/BBDXF/oh-my-mise/internal/server"
	"github.com/spf13/cobra"
)

func usageCmd() *cobra.Command {
	return &cobra.Command{
		Use: "usage", Short: "Print the usage guide (the same text as the Web GUI's 使用说明)",
		Run: func(c *cobra.Command, _ []string) { fmt.Fprint(c.OutOrStdout(), server.Usage()) },
	}
}

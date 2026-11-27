package workspace

import (
	"github.com/spf13/cobra"

	"github.com/zeromicro/go-zero/tools/goctl/internal/cobrax"
)

var (
	// Cmd describes the workspace command.
	Cmd = cobrax.NewCommand("workspace",
		cobrax.WithRunE(run),
		cobrax.WithArgs(cobra.MaximumNArgs(1)))

	varBoolDryRun  bool
	varBoolVerbose bool
	varStringOnly  []string
)

func init() {
	flags := Cmd.Flags()
	flags.BoolVar(&varBoolDryRun, "dry-run")
	flags.BoolVarP(&varBoolVerbose, "verbose", "v")
	flags.StringSliceVar(&varStringOnly, "only")
}

func run(_ *cobra.Command, args []string) error {
	return Run(args, Options{
		DryRun:  varBoolDryRun,
		Verbose: varBoolVerbose,
		Only:    varStringOnly,
	})
}

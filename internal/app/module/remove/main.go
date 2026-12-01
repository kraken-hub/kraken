package remove

import (
	"github.com/spf13/cobra"

	"github.com/kraken-hub/kraken/internal/app"
	"github.com/kraken-hub/kraken/internal/app/util"
)

func doInit(kraken *app.Kraken) {
	var flagPurge bool

	cmd := &cobra.Command{
		Use:   "remove [[service.]app ...]",
		Short: "Remove container(s)",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := util.RemoveOptions{Force: true, Purge: flagPurge}
			return util.ForEachRef(args, func(appName, serviceFilter string) error {
				return util.RemoveContainers(kraken, appName, serviceFilter, opts)
			})
		},
	}
	app.ApplyDefaultFlags(cmd)
	cmd.ValidArgsFunction = util.CompleteRefs
	cmd.Flags().BoolVar(&flagPurge, "purge", false, "Also remove image(s) and persistent data")

	kraken.RootCmd().AddCommand(cmd)
}

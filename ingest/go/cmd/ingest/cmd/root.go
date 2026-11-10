package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var (
	telemetryPath string
	verbose       bool
	display       bool // deprecated no-op, kept so existing scripts passing -d still run
)

var rootCmd = &cobra.Command{
	Use:   "ingest",
	Short: "IRacting telemetry ingest",
	Long: `The telemetry ingest allows us to take data from our racing sim and IRacing session and visualise that.
	In traditional motorsports that would give better insights to the race engineer who can build off the data to improve the driver and car.

	The ingest service uploads all the sessions that are stored on your local machine to the IRacing dashboard service. It can be run in the background or as a one off.`,
	Args: cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		telemetryPath := cmd.Flag("telemetryPath").Value.String()

		if telemetryPath == "" {
			return fmt.Errorf("no telemetry path found")
		} else {
			cmd.SilenceUsage = true // an upload failure isn't a usage error
			return Process(telemetryPath)
		}

	},
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "print debug logs instead of the progress view")
	rootCmd.Flags().BoolVarP(&display, "display", "d", false, "")
	if err := rootCmd.Flags().MarkDeprecated("display", "the progress view is now the default; use -v for debug logs"); err != nil {
		panic(err)
	}
	rootCmd.Flags().StringVarP(&telemetryPath, "telemetryPath", "p", "", "path to IRacing telemetry folder")
	if err := rootCmd.MarkFlagRequired("telemetryPath"); err != nil {
		panic(err)
	}
}

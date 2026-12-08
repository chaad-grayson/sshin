package cmd

import (
	"fmt"
	"os"

	"github.com/chaad-grayson/sshin/internal/vpn"

	"github.com/spf13/cobra"
)

var vpnReconnect, vpnDryRun bool

var vpnCmd = &cobra.Command{
	Use:   "vpn",
	Short: "Route hosts through NetworkManager VPNs (Linux)",
}

var vpnSyncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Write the routes of vpn:-tagged hosts to their NetworkManager VPNs",
	Args:  cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		exitOnErr(vpn.SyncAll(configFile, vpnReconnect, vpnDryRun, os.Stdout))
	},
}

var vpnListCmd = &cobra.Command{
	Use:   "list",
	Short: "List NetworkManager VPNs and the hosts routed through them",
	Args:  cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		exitOnErr(vpn.ListAll(configFile, os.Stdout))
	},
}

func exitOnErr(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func init() {
	vpnSyncCmd.Flags().BoolVar(&vpnReconnect, "reconnect", false, "reconnect active VPNs so new routes apply now (drops their sessions)")
	vpnSyncCmd.Flags().BoolVar(&vpnDryRun, "dry-run", false, "show the route changes without applying them")
	vpnCmd.AddCommand(vpnSyncCmd, vpnListCmd)
	RootCmd.AddCommand(vpnCmd)
}

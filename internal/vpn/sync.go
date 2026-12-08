package vpn

import (
	"fmt"
	"io"
	"maps"
	"net"
	"slices"
	"sort"
	"strings"

	"github.com/chaad-grayson/sshin/internal/config"
)

// Sync writes the plan's routes to the NetworkManager connections. An active
// VPN keeps its old routes until it reconnects, which only happens with reconnect.
// VPNs in keep had hosts skipped, so none of their current routes are removed.
func Sync(plan Plan, keep Warnings, reconnect, dryRun bool, out io.Writer) error {
	known, err := Connections()
	if err != nil {
		return err
	}
	names := make([]string, 0, len(plan))
	for name := range plan {
		names = append(names, name)
	}
	sort.Strings(names)
	// check every VPN before changing any
	for _, name := range names {
		if !slices.Contains(known, name) {
			available := strings.Join(known, ", ")
			if available == "" {
				available = "none"
			}
			return fmt.Errorf("VPN %q not found in NetworkManager (available: %s)", name, available)
		}
	}

	for _, name := range names {
		want := plan[name]
		have, err := Routes(name)
		if err != nil {
			return err
		}
		added, removed := diff(have, want)
		if len(keep[name]) > 0 && len(removed) > 0 {
			want = union(want, removed)
			removed = nil
			fmt.Fprintf(out, "%s: some hosts were skipped, keeping the old routes\n", name)
		}
		if len(added) == 0 && len(removed) == 0 {
			fmt.Fprintf(out, "%s: up to date (%d routes)\n", name, len(want))
			continue
		}
		if dryRun {
			fmt.Fprintf(out, "%s:\n", name)
			for _, r := range added {
				fmt.Fprintf(out, "  + %s\n", r)
			}
			for _, r := range removed {
				fmt.Fprintf(out, "  - %s\n", r)
			}
			continue
		}
		if err := SetRoutes(name, want); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s: %d routes saved\n", name, len(want))
		active, err := Active(name)
		if err != nil {
			return err
		}
		if !active {
			continue
		}
		if !reconnect {
			fmt.Fprintf(out, "%s: active, the new routes apply after a reconnect (sshin vpn sync --reconnect)\n", name)
			continue
		}
		fmt.Fprintf(out, "%s: reconnecting...\n", name)
		if err := Up(name); err != nil {
			return err
		}
	}
	return nil
}

// union returns the sorted routes of a and b.
func union(a, b []string) []string {
	all := slices.Concat(a, b)
	sort.Strings(all)
	return slices.Compact(all)
}

// diff returns the routes in want but not in have, and the other way round.
func diff(have, want []string) (added, removed []string) {
	for _, r := range want {
		if !slices.Contains(have, r) {
			added = append(added, r)
		}
	}
	for _, r := range have {
		if !slices.Contains(want, r) {
			removed = append(removed, r)
		}
	}
	return added, removed
}

// loadConfig reads the hosts of configFile ("" = default ssh config) and the app config.
func loadConfig(configFile string) ([]config.SSHHost, *config.AppConfig, error) {
	var hosts []config.SSHHost
	var err error
	if configFile != "" {
		hosts, err = config.ParseSSHConfigFile(configFile)
	} else {
		hosts, err = config.ParseSSHConfig()
	}
	if err != nil {
		return nil, nil, err
	}
	app, err := config.LoadAppConfig()
	if err != nil {
		return nil, nil, err
	}
	return hosts, app, nil
}

// SyncAll builds the plan from the configs, prints its warnings and applies it.
func SyncAll(configFile string, reconnect, dryRun bool, out io.Writer) error {
	if !Available() {
		return ErrUnsupported
	}
	hosts, app, err := loadConfig(configFile)
	if err != nil {
		return err
	}
	if app.DefaultVPN == "" {
		return ErrNoDefaultVPN
	}
	plan, warnings, err := BuildPlan(hosts, app.VPNRoutes, app.DefaultVPN, net.LookupIP)
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(warnings)) {
		for _, w := range warnings[name] {
			fmt.Fprintln(out, "Warning:", w)
		}
	}
	return Sync(plan, warnings, reconnect, dryRun, out)
}

// lookupIP resolves hostnames for EnsureUp; tests replace it.
var lookupIP LookupFunc = net.LookupIP

// EnsureUp brings up the host's VPN when it has one and it is down, telling
// out (if not nil) first since it can take a few seconds. When default_vpn is
// set and this is another VPN, the host's route is added first, so a VPN that was never
// synced cannot take the default route. A host with several vpn: tags uses
// the first; sync reports the conflict. Unsupported systems are a no-op.
func EnsureUp(host config.SSHHost, defaultVPN string, out io.Writer) error {
	vpns := config.HostVPNs(host)
	if len(vpns) == 0 || !Available() {
		return nil
	}
	name := vpns[0]
	active, err := Active(name)
	if err == nil && !active {
		// without default_vpn, splitting it could leave no VPN with the default route
		if defaultVPN != "" && name != defaultVPN {
			err = addHostRoutes(name, host)
		}
		if err == nil {
			if out != nil {
				fmt.Fprintf(out, "Bringing up VPN %s...\n", name)
			}
			err = Up(name)
		}
	}
	if err != nil {
		return fmt.Errorf("could not bring up VPN %q: %w", name, err)
	}
	return nil
}

// addHostRoutes adds the host's routes to the VPN, keeping the ones it has.
// A host that does not resolve is left to the VPN's current routes.
func addHostRoutes(name string, host config.SSHHost) error {
	plan, _, err := BuildPlan([]config.SSHHost{{Name: host.Name, Hostname: host.Hostname, Tags: []string{config.VPNTagPrefix + name}}}, nil, "", lookupIP)
	if err != nil || len(plan[name]) == 0 {
		return nil
	}
	have, err := Routes(name)
	if err != nil {
		return err
	}
	if added, _ := diff(have, plan[name]); len(added) == 0 {
		return nil
	}
	return SetRoutes(name, union(have, plan[name]))
}

// ListAll prints every NetworkManager VPN with its state and the hosts routed through it.
func ListAll(configFile string, out io.Writer) error {
	if !Available() {
		return ErrUnsupported
	}
	hosts, app, err := loadConfig(configFile)
	if err != nil {
		return err
	}
	return List(hosts, app.VPNRoutes, app.DefaultVPN, net.LookupIP, out)
}

// List prints each VPN connection, whether it is up, and the routes each host
// and vpn_routes give it.
func List(hosts []config.SSHHost, extra map[string][]string, defaultVPN string, lookup LookupFunc, out io.Writer) error {
	conns, err := Connections()
	if err != nil {
		return err
	}
	width := len("vpn_routes")
	for _, h := range hosts {
		if len(config.HostVPNs(h)) > 0 {
			width = max(width, len(h.Name))
		}
	}
	for _, name := range conns {
		active, err := Active(name)
		if err != nil {
			return err
		}
		state := "down"
		if active {
			state = "up"
		}
		if name == defaultVPN {
			state += " (default)"
		}
		fmt.Fprintf(out, "%s  %s\n", name, state)
		for _, h := range hosts {
			if vpns := config.HostVPNs(h); len(vpns) == 0 || vpns[0] != name {
				continue
			}
			routes := "via the default route"
			if name != defaultVPN {
				plan, warnings, err := BuildPlan([]config.SSHHost{h}, nil, "", lookup)
				switch {
				case err != nil:
					routes = err.Error()
				case len(warnings[name]) > 0:
					routes = warnings[name][0]
				default:
					routes = strings.Join(plan[name], ", ")
				}
			}
			fmt.Fprintf(out, "  %-*s  %s\n", width, h.Name, routes)
		}
		if r := extra[name]; len(r) > 0 && name != defaultVPN {
			fmt.Fprintf(out, "  %-*s  %s\n", width, "vpn_routes", strings.Join(r, ", "))
		}
	}
	return nil
}

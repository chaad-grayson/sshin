// Package vpn routes hosts through NetworkManager VPN connections (Linux only).
package vpn

import (
	"fmt"
	"net"
	"sort"

	"github.com/chaad-grayson/sshin/internal/config"
)

// Plan maps an NM connection name to its routes ("a.b.c.d/32" or CIDR), sorted, unique.
type Plan map[string][]string

// Warnings maps a VPN to the hosts of it that were skipped, as messages.
type Warnings map[string][]string

// LookupFunc resolves a hostname; production uses net.LookupIP.
type LookupFunc func(host string) ([]net.IP, error)

// BuildPlan turns hosts tagged "vpn:<name>" and the extra routes per VPN into
// routes per VPN. The default VPN keeps the default route, so it gets none.
func BuildPlan(hosts []config.SSHHost, extra map[string][]string, defaultVPN string,
	lookup LookupFunc) (Plan, Warnings, error) {
	type owner struct{ vpn, host string }
	owners := map[string]owner{}
	warnings := Warnings{}

	add := func(route string, o owner) error {
		prev, ok := owners[route]
		if ok && prev.vpn != o.vpn {
			return fmt.Errorf("route %s ada di dua VPN: %q (%s) dan %q (%s)",
				route, prev.vpn, describe(prev.host), o.vpn, describe(o.host))
		}
		if !ok {
			owners[route] = o
		}
		return nil
	}

	for _, h := range hosts {
		vpns := config.HostVPNs(h)
		if len(vpns) > 1 {
			return nil, nil, fmt.Errorf("host %q punya lebih dari satu tag vpn:", h.Name)
		}
		if len(vpns) == 0 || vpns[0] == defaultVPN {
			continue
		}
		addr := h.Hostname
		if addr == "" {
			addr = h.Name
		}
		ips, err := ipv4s(addr, lookup)
		if err != nil {
			warnings[vpns[0]] = append(warnings[vpns[0]], fmt.Sprintf("host %q dilewati: %v", h.Name, err))
			continue
		}
		for _, ip := range ips {
			if err := add(ip+"/32", owner{vpns[0], h.Name}); err != nil {
				return nil, nil, err
			}
		}
	}

	for vpn, routes := range extra {
		if vpn == defaultVPN {
			continue
		}
		for _, r := range routes {
			route, err := canonicalRoute(r)
			if err != nil {
				return nil, nil, fmt.Errorf("vpn_routes %q: %w", vpn, err)
			}
			if err := add(route, owner{vpn, ""}); err != nil {
				return nil, nil, err
			}
		}
	}

	plan := Plan{}
	for route, o := range owners {
		plan[o.vpn] = append(plan[o.vpn], route)
	}
	for _, routes := range plan {
		sort.Strings(routes)
	}
	return plan, warnings, nil
}

func describe(host string) string {
	if host == "" {
		return "vpn_routes"
	}
	return "host " + host
}

// ipv4s returns the IPv4 addresses of addr, an IP literal or a hostname.
func ipv4s(addr string, lookup LookupFunc) ([]string, error) {
	if ip := net.ParseIP(addr); ip != nil {
		if ip.To4() == nil {
			return nil, fmt.Errorf("%s bukan IPv4", addr)
		}
		return []string{ip.To4().String()}, nil
	}
	resolved, err := lookup(addr)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, ip := range resolved {
		if v4 := ip.To4(); v4 != nil {
			out = append(out, v4.String())
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s tidak punya alamat IPv4", addr)
	}
	return out, nil
}

func canonicalRoute(r string) (string, error) {
	if ip := net.ParseIP(r); ip != nil && ip.To4() != nil {
		return ip.To4().String() + "/32", nil
	}
	if _, ipnet, err := net.ParseCIDR(r); err == nil && ipnet.IP.To4() != nil {
		return ipnet.String(), nil
	}
	return "", fmt.Errorf("%q bukan IPv4 atau CIDR IPv4", r)
}

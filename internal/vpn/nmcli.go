package vpn

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// ErrUnsupported is returned when the VPN feature cannot run on this machine.
var ErrUnsupported = errors.New("VPN routing is only available on Linux with NetworkManager (nmcli)")

// ErrNoDefaultVPN stops a sync that would take the default route from every tagged VPN.
var ErrNoDefaultVPN = errors.New(`set "default_vpn" in ~/.config/sshin/config.json first: the VPN that keeps the default route (see "sshin vpn list")`)

// run executes a command without a shell; tests replace it.
var run = func(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

// available is replaced in tests so they never depend on the real nmcli.
var available = func() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	_, err := exec.LookPath("nmcli")
	return err == nil
}

// Available reports whether VPN routing works here (Linux with nmcli).
func Available() bool { return available() }

func nmcli(args ...string) (string, error) {
	if !available() {
		return "", ErrUnsupported
	}
	out, err := run("nmcli", args...)
	if err != nil {
		return "", fmt.Errorf("nmcli %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// Connections returns the names of the NetworkManager VPN and WireGuard connections.
func Connections() ([]string, error) {
	out, err := nmcli("-t", "-f", "NAME,TYPE", "connection", "show")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, line := range strings.Split(out, "\n") {
		fields := splitTerse(line)
		if len(fields) == 2 && (fields[1] == "vpn" || fields[1] == "wireguard") {
			names = append(names, fields[0])
		}
	}
	return names, nil
}

// splitTerse splits an nmcli -t line on ':' honoring the "\:" and "\\" escapes.
func splitTerse(line string) []string {
	var fields []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line):
			i++
			cur.WriteByte(line[i])
		case line[i] == ':':
			fields = append(fields, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(line[i])
		}
	}
	return append(fields, cur.String())
}

// Active reports whether the connection is activated.
func Active(name string) (bool, error) {
	out, err := nmcli("-g", "GENERAL.STATE", "connection", "show", "id", name)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) == "activated", nil
}

// Routes returns the connection's IPv4 routes as "ip/prefix", without metrics.
func Routes(name string) ([]string, error) {
	out, err := nmcli("-g", "ipv4.routes", "connection", "show", "id", name)
	if err != nil {
		return nil, err
	}
	var routes []string
	for _, item := range strings.Split(out, ",") {
		if f := strings.Fields(item); len(f) > 0 {
			routes = append(routes, f[0])
		}
	}
	return routes, nil
}

// SetRoutes replaces the connection's routes and stops it from taking the default route.
func SetRoutes(name string, routes []string) error {
	_, err := nmcli("connection", "modify", "id", name,
		"ipv4.never-default", "yes", "ipv4.routes", strings.Join(routes, ", "))
	return err
}

// Up activates the connection.
func Up(name string) error {
	_, err := nmcli("connection", "up", "id", name)
	return err
}

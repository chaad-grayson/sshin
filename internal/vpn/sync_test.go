package vpn

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/chaad-grayson/sshin/internal/config"
)

// fakeNM stands in for nmcli: outputs are keyed by the argv joined with "|".
type fakeNM struct {
	out   map[string]string
	fail  map[string]bool
	calls [][]string
}

func (f *fakeNM) run(name string, args ...string) ([]byte, error) {
	argv := append([]string{name}, args...)
	f.calls = append(f.calls, argv)
	key := strings.Join(argv, "|")
	if f.fail[key] {
		return []byte("Error: secrets were required"), errors.New("exit status 4")
	}
	return []byte(f.out[key]), nil
}

func (f *fakeNM) called(argv ...string) bool {
	return slices.ContainsFunc(f.calls, func(c []string) bool { return slices.Equal(c, argv) })
}

func (f *fakeNM) calledPrefix(argv ...string) bool {
	return slices.ContainsFunc(f.calls, func(c []string) bool { return len(c) >= len(argv) && slices.Equal(c[:len(argv)], argv) })
}

const (
	keyList   = "nmcli|-t|-f|NAME,TYPE|connection|show"
	keyRoutes = "nmcli|-g|ipv4.routes|connection|show|id|APEX VPN"
	keyState  = "nmcli|-g|GENERAL.STATE|connection|show|id|APEX VPN"
	keyUp     = "nmcli|connection|up|id|APEX VPN"
)

// useFake replaces nmcli for one test.
func useFake(t *testing.T, f *fakeNM) {
	t.Helper()
	oldRun, oldAvail := run, available
	run, available = f.run, func() bool { return true }
	t.Cleanup(func() { run, available = oldRun, oldAvail })
}

func newFake(routes, state string) *fakeNM {
	return &fakeNM{out: map[string]string{
		keyList:   "APEX VPN:vpn\nWifi:802-11-wireless\nSG:wireguard\n",
		keyRoutes: routes,
		keyState:  state,
	}}
}

var modifyArgv = []string{"nmcli", "connection", "modify", "id", "APEX VPN", "ipv4.never-default", "yes", "ipv4.routes", "1.1.1.1/32, 2.2.2.2/32"}

func TestSync_AppliesChangedRoutes(t *testing.T) {
	f := newFake("1.1.1.1/32 0\n", "")
	useFake(t, f)
	if err := Sync(Plan{"APEX VPN": {"1.1.1.1/32", "2.2.2.2/32"}}, nil, false, false, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !f.called(modifyArgv...) {
		t.Errorf("no modify in %q", f.calls)
	}
	if f.calledPrefix("nmcli", "connection", "up") {
		t.Error("inactive VPN must not be brought up")
	}
}

func TestSync_UnchangedIsNoop(t *testing.T) {
	f := newFake("2.2.2.2/32, 1.1.1.1/32 0\n", "activated")
	useFake(t, f)
	var out bytes.Buffer
	if err := Sync(Plan{"APEX VPN": {"1.1.1.1/32", "2.2.2.2/32"}}, nil, true, false, &out); err != nil {
		t.Fatal(err)
	}
	if f.calledPrefix("nmcli", "connection", "modify") || f.calledPrefix("nmcli", "connection", "up") {
		t.Errorf("unexpected change: %q", f.calls)
	}
	if !strings.Contains(out.String(), "up to date") {
		t.Errorf("output %q", out.String())
	}
}

func TestSync_ActiveWithoutReconnect(t *testing.T) {
	f := newFake("", "activated\n")
	useFake(t, f)
	var out bytes.Buffer
	if err := Sync(Plan{"APEX VPN": {"1.1.1.1/32", "2.2.2.2/32"}}, nil, false, false, &out); err != nil {
		t.Fatal(err)
	}
	if !f.called(modifyArgv...) || f.calledPrefix("nmcli", "connection", "up") {
		t.Errorf("calls %q", f.calls)
	}
	if !strings.Contains(out.String(), "--reconnect") {
		t.Errorf("output %q", out.String())
	}
}

func TestSync_ActiveWithReconnect(t *testing.T) {
	f := newFake("", "activated\n")
	useFake(t, f)
	if err := Sync(Plan{"APEX VPN": {"1.1.1.1/32", "2.2.2.2/32"}}, nil, true, false, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	mod := slices.IndexFunc(f.calls, func(c []string) bool { return slices.Equal(c, modifyArgv) })
	up := slices.IndexFunc(f.calls, func(c []string) bool { return strings.Join(c, "|") == keyUp })
	if mod < 0 || up < mod {
		t.Errorf("want modify then up, got %q", f.calls)
	}
}

func TestSync_DryRun(t *testing.T) {
	f := newFake("1.1.1.1/32\n3.3.3.3/32", "activated")
	f.out[keyRoutes] = "1.1.1.1/32, 3.3.3.3/32\n"
	useFake(t, f)
	var out bytes.Buffer
	if err := Sync(Plan{"APEX VPN": {"1.1.1.1/32", "2.2.2.2/32"}}, nil, true, true, &out); err != nil {
		t.Fatal(err)
	}
	if f.calledPrefix("nmcli", "connection", "modify") || f.calledPrefix("nmcli", "connection", "up") {
		t.Errorf("dry run changed something: %q", f.calls)
	}
	if !strings.Contains(out.String(), "+ 2.2.2.2/32") || !strings.Contains(out.String(), "- 3.3.3.3/32") {
		t.Errorf("output %q", out.String())
	}
}

func TestSync_UnknownVPN(t *testing.T) {
	f := newFake("", "")
	useFake(t, f)
	err := Sync(Plan{"APEX VPN": {"1.1.1.1/32"}, "TYPO": {"2.2.2.2/32"}}, nil, false, false, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "TYPO") || !strings.Contains(err.Error(), "APEX VPN") {
		t.Errorf("err = %v", err)
	}
	if f.calledPrefix("nmcli", "connection", "modify") {
		t.Errorf("modified despite error: %q", f.calls)
	}
}

func TestConnections_EscapedColon(t *testing.T) {
	f := &fakeNM{out: map[string]string{keyList: "My\\:VPN:vpn\nWifi:802-11-wireless\n"}}
	useFake(t, f)
	got, err := Connections()
	if err != nil || !slices.Equal(got, []string{"My:VPN"}) {
		t.Errorf("Connections() = %q, %v", got, err)
	}
}

func TestUnsupported(t *testing.T) {
	old := available
	available = func() bool { return false }
	t.Cleanup(func() { available = old })
	if _, err := Connections(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("err = %v", err)
	}
}

func TestEnsureUp_NoVPN(t *testing.T) {
	f := newFake("", "")
	useFake(t, f)
	if err := EnsureUp(config.SSHHost{Name: "a", Tags: []string{"prod"}}, "", io.Discard); err != nil || len(f.calls) != 0 {
		t.Errorf("err=%v calls=%q", err, f.calls)
	}
}

func TestEnsureUp_AlreadyActive(t *testing.T) {
	f := newFake("1.1.1.1/32", "activated\n")
	useFake(t, f)
	if err := EnsureUp(apexHost, "", io.Discard); err != nil || f.calledPrefix("nmcli", "connection", "up") {
		t.Errorf("err=%v calls=%q", err, f.calls)
	}
}

func TestEnsureUp_Inactive(t *testing.T) {
	f := newFake("1.1.1.1/32", "\n")
	useFake(t, f)
	if err := EnsureUp(apexHost, "", io.Discard); err != nil || !f.called(strings.Split(keyUp, "|")...) {
		t.Errorf("err=%v calls=%q", err, f.calls)
	}
}

func TestEnsureUp_UpFails(t *testing.T) {
	f := newFake("1.1.1.1/32", "")
	f.fail = map[string]bool{keyUp: true}
	useFake(t, f)
	if err := EnsureUp(apexHost, "", io.Discard); err == nil || !strings.Contains(err.Error(), "secrets were required") {
		t.Errorf("err = %v", err)
	}
}

func TestEnsureUp_Unsupported(t *testing.T) {
	old := available
	available = func() bool { return false }
	t.Cleanup(func() { available = old })
	if err := EnsureUp(apexHost, "", io.Discard); err != nil {
		t.Errorf("err = %v", err)
	}
}

var apexHost = config.SSHHost{Name: "stg", Hostname: "1.1.1.1", Tags: []string{"vpn:APEX VPN"}}

func TestList(t *testing.T) {
	f := newFake("", "activated\n")
	f.out["nmcli|-g|GENERAL.STATE|connection|show|id|SG"] = "\n"
	useFake(t, f)
	hosts := []config.SSHHost{
		{Name: "stg", Hostname: "1.1.1.1", Tags: []string{"vpn:APEX VPN"}},
		{Name: "plain", Hostname: "4.4.4.4"},
		{Name: "def", Hostname: "5.5.5.5", Tags: []string{"vpn:SG"}},
	}
	var out bytes.Buffer
	if err := List(hosts, map[string][]string{"APEX VPN": {"10.0.0.0/16"}}, "SG", fakeLookup{}.lookup, &out); err != nil {
		t.Fatal(err)
	}
	want := "APEX VPN  up\n  stg         1.1.1.1/32\n  vpn_routes  10.0.0.0/16\nSG  down (default)\n  def         via the default route\n"
	if out.String() != want {
		t.Errorf("got\n%s\nwant\n%s", out.String(), want)
	}
}

// A host that could not be resolved keeps its old route instead of losing it
func TestSync_KeepsRoutesOfSkippedHosts(t *testing.T) {
	f := newFake("1.1.1.1/32, 9.9.9.9/32\n", "")
	useFake(t, f)
	keep := Warnings{"APEX VPN": {"host \"b\" dilewati"}}
	if err := Sync(Plan{"APEX VPN": {"1.1.1.1/32", "2.2.2.2/32"}}, keep, false, false, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	want := []string{"nmcli", "connection", "modify", "id", "APEX VPN", "ipv4.never-default", "yes", "ipv4.routes", "1.1.1.1/32, 2.2.2.2/32, 9.9.9.9/32"}
	if !f.called(want...) {
		t.Errorf("calls %q", f.calls)
	}
}

// A VPN that was never synced gets the host's route and never-default before
// it comes up, so it cannot take the default route from the main VPN
func TestEnsureUp_AddsMissingRouteBeforeUp(t *testing.T) {
	f := newFake("9.9.9.9/32\n", "")
	useFake(t, f)
	if err := EnsureUp(apexHost, "SG", io.Discard); err != nil {
		t.Fatal(err)
	}
	mod := slices.IndexFunc(f.calls, func(c []string) bool {
		return slices.Equal(c, []string{"nmcli", "connection", "modify", "id", "APEX VPN", "ipv4.never-default", "yes", "ipv4.routes", "1.1.1.1/32, 9.9.9.9/32"})
	})
	up := slices.IndexFunc(f.calls, func(c []string) bool { return strings.Join(c, "|") == keyUp })
	if mod < 0 || up < mod {
		t.Errorf("want modify then up, got %q", f.calls)
	}
}

func TestEnsureUp_DefaultVPNKeepsItsRoutes(t *testing.T) {
	f := newFake("", "")
	useFake(t, f)
	if err := EnsureUp(apexHost, "APEX VPN", io.Discard); err != nil {
		t.Fatal(err)
	}
	if f.calledPrefix("nmcli", "connection", "modify") || !f.called(strings.Split(keyUp, "|")...) {
		t.Errorf("calls %q", f.calls)
	}
}

// Without default_vpn every tagged VPN would lose the default route, so sync refuses
func TestSyncAll_RequiresDefaultVPN(t *testing.T) {
	f := newFake("", "")
	useFake(t, f)
	cfg := filepath.Join(t.TempDir(), "config")
	os.WriteFile(cfg, []byte("# Tags: vpn:APEX VPN\nHost stg\n  HostName 1.1.1.1\n"), 0o600)
	err := SyncAll(cfg, false, false, &bytes.Buffer{})
	if !errors.Is(err, ErrNoDefaultVPN) || f.calledPrefix("nmcli", "connection", "modify") {
		t.Errorf("err=%v calls=%q", err, f.calls)
	}
}

// Without default_vpn, connecting only brings the VPN up and leaves its routes alone
func TestEnsureUp_NoDefaultVPNOnlyBringsUp(t *testing.T) {
	f := newFake("", "")
	useFake(t, f)
	if err := EnsureUp(apexHost, "", io.Discard); err != nil {
		t.Fatal(err)
	}
	if f.calledPrefix("nmcli", "connection", "modify") || !f.called(strings.Split(keyUp, "|")...) {
		t.Errorf("calls %q", f.calls)
	}
}

func TestSync_UnknownVPNWithNoVPNs(t *testing.T) {
	f := &fakeNM{out: map[string]string{keyList: "Wifi:802-11-wireless\n"}}
	useFake(t, f)
	err := Sync(Plan{"X": {"1.1.1.1/32"}}, nil, false, false, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "available: none") {
		t.Errorf("err = %v", err)
	}
}

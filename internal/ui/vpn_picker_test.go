package ui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/chaad-grayson/sshin/internal/config"
	tea "github.com/charmbracelet/bubbletea"
)

// fakeVPNs makes the forms see these NetworkManager VPNs.
func fakeVPNs(t *testing.T, names ...string) {
	t.Helper()
	old := vpnConnections
	vpnConnections = func() []string { return names }
	t.Cleanup(func() { vpnConnections = old })
}

func savedTags(t *testing.T, cfg, name string) []string {
	t.Helper()
	h, err := config.GetSSHHostFromFile(name, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return h.Tags
}

func TestAddForm_PicksVPN(t *testing.T) {
	fakeVPNs(t, "APEX VPN", "SG VPN NEW")
	cfg := filepath.Join(t.TempDir(), "config")
	f := NewAddForm("srv", NewStyles(80), 80, 60, cfg)
	f.inputs[hostnameInput].SetValue("1.2.3.4")
	f.inputs[tagsInput].SetValue("web")
	if !slices.Contains(f.getInputsForCurrentTab(), vpnField) {
		t.Fatal("VPN field missing from the General tab")
	}
	f.focused = vpnField
	f, _ = f.Update(tea.KeyMsg{Type: tea.KeyRight}) // none -> APEX VPN
	if msg := f.submitForm()().(addFormSubmitMsg); msg.err != nil {
		t.Fatal(msg.err)
	}
	if got := savedTags(t, cfg, "srv"); !slices.Equal(got, []string{"web", "vpn:APEX VPN"}) {
		t.Errorf("tags = %q", got)
	}
}

func TestAddForm_NoVPNsHidesField(t *testing.T) {
	fakeVPNs(t)
	f := NewAddForm("srv", NewStyles(80), 80, 60, filepath.Join(t.TempDir(), "config"))
	if slices.Contains(f.getInputsForCurrentTab(), vpnField) {
		t.Error("VPN field shown without any VPN")
	}
}

func writeVPNHost(t *testing.T, tags string) string {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "config")
	os.WriteFile(cfg, []byte("# Tags: "+tags+"\nHost srv\n  HostName 1.2.3.4\n"), 0o600)
	return cfg
}

func TestEditForm_ShowsAndClearsVPN(t *testing.T) {
	fakeVPNs(t, "APEX VPN", "SG VPN NEW")
	cfg := writeVPNHost(t, "web, vpn:SG VPN NEW")
	f, err := NewEditForm("srv", NewStyles(80), 80, 60, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if f.inputs[7].Value() != "web" || f.vpn.value() != "SG VPN NEW" {
		t.Fatalf("tags %q, vpn %q", f.inputs[7].Value(), f.vpn.value())
	}
	f.focusArea, f.focused = focusAreaProperties, vpnField
	f.Update(tea.KeyMsg{Type: tea.KeyRight}) // SG VPN NEW -> none (wraps)
	if msg := f.submitEditForm()().(editFormSubmitMsg); msg.err != nil {
		t.Fatal(msg.err)
	}
	if got := savedTags(t, cfg, "srv"); !slices.Equal(got, []string{"web"}) {
		t.Errorf("tags = %q", got)
	}
}

// A VPN missing from NetworkManager (renamed, typo) is kept, not dropped
func TestEditForm_KeepsUnknownVPN(t *testing.T) {
	fakeVPNs(t, "APEX VPN")
	cfg := writeVPNHost(t, "vpn:OLD VPN")
	f, err := NewEditForm("srv", NewStyles(80), 80, 60, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if msg := f.submitEditForm()().(editFormSubmitMsg); msg.err != nil {
		t.Fatal(msg.err)
	}
	if got := savedTags(t, cfg, "srv"); !slices.Equal(got, []string{"vpn:OLD VPN"}) {
		t.Errorf("tags = %q", got)
	}
}

// Without the feature (no nmcli, other OS) the vpn: tag stays plain text
func TestEditForm_NoVPNsKeepsTagText(t *testing.T) {
	fakeVPNs(t)
	f, err := NewEditForm("srv", NewStyles(80), 80, 60, writeVPNHost(t, "web, vpn:APEX VPN"))
	if err != nil {
		t.Fatal(err)
	}
	if f.inputs[7].Value() != "web, vpn:APEX VPN" {
		t.Errorf("tags input = %q", f.inputs[7].Value())
	}
}

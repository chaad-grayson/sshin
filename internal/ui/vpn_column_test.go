package ui

import (
	"testing"

	"github.com/chaad-grayson/sshin/internal/config"
	tea "github.com/charmbracelet/bubbletea"
)

// vpnColumn returns the shown title of the VPN Profile column, "" when hidden.
func vpnColumn(t *testing.T, hosts []config.SSHHost) string {
	t.Helper()
	m := NewModel(hosts, "", false, "dev", true)
	upd, _ := m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	m = upd.(Model)
	m.updateTableRows()
	_ = m.View() // rows and columns must stay renderable together
	for _, c := range m.table.Columns() {
		if c.Title == vpnColumnTitle && c.Width > 0 {
			return c.Title
		}
	}
	return ""
}

// The VPN Profile column shows only when a host has a VPN
func TestVPNColumn(t *testing.T) {
	plain := []config.SSHHost{{Name: "a", Hostname: "1.1.1.1"}}
	if got := vpnColumn(t, plain); got != "" {
		t.Error("VPN Profile shown without any VPN host")
	}
	withVPN := append(plain, config.SSHHost{Name: "b", Hostname: "2.2.2.2", Tags: []string{"vpn:APEX VPN"}})
	if got := vpnColumn(t, withVPN); got != "VPN Profile" {
		t.Error("VPN Profile hidden with a VPN host")
	}
}

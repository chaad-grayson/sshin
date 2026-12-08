package config

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestHostVPNs(t *testing.T) {
	cases := []struct{ tags, want []string }{
		{nil, nil},
		{[]string{"prod", "vpn:APEX VPN"}, []string{"APEX VPN"}},
		{[]string{"vpn: SG VPN NEW "}, []string{"SG VPN NEW"}},
		{[]string{"vpn:"}, nil},
		{[]string{"VPN:x", "myvpn:x"}, nil}, // prefix is case-sensitive and must lead
		{[]string{"vpn:A", "vpn:B"}, []string{"A", "B"}},
	}
	for _, c := range cases {
		if got := HostVPNs(SSHHost{Tags: c.tags}); !slices.Equal(got, c.want) {
			t.Errorf("HostVPNs(%q) = %q, want %q", c.tags, got, c.want)
		}
	}
}

func TestVPNTagSymmetry(t *testing.T) {
	configFile := filepath.Join(t.TempDir(), "config")
	if err := AddSSHHostToFile(SSHHost{Name: "h", Hostname: "1.2.3.4", Tags: []string{"vpn:APEX VPN"}}, configFile); err != nil {
		t.Fatal(err)
	}
	if got := findHost(t, configFile, "h").Tags; !slices.Equal(got, []string{"vpn:APEX VPN"}) {
		t.Errorf("tags read back %q", got)
	}
}

func TestAppConfigVPNFields(t *testing.T) {
	path, err := GetAppConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(path), 0o755)
	t.Cleanup(func() { os.Remove(path) })
	os.WriteFile(path, []byte(`{"default_vpn":"SG ESBN NEW","vpn_routes":{"APEX VPN":["1.2.3.4","10.0.0.0/16"]}}`), 0o644)
	wantRoutes := map[string][]string{"APEX VPN": {"1.2.3.4", "10.0.0.0/16"}}
	cfg, err := LoadAppConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DefaultVPN != "SG ESBN NEW" || !reflect.DeepEqual(cfg.VPNRoutes, wantRoutes) {
		t.Fatalf("loaded %q %v", cfg.DefaultVPN, cfg.VPNRoutes)
	}
	if err := SaveAppConfig(cfg); err != nil {
		t.Fatal(err)
	}
	cfg, _ = LoadAppConfig()
	if cfg.DefaultVPN != "SG ESBN NEW" || !reflect.DeepEqual(cfg.VPNRoutes, wantRoutes) {
		t.Fatalf("round trip %q %v", cfg.DefaultVPN, cfg.VPNRoutes)
	}
}

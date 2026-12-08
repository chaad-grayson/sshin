package vpn

import (
	"errors"
	"net"
	"reflect"
	"strings"
	"testing"

	"github.com/chaad-grayson/sshin/internal/config"
)

// fakeLookup resolves names from the map; unknown names fail.
type fakeLookup map[string]string

func (f fakeLookup) lookup(host string) ([]net.IP, error) {
	if ip, ok := f[host]; ok {
		return []net.IP{net.ParseIP(ip), net.ParseIP("2001:db8::1")}, nil
	}
	return nil, errors.New("no such host")
}

func TestBuildPlan_Basic(t *testing.T) {
	hosts := []config.SSHHost{
		{Name: "a", Hostname: "1.1.1.1", Tags: []string{"vpn:APEX VPN"}},
		{Name: "b", Hostname: "db.example", Tags: []string{"vpn:APEX VPN"}},
		{Name: "c", Hostname: "3.3.3.3", Tags: []string{"vpn:SG"}},
		{Name: "d", Hostname: "4.4.4.4"},
		{Name: "e", Hostname: "5.5.5.5", Tags: []string{"vpn:DEF"}},
	}
	extra := map[string][]string{"SG": {"10.0.0.0/16", "9.9.9.9"}, "DEF": {"8.8.8.8"}}
	plan, warns, err := BuildPlan(hosts, extra, "DEF", fakeLookup{"db.example": "2.2.2.2"}.lookup)
	if err != nil || len(warns) != 0 {
		t.Fatalf("err=%v warns=%q", err, warns)
	}
	want := Plan{"APEX VPN": {"1.1.1.1/32", "2.2.2.2/32"}, "SG": {"10.0.0.0/16", "3.3.3.3/32", "9.9.9.9/32"}}
	if !reflect.DeepEqual(plan, want) {
		t.Errorf("plan = %v, want %v", plan, want)
	}
}

func TestBuildPlan_DuplicateSameVPN(t *testing.T) {
	hosts := []config.SSHHost{
		{Name: "a", Hostname: "1.1.1.1", Tags: []string{"vpn:X"}},
		{Name: "b", Hostname: "1.1.1.1", Tags: []string{"vpn:X"}},
	}
	plan, _, err := BuildPlan(hosts, nil, "", fakeLookup{}.lookup)
	if err != nil || !reflect.DeepEqual(plan, Plan{"X": {"1.1.1.1/32"}}) {
		t.Errorf("plan=%v err=%v", plan, err)
	}
}

func TestBuildPlan_ConflictingVPNs(t *testing.T) {
	hosts := []config.SSHHost{
		{Name: "stg", Hostname: "142.93.222.241", Tags: []string{"vpn:X"}},
		{Name: "prod", Hostname: "142.93.222.241", Tags: []string{"vpn:Y"}},
	}
	_, _, err := BuildPlan(hosts, nil, "", fakeLookup{}.lookup)
	if err == nil || !strings.Contains(err.Error(), "stg") || !strings.Contains(err.Error(), "prod") {
		t.Errorf("err = %v, want both host names", err)
	}
}

func TestBuildPlan_ConflictWithExtra(t *testing.T) {
	hosts := []config.SSHHost{{Name: "a", Hostname: "1.1.1.1", Tags: []string{"vpn:X"}}}
	_, _, err := BuildPlan(hosts, map[string][]string{"Y": {"1.1.1.1"}}, "", fakeLookup{}.lookup)
	if err == nil || !strings.Contains(err.Error(), "X") || !strings.Contains(err.Error(), "Y") {
		t.Errorf("err = %v, want both VPNs", err)
	}
}

func TestBuildPlan_MultipleVPNTags(t *testing.T) {
	hosts := []config.SSHHost{{Name: "a", Hostname: "1.1.1.1", Tags: []string{"vpn:X", "vpn:Y"}}}
	if _, _, err := BuildPlan(hosts, nil, "", fakeLookup{}.lookup); err == nil {
		t.Error("want error")
	}
}

func TestBuildPlan_LookupFailureWarns(t *testing.T) {
	hosts := []config.SSHHost{
		{Name: "gone", Hostname: "gone.example", Tags: []string{"vpn:X"}},
		{Name: "a", Hostname: "1.1.1.1", Tags: []string{"vpn:X"}},
	}
	plan, warns, err := BuildPlan(hosts, nil, "", fakeLookup{}.lookup)
	if err != nil || len(warns["X"]) != 1 || !strings.Contains(warns["X"][0], "gone") {
		t.Fatalf("err=%v warns=%q", err, warns)
	}
	if !reflect.DeepEqual(plan, Plan{"X": {"1.1.1.1/32"}}) {
		t.Errorf("plan = %v", plan)
	}
}

func TestBuildPlan_HostnameFallbackToName(t *testing.T) {
	var asked string
	lookup := func(h string) ([]net.IP, error) { asked = h; return []net.IP{net.ParseIP("7.7.7.7")}, nil }
	plan, _, err := BuildPlan([]config.SSHHost{{Name: "srv.example", Tags: []string{"vpn:X"}}}, nil, "", lookup)
	if err != nil || asked != "srv.example" || !reflect.DeepEqual(plan, Plan{"X": {"7.7.7.7/32"}}) {
		t.Errorf("asked=%q plan=%v err=%v", asked, plan, err)
	}
}

func TestBuildPlan_InvalidExtra(t *testing.T) {
	if _, _, err := BuildPlan(nil, map[string][]string{"X": {"bukan-ip"}}, "", fakeLookup{}.lookup); err == nil {
		t.Error("want error")
	}
}

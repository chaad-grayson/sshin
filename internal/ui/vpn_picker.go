package ui

import (
	"slices"
	"strings"

	"github.com/chaad-grayson/sshin/internal/config"
	"github.com/chaad-grayson/sshin/internal/vpn"
)

// vpnField is the focus index of the VPN picker in the add and edit forms;
// it is past every text input index so it never focuses one.
const vpnField = 100

// vpnConnections lists the NetworkManager VPNs, none where the feature is
// unsupported; tests replace it.
var vpnConnections = func() []string {
	if !vpn.Available() {
		return nil
	}
	names, _ := vpn.Connections()
	return names
}

// vpnPicker chooses the VPN a host goes through; options[0] is "no VPN".
type vpnPicker struct {
	options []string
	idx     int
}

// newVPNPicker lists the VPNs and selects current, which is kept as an option
// even if NetworkManager no longer has it.
func newVPNPicker(current string) vpnPicker {
	names := vpnConnections()
	if len(names) == 0 {
		return vpnPicker{}
	}
	p := vpnPicker{options: append([]string{""}, names...)}
	if current != "" {
		if p.idx = slices.Index(p.options, current); p.idx < 0 {
			p.options = append(p.options, current)
			p.idx = len(p.options) - 1
		}
	}
	return p
}

func (p vpnPicker) enabled() bool { return len(p.options) > 0 }

func (p vpnPicker) value() string {
	if !p.enabled() {
		return ""
	}
	return p.options[p.idx]
}

// move handles ←/→ and reports whether the key was used.
func (p *vpnPicker) move(key string) bool {
	n := len(p.options)
	switch key {
	case "right":
		p.idx = (p.idx + 1) % n
	case "left":
		p.idx = (p.idx - 1 + n) % n
	default:
		return false
	}
	return true
}

func (p vpnPicker) view() string {
	v := p.value()
	if v == "" {
		v = "none (default route)"
	}
	return "  ◀ " + v + " ▶"
}

// splitTags splits the Tags input into tags. When the picker is enabled, the
// vpn: tags typed there give way to the picked VPN.
func (p vpnPicker) splitTags(text string) []string {
	var tags []string
	for _, tag := range strings.Split(text, ",") {
		if tag = strings.TrimSpace(tag); tag == "" {
			continue
		}
		if p.enabled() && p.value() != "" && strings.HasPrefix(tag, config.VPNTagPrefix) {
			continue
		}
		tags = append(tags, tag)
	}
	if v := p.value(); v != "" {
		tags = append(tags, config.VPNTagPrefix+v)
	}
	return tags
}

// pickerTags returns the picker for a host's tags and the tags left for the
// Tags input: the first vpn: tag moves to the picker when it is enabled.
func pickerTags(tags []string) (vpnPicker, []string) {
	vpns := config.HostVPNs(config.SSHHost{Tags: tags})
	current := ""
	if len(vpns) > 0 {
		current = vpns[0]
	}
	p := newVPNPicker(current)
	if !p.enabled() || current == "" {
		return p, tags
	}
	rest := slices.Clone(tags)
	for i, t := range rest {
		if v, ok := strings.CutPrefix(t, config.VPNTagPrefix); ok && strings.TrimSpace(v) == current {
			rest = slices.Delete(rest, i, i+1)
			break
		}
	}
	return p, rest
}

// renderVPNField renders the picker with its label, like the text fields.
func renderVPNField(styles Styles, p vpnPicker, focused bool) string {
	label, style := "VPN (NetworkManager)", styles.FormField
	if focused {
		label, style = focusMarker+label+"  ←/→ to choose", styles.FocusedLabel
	}
	return style.Render(label) + "\n" + p.view() + "\n\n"
}

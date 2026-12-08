package ui

import (
	"bytes"
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"
)

// A VPN that fails to come up warns but still runs ssh
func TestVPNExec_WarnsAndRuns(t *testing.T) {
	var out bytes.Buffer
	c := &vpnExec{ExecCommand: execCmd{exec.Command("go", "version")}, ensure: func(io.Writer) error { return errors.New("gagal menyalakan VPN \"X\"") }}
	c.SetStdout(&out)
	c.SetStderr(&out)
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Warning: gagal menyalakan VPN") || !strings.Contains(out.String(), "go version") {
		t.Errorf("output %q", out.String())
	}
}

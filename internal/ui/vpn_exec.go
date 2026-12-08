package ui

import (
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/chaad-grayson/sshin/internal/config"
	"github.com/chaad-grayson/sshin/internal/vpn"
	tea "github.com/charmbracelet/bubbletea"
)

// vpnExec brings the host's VPN up after the TUI released the terminal, so
// its messages are visible, then runs cmd even if the VPN failed.
type vpnExec struct {
	tea.ExecCommand
	ensure func(out io.Writer) error
	stderr io.Writer
}

func (v *vpnExec) SetStderr(w io.Writer) {
	v.stderr = w
	v.ExecCommand.SetStderr(w)
}

func (v *vpnExec) Run() error {
	out := v.stderr
	if out == nil {
		out = os.Stderr
	}
	if err := v.ensure(out); err != nil {
		fmt.Fprintln(out, "Warning:", err)
	}
	return v.ExecCommand.Run()
}

// execCmd lets a plain *exec.Cmd be wrapped as a tea.ExecCommand.
type execCmd struct{ *exec.Cmd }

func (c execCmd) SetStdin(r io.Reader)  { c.Stdin = r }
func (c execCmd) SetStdout(w io.Writer) { c.Stdout = w }
func (c execCmd) SetStderr(w io.Writer) { c.Stderr = w }

// withVPN wraps cmd so the VPN of hostName comes up before it runs.
func (m Model) withVPN(cmd tea.ExecCommand, hostName string) tea.ExecCommand {
	var host config.SSHHost
	for _, h := range m.allHosts {
		if h.Name == hostName {
			host = h
			break
		}
	}
	defaultVPN := ""
	if m.appConfig != nil {
		defaultVPN = m.appConfig.DefaultVPN
	}
	return &vpnExec{ExecCommand: cmd, ensure: func(out io.Writer) error { return vpn.EnsureUp(host, defaultVPN, out) }}
}

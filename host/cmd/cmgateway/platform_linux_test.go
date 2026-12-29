//go:build linux

package main

import (
	"net"
	"path/filepath"
	"testing"
)

func TestLinuxCodexExecutableValidation(t *testing.T) {
	valid := []string{
		"/home/enjie/.npm-global/lib/node_modules/@openai/codex/node_modules/@openai/codex-linux-x64/vendor/x86_64-unknown-linux-musl/bin/codex",
		"/usr/local/bin/codex",
		"/home/enjie/.codex/bin/codex (deleted)",
	}
	for _, p := range valid {
		if !isLinuxCodexExecutable(p) {
			t.Fatalf("expected valid codex executable: %s", p)
		}
	}
	invalid := []string{
		"",
		"codex",
		"/usr/bin/python3",
		"/tmp/fake-codex",
	}
	for _, p := range invalid {
		if isLinuxCodexExecutable(p) {
			t.Fatalf("expected invalid executable: %s", p)
		}
	}
}

func TestLinuxLANInterfaceFilter(t *testing.T) {
	cases := []struct {
		name  string
		flags net.Flags
		want  bool
	}{
		{"enp3s0", net.FlagUp | net.FlagBroadcast, true},
		{"eth0", net.FlagUp | net.FlagBroadcast, true},
		{"wlan0", net.FlagUp | net.FlagBroadcast, true},
		{"wlp2s0", net.FlagUp | net.FlagBroadcast, true},
		{"lo", net.FlagUp | net.FlagLoopback, false},
		{"docker0", net.FlagUp | net.FlagBroadcast, false},
		{"br-5ac7b365fd66", net.FlagUp | net.FlagBroadcast, false},
		{"veth1234", net.FlagUp | net.FlagBroadcast, false},
		{"tailscale0", net.FlagUp | net.FlagPointToPoint, false},
		{"wg0", net.FlagUp | net.FlagPointToPoint, false},
	}
	for _, tc := range cases {
		got := lanInterface(net.Interface{Name: tc.name, Flags: tc.flags})
		if got != tc.want {
			t.Fatalf("lanInterface(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestLinuxStandalonePath(t *testing.T) {
	got := standalonePath("/home/enjie")
	want := filepath.Join("/home/enjie", ".local", "share", "codex-mobile", "conversations")
	if got != want {
		t.Fatalf("standalonePath = %q, want %q", got, want)
	}
}

func TestLinuxAllowControlDaemonAndLaunchProfile(t *testing.T) {
	if !allowControlDaemon {
		t.Fatal("expected allowControlDaemon=true on linux")
	}
	report := (&gateway{dir: "/tmp/test/.codex-mobile"}).launchProfile("status")
	if !report.Ready || !report.Active || !report.Enabled {
		t.Fatalf("unexpected linux launchProfile report: %+v", report)
	}
}

func TestLoopbackListenAddrValidation(t *testing.T) {
	for _, ok := range []string{"127.0.0.1:47358", "[::1]:47358", "localhost:47358"} {
		if !isLoopbackListenAddr(ok) {
			t.Fatalf("expected loopback addr valid: %s", ok)
		}
	}
	for _, bad := range []string{"0.0.0.0:47358", "192.168.5.5:47358", ":47358", "127.0.0.1", ""} {
		if isLoopbackListenAddr(bad) {
			t.Fatalf("expected non-loopback/invalid addr rejected: %s", bad)
		}
	}
}

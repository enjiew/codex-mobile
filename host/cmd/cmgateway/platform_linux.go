//go:build linux

package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const windowsHost = false
const allowControlDaemon = true

func pruneDesktopRuns(string) {}

const restartHint = "。请检查本机 Codex App Server（~/.codex/app-server-control/app-server-control.sock）是否正在运行。"
const unconfirmedBackend = "已连接本机 Codex App Server，尚未确认共享桌面状态"

func desktopPeer(int, string) bool                { return true }
func verifyDesktopPeer(int, string) (bool, error) { return true, nil }
func stateDir(dir string) string                  { return dir }
func prepareState(string) error                   { return nil }
func prepareGateway(dir string) error {
	if err := os.MkdirAll(filepath.Join(dir, "run"), 0700); err != nil || !private(dir, os.ModeDir) {
		return os.ErrPermission
	}
	return nil
}

func openPanel(url string) error {
	if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		fmt.Printf("本机管理页地址（仅本机 127.0.0.1 可访问）：%s\n", url)
		return nil
	}
	opener, err := exec.LookPath("xdg-open")
	if err != nil {
		fmt.Printf("本机管理页地址（仅本机 127.0.0.1 可访问）：%s\n", url)
		return nil
	}
	cmd := exec.Command(opener, url)
	if err := cmd.Start(); err != nil {
		fmt.Printf("本机管理页地址（仅本机 127.0.0.1 可访问）：%s\n", url)
		return nil
	}
	go cmd.Wait()
	return nil
}

func openIndexed(root *os.Root, path string) (*os.File, error) {
	return root.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}

func singleLink(_ *os.File, st os.FileInfo) bool {
	stat, ok := st.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1
}

func gitIndexCommand(ctx context.Context, dir string) (*exec.Cmd, error) {
	gitBin := "/usr/bin/git"
	if _, err := os.Stat(gitBin); err != nil {
		if found, lookErr := exec.LookPath("git"); lookErr == nil {
			gitBin = found
		}
	}
	cmd := exec.CommandContext(ctx, gitBin, "--no-optional-locks", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", ".")
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "GIT_ALLOW_PROTOCOL=", "LC_ALL=C"}
	return cmd, nil
}

func private(path string, mode os.FileMode) bool {
	info, e := os.Stat(path)
	if e != nil || info.Mode()&os.ModeType != mode || info.Mode().Perm()&0077 != 0 {
		return false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Uid == uint32(os.Getuid())
}

func isLinuxCodexExecutable(exe string) bool {
	cleaned := strings.TrimSuffix(strings.TrimSpace(exe), " (deleted)")
	if cleaned == "" || !filepath.IsAbs(cleaned) {
		return false
	}
	if custom := strings.TrimSpace(os.Getenv("MODEX_CODEX_BIN")); custom != "" && filepath.Clean(cleaned) == filepath.Clean(custom) {
		return true
	}
	base := filepath.Base(cleaned)
	return base == "codex"
}

func unixConnPeerCred(conn net.Conn) (*syscall.Ucred, error) {
	uc, ok := conn.(*net.UnixConn)
	if !ok || uc == nil {
		return nil, fmt.Errorf("not a unix socket connection")
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return nil, err
	}
	var (
		ucred   *syscall.Ucred
		sockErr error
	)
	if ctrlErr := raw.Control(func(fd uintptr) {
		ucred, sockErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); ctrlErr != nil {
		return nil, ctrlErr
	}
	if sockErr != nil {
		return nil, sockErr
	}
	return ucred, nil
}

func checkPeer(pid int, socket string, conn net.Conn) error {
	if pid <= 1 {
		return fmt.Errorf("invalid pid")
	}
	uid := uint32(os.Getuid())

	if ucred, err := unixConnPeerCred(conn); err == nil && ucred != nil {
		if ucred.Uid != uid {
			return fmt.Errorf("unexpected peer uid %d", ucred.Uid)
		}
		if int(ucred.Pid) != pid {
			return fmt.Errorf("peer pid mismatch: got %d want %d", ucred.Pid, pid)
		}
	} else {
		procInfo, statErr := os.Stat(fmt.Sprintf("/proc/%d", pid))
		if statErr != nil {
			return fmt.Errorf("process unavailable")
		}
		st, ok := procInfo.Sys().(*syscall.Stat_t)
		if !ok || st.Uid != uid {
			return fmt.Errorf("unexpected process uid")
		}
		lsofBin, lookErr := exec.LookPath("lsof")
		if lookErr != nil {
			return fmt.Errorf("unverified socket")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		out, e := exec.CommandContext(ctx, lsofBin, "-nP", "-a", "-p", strconv.Itoa(pid), "-U", "-Fn").Output()
		if e != nil || !strings.Contains(string(out), "\nn"+socket+"\n") {
			return fmt.Errorf("unverified socket")
		}
	}

	exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil || !isLinuxCodexExecutable(exe) {
		return fmt.Errorf("unexpected backend")
	}
	return nil
}

func desktopRunning() bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	control := filepath.Join(home, ".codex", "app-server-control", "app-server-control.sock")
	_, err = privateSocket(control)
	return err == nil
}

func (g *gateway) launch() {
	g.mu.Lock()
	g.note = "Linux 模式直连本机 ~/.codex/app-server-control/app-server-control.sock，无需启动桌面客户端。"
	g.mu.Unlock()
}

func windowsCommand(string, string) error { return os.ErrInvalid }

func standalonePath(home string) string {
	return filepath.Join(home, ".local", "share", "codex-mobile", "conversations")
}

func createChatDirectory(base string) (string, error) { return os.MkdirTemp(base, "chat-") }
func createChatBase(base string) error                { return os.MkdirAll(base, 0700) }

func lanInterface(it net.Interface) bool {
	if it.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
		return false
	}
	name := strings.ToLower(strings.TrimSpace(it.Name))
	for _, excluded := range []string{
		"lo", "docker", "br-", "veth", "virbr", "tailscale",
		"wg", "tun", "tap", "cni", "flannel", "podman", "kube",
		"cali", "cilium", "zt", "utun", "awdl",
	} {
		if name == excluded || strings.HasPrefix(name, excluded) {
			return false
		}
	}
	for _, allowed := range []string{"en", "eth", "wl", "em", "bond"} {
		if strings.HasPrefix(name, allowed) {
			return true
		}
	}
	return false
}

func configureCockpitCommand(*exec.Cmd) {}

//go:build linux

package main

import (
	"fmt"
	"io"
	"os/exec"
	"time"
)

const linuxSystemdUnit = "modex-gateway.service"

func runModexRestart(dir string, stdout, stderr io.Writer) error {
	systemctl, err := exec.LookPath("systemctl")
	if err != nil {
		return fmt.Errorf("未找到 systemctl，请手动重启 cmgateway 进程")
	}
	cmd := exec.Command(systemctl, "--user", "restart", linuxSystemdUnit)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("重启 systemd 用户服务 %s 失败（可先运行 host/install-linux.sh 安装服务）: %w", linuxSystemdUnit, err)
	}

	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := localPanel(stateDir(dir)); err == nil {
			_, _ = fmt.Fprintln(stdout, "Modex 网关已重启并就绪（~/.codex-mobile/.env 配置已重新加载）。")
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	_, _ = fmt.Fprintln(stdout, "已触发 Modex 网关重启，可用 `modex logs` 查看启动日志。")
	return nil
}

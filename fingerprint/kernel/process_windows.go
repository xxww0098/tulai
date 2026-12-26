//go:build windows

package kernel

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

func configureCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

func killProcessTree(child *os.Process) error {
	// Installers have no job object. Bound the fallback if taskkill is unavailable.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "taskkill", "/PID", strconv.Itoa(child.Pid), "/T", "/F")
	configureCommand(cmd)
	if err := cmd.Run(); err != nil {
		return child.Kill()
	}
	return nil
}

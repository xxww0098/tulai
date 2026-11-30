//go:build windows

package fingerprint

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

func resolvePowerShellPath() string {
	root := strings.TrimSpace(os.Getenv("SystemRoot"))
	if root == "" {
		root = strings.TrimSpace(os.Getenv("WINDIR"))
	}
	if root == "" {
		return "powershell.exe"
	}
	candidate := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		return candidate
	}
	return "powershell.exe"
}

type windowsProcRecord struct {
	ProcessID      int    `json:"ProcessId"`
	ExecutablePath string `json:"ExecutablePath"`
	CommandLine    string `json:"CommandLine"`
}

func listCandidateProcesses(ctx context.Context, selfExe, targetExe string) ([]procCandidate, error) {
	targetName := filepath.Base(strings.TrimSpace(targetExe))
	if targetName == "" {
		targetName = "chrome.exe"
	}
	selfName := filepath.Base(strings.TrimSpace(selfExe))

	script := `[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
$names = @($env:TULAI_PROC_TARGET_NAME, $env:TULAI_PROC_SELF_NAME) | Where-Object { $_ } | Select-Object -Unique
if (-not $names) { '[]'; exit 0 }
$esc = $names | ForEach-Object { "Name='" + ($_.Replace("'", "''")) + "'" }
$filter = $esc -join ' OR '
$items = @()
try {
  $items = @(Get-CimInstance Win32_Process -Filter $filter -ErrorAction Stop | Select-Object ProcessId, ExecutablePath, CommandLine)
} catch {
  $items = @(Get-WmiObject Win32_Process -Filter $filter -ErrorAction SilentlyContinue | Select-Object ProcessId, ExecutablePath, CommandLine)
}
if ($items.Count -eq 0) { '[]' } else { ConvertTo-Json -InputObject $items -Compress }`

	cmd := exec.CommandContext(ctx, resolvePowerShellPath(), "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	cmd.Env = append(os.Environ(),
		"TULAI_PROC_TARGET_NAME="+targetName,
		"TULAI_PROC_SELF_NAME="+selfName,
	)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(out))
	if trimmed == "" {
		return nil, nil
	}
	var records []windowsProcRecord
	if strings.HasPrefix(trimmed, "{") {
		var single windowsProcRecord
		if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
			return nil, err
		}
		records = []windowsProcRecord{single}
	} else {
		if err := json.Unmarshal([]byte(trimmed), &records); err != nil {
			return nil, err
		}
	}
	candidates := make([]procCandidate, 0, len(records))
	for _, r := range records {
		if r.ProcessID <= 0 {
			continue
		}
		candidates = append(candidates, procCandidate{
			PID:         r.ProcessID,
			Executable:  r.ExecutablePath,
			CommandLine: r.CommandLine,
		})
	}
	return candidates, nil
}

func terminateOrphanPID(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	_ = windows.TerminateProcess(h, 1)
	_, _ = windows.WaitForSingleObject(h, 2000)
	return true
}

// On Windows, Chromium holds lockfile open with an exclusive handle while active;
// os.Remove safely fails when a live browser owns it and cleans up only stale files.
func removeStaleProfileLocks(profileDir string) {
	if strings.TrimSpace(profileDir) == "" {
		return
	}
	for _, name := range []string{"lockfile", "SingletonLock", "SingletonSocket", "SingletonCookie"} {
		_ = os.Remove(filepath.Join(profileDir, name))
	}
}

func forceRemoveProfileLocks(profileDir string) {
	removeStaleProfileLocks(profileDir)
}

func waitProfileLockReleased(ctx context.Context, profileDir string, killed int) {
	if strings.TrimSpace(profileDir) == "" {
		return
	}
	lockPath := filepath.Join(profileDir, "lockfile")
	if killed == 0 {
		select {
		case <-ctx.Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
		removeStaleProfileLocks(profileDir)
		return
	}
	deadline := time.Now().Add(1500 * time.Millisecond)
	for {
		err := os.Remove(lockPath)
		if err == nil || os.IsNotExist(err) {
			removeStaleProfileLocks(profileDir)
			return
		}
		if time.Now().After(deadline) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}

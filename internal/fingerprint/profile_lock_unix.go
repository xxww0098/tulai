//go:build !windows

package fingerprint

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func listCandidateProcesses(ctx context.Context, _, _ string) ([]procCandidate, error) {
	cmd := exec.CommandContext(ctx, "ps", "-axo", "pid=,command=")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(out), "\n")
	candidates := make([]procCandidate, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		sep := strings.IndexAny(trimmed, " \t")
		if sep <= 0 {
			continue
		}
		pid, err := strconv.Atoi(trimmed[:sep])
		if err != nil || pid <= 0 {
			continue
		}
		cmdLine := strings.TrimSpace(trimmed[sep+1:])
		if cmdLine == "" {
			continue
		}
		candidates = append(candidates, procCandidate{
			PID:         pid,
			CommandLine: cmdLine,
		})
	}
	return candidates, nil
}

func terminateOrphanPID(pid int) bool {
	if pid <= 0 {
		return false
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		if err == syscall.ESRCH {
			return false
		}
	}
	graceDeadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(graceDeadline) {
		if err := syscall.Kill(pid, 0); err == syscall.ESRCH {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err == syscall.ESRCH {
		return true
	}
	killDeadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(killDeadline) {
		if err := syscall.Kill(pid, 0); err == syscall.ESRCH {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return true
}

// removeStaleProfileLocks clears Chromium's Unix Singleton* symlinks only when
// SingletonLock points to a dead PID on the current host.
func removeStaleProfileLocks(profileDir string) {
	if strings.TrimSpace(profileDir) == "" {
		return
	}
	lockPath := filepath.Join(profileDir, "SingletonLock")
	target, err := os.Readlink(lockPath)
	if err != nil {
		return
	}
	dash := strings.LastIndexByte(target, '-')
	if dash <= 0 || dash >= len(target)-1 {
		return
	}
	host := target[:dash]
	pid, err := strconv.Atoi(target[dash+1:])
	if err != nil || pid <= 0 {
		return
	}
	localHost, err := os.Hostname()
	if err != nil || host != localHost {
		return
	}
	if err := syscall.Kill(pid, 0); err == syscall.ESRCH {
		forceRemoveProfileLocks(profileDir)
	}
}

func forceRemoveProfileLocks(profileDir string) {
	if strings.TrimSpace(profileDir) == "" {
		return
	}
	for _, name := range []string{"SingletonLock", "SingletonSocket", "SingletonCookie", "lockfile"} {
		_ = os.Remove(filepath.Join(profileDir, name))
	}
}

func waitProfileLockReleased(ctx context.Context, _ string, _ int) {
	select {
	case <-ctx.Done():
	case <-time.After(250 * time.Millisecond):
	}
}

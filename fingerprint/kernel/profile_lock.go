package kernel

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xxww0098/tulai/fingerprint/internal/state"
)

// ErrProfileInUse indicates a managed driver or Chromium owns the profile.
var ErrProfileInUse = errors.New("该账号浏览器资料正在被占用")

// ProfileInUseError wraps ErrProfileInUse with a concise user-facing Summary and
// keeps sanitized Playwright/Chromium output in Detail for log diagnostics.
type ProfileInUseError struct {
	Summary         string
	Detail          string
	OtherAppRunning bool
}

func (e *ProfileInUseError) Error() string {
	if e == nil || strings.TrimSpace(e.Summary) == "" {
		return ErrProfileInUse.Error()
	}
	return e.Summary
}

func (e *ProfileInUseError) Unwrap() error { return ErrProfileInUse }

// DiagnosticError returns a detailed error string including sanitized launch diagnostics
// when available, suitable for log files while keeping UI messages concise.
func DiagnosticError(err error) string {
	if err == nil {
		return ""
	}
	var pe *ProfileInUseError
	if errors.As(err, &pe) && strings.TrimSpace(pe.Detail) != "" {
		return pe.Error() + " (" + pe.Detail + ")"
	}
	return err.Error()
}

// IsProfileInUseError reports whether err represents Chromium's
// RESULT_CODE_PROFILE_IN_USE (exitCode=21) or ProcessSingleton profile lock failure.
func IsProfileInUseError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrProfileInUse) {
		return true
	}
	lower := strings.ToLower(err.Error())
	if hasExitCode21(lower) {
		return true
	}
	return strings.Contains(lower, "result_code_profile_in_use") ||
		strings.Contains(lower, "processsingleton") ||
		strings.Contains(lower, "profile appears to be in use") ||
		strings.Contains(lower, "lock file can not be created")
}

func hasExitCode21(lower string) bool {
	for _, prefix := range []string{"exitcode=21", "exit code 21"} {
		idx := 0
		for {
			pos := strings.Index(lower[idx:], prefix)
			if pos < 0 {
				break
			}
			end := idx + pos + len(prefix)
			if end == len(lower) || lower[end] < '0' || lower[end] > '9' {
				return true
			}
			idx = end
		}
	}
	return false
}

var (
	activeProfilesMu sync.Mutex
	activeProfiles   = map[string]*Process{}
)

func canonicalProfileKey(profile string) string {
	profile = strings.TrimSpace(profile)
	if profile == "" {
		return ""
	}
	abs, err := filepath.Abs(profile)
	if err != nil {
		abs = filepath.Clean(profile)
	}
	abs = filepath.Clean(abs)
	if runtime.GOOS == "windows" {
		abs = strings.ToLower(abs)
	}
	return abs
}

func registerActiveProfile(profile string, p *Process) {
	key := canonicalProfileKey(profile)
	if key == "" || p == nil {
		return
	}
	activeProfilesMu.Lock()
	activeProfiles[key] = p
	activeProfilesMu.Unlock()
}

func unregisterActiveProfile(profile string, p *Process) {
	key := canonicalProfileKey(profile)
	if key == "" || p == nil {
		return
	}
	activeProfilesMu.Lock()
	if activeProfiles[key] == p {
		delete(activeProfiles, key)
	}
	activeProfilesMu.Unlock()
}

func hasActiveProfile(profile string) bool {
	key := canonicalProfileKey(profile)
	if key == "" {
		return false
	}
	activeProfilesMu.Lock()
	p := activeProfiles[key]
	activeProfilesMu.Unlock()
	return p.Alive()
}

// ReserveProfile serializes opening and removing one account across app
// processes. Keep its lock beside the directory so it survives removal and
// never leaves an open file inside a directory being deleted on Windows.
func ReserveProfile(dir string) (func(), error) {
	clean := filepath.Clean(dir)
	if strings.TrimSpace(dir) == "" || clean == "." || clean == filepath.Dir(clean) {
		return nil, errors.New("缺少浏览器账号资料目录")
	}
	path := filepath.Join(filepath.Dir(clean), "."+filepath.Base(clean)+".tulai-browser.lock")
	release, err := state.TryLock(path)
	if errors.Is(err, state.ErrBusy) {
		return nil, &ProfileInUseError{
			OtherAppRunning: !hasActiveProfile(clean),
			Summary:         "该账号浏览器资料正在使用中，请先关闭已打开的账号窗口",
		}
	}
	return release, err
}

type procCandidate struct {
	PID         int
	Executable  string
	CommandLine string
}

type profileReclaimResult struct {
	Reclaimed       int
	OtherAppRunning bool
}

var profileReclaimFn = defaultReclaimProfileLock

func defaultReclaimProfileLock(ctx context.Context, targetExe, profileDir string) profileReclaimResult {
	if ctx == nil {
		ctx = context.Background()
	}
	rctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	selfPID := os.Getpid()
	selfExe, _ := os.Executable()
	candidates, err := listCandidateProcesses(rctx, selfExe, targetExe)
	if err != nil {
		removeStaleProfileLocks(profileDir)
		waitProfileLockReleased(rctx, profileDir, 0)
		return profileReclaimResult{}
	}

	pids, otherAppRunning := selectOrphanProfileHolders(
		candidates,
		selfPID,
		selfExe,
		targetExe,
		profileDir,
		runtime.GOOS == "windows",
	)
	if otherAppRunning {
		return profileReclaimResult{OtherAppRunning: true}
	}

	killed := 0
	for _, pid := range pids {
		if rctx.Err() != nil {
			break
		}
		if terminateOrphanPID(pid) {
			killed++
		}
	}
	forceRemoveProfileLocks(profileDir)
	waitProfileLockReleased(rctx, profileDir, killed)
	return profileReclaimResult{Reclaimed: killed}
}

func selectOrphanProfileHolders(
	candidates []procCandidate,
	selfPID int,
	selfExe, targetExe, targetProfile string,
	caseInsensitive bool,
) (pids []int, otherAppRunning bool) {
	normSelf := normalizePathForMatch(selfExe, caseInsensitive)
	normTargetExe := normalizePathForMatch(targetExe, caseInsensitive)
	normProfile := normalizePathForMatch(targetProfile, caseInsensitive)

	if normSelf != "" && !isTestBinaryName(selfExe) {
		for _, c := range candidates {
			if c.PID <= 0 || c.PID == selfPID {
				continue
			}
			if executableMatches(c, normSelf, caseInsensitive) {
				return nil, true
			}
		}
	}

	if normTargetExe == "" || normProfile == "" {
		return nil, false
	}

	type matched struct {
		pid    int
		isMain bool
	}
	var found []matched
	seen := make(map[int]bool)
	for _, c := range candidates {
		if c.PID <= 0 || c.PID == selfPID || seen[c.PID] {
			continue
		}
		if !executableMatches(c, normTargetExe, caseInsensitive) {
			continue
		}
		argProfile := normalizePathForMatch(extractUserDataDirArg(c.CommandLine), caseInsensitive)
		if argProfile == "" || argProfile != normProfile {
			continue
		}
		seen[c.PID] = true
		isMain := !strings.Contains(strings.ToLower(c.CommandLine), "--type=")
		found = append(found, matched{pid: c.PID, isMain: isMain})
	}

	// Terminate the main browser process before helper processes so ProcessSingleton
	// tears down cleanly instead of triggering helper respawns.
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].isMain != found[j].isMain {
			return found[i].isMain
		}
		return found[i].pid < found[j].pid
	})
	out := make([]int, len(found))
	for i, m := range found {
		out[i] = m.pid
	}
	return out, false
}

func executableMatches(c procCandidate, normTarget string, caseInsensitive bool) bool {
	if normTarget == "" {
		return false
	}
	if exe := normalizePathForMatch(c.Executable, caseInsensitive); exe != "" {
		return exe == normTarget
	}
	firstTok := normalizePathForMatch(firstCommandLineArg(c.CommandLine), caseInsensitive)
	if firstTok != "" && firstTok == normTarget {
		return true
	}
	// Handle unquoted paths containing spaces (such as macOS "Application Support")
	// returned by `ps -axo pid=,command=`.
	normCmd := normalizePathForMatch(c.CommandLine, caseInsensitive)
	if normCmd == normTarget {
		return true
	}
	if strings.HasPrefix(normCmd, normTarget) && len(normCmd) > len(normTarget) {
		next := normCmd[len(normTarget)]
		return next == ' ' || next == '\t'
	}
	return false
}

func isTestBinaryName(exePath string) bool {
	s := strings.ToLower(strings.TrimSpace(exePath))
	s = strings.ReplaceAll(s, `\`, `/`)
	if idx := strings.LastIndexByte(s, '/'); idx >= 0 {
		s = s[idx+1:]
	}
	return strings.HasSuffix(s, ".test") || strings.HasSuffix(s, ".test.exe")
}

func normalizePathForMatch(raw string, caseInsensitive bool) string {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, `"'`)
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, `\`, `/`)
	for strings.Contains(s, "//") {
		s = strings.ReplaceAll(s, "//", "/")
	}
	for len(s) > 1 && strings.HasSuffix(s, "/") {
		// Preserve Windows drive roots like "C:/".
		if len(s) == 3 && s[1] == ':' && s[2] == '/' {
			break
		}
		s = strings.TrimSuffix(s, "/")
	}
	if caseInsensitive {
		s = strings.ToLower(s)
	}
	return s
}

func firstCommandLineArg(cmdLine string) string {
	s := strings.TrimSpace(cmdLine)
	if s == "" {
		return ""
	}
	if s[0] == '"' || s[0] == '\'' {
		quote := s[0]
		if end := strings.IndexByte(s[1:], quote); end >= 0 {
			return s[1 : 1+end]
		}
		return s[1:]
	}
	if idx := strings.IndexAny(s, " \t\r\n"); idx >= 0 {
		return s[:idx]
	}
	return s
}

func extractUserDataDirArg(cmdLine string) string {
	const flag = "--user-data-dir"
	lower := strings.ToLower(cmdLine)
	searchFrom := 0
	for searchFrom < len(lower) {
		pos := strings.Index(lower[searchFrom:], flag)
		if pos < 0 {
			return ""
		}
		start := searchFrom + pos
		wrapQuote := byte(0)
		if start > 0 {
			prev := cmdLine[start-1]
			if prev == '"' || prev == '\'' {
				if start-1 == 0 || isSpaceByte(cmdLine[start-2]) {
					wrapQuote = prev
				} else {
					searchFrom = start + len(flag)
					continue
				}
			} else if !isSpaceByte(prev) {
				searchFrom = start + len(flag)
				continue
			}
		}

		after := start + len(flag)
		if after >= len(cmdLine) {
			return ""
		}
		switch cmdLine[after] {
		case '=':
			rest := cmdLine[after+1:]
			if wrapQuote != 0 {
				if end := strings.IndexByte(rest, wrapQuote); end >= 0 {
					return strings.TrimSpace(rest[:end])
				}
				return strings.TrimSpace(rest)
			}
			return readArgValue(rest)
		case ' ', '\t':
			rest := strings.TrimLeft(cmdLine[after:], " \t")
			return readArgValue(rest)
		default:
			searchFrom = after
		}
	}
	return ""
}

func readArgValue(rest string) string {
	if rest == "" {
		return ""
	}
	if rest[0] == '"' || rest[0] == '\'' {
		quote := rest[0]
		if end := strings.IndexByte(rest[1:], quote); end >= 0 {
			return strings.TrimSpace(rest[1 : 1+end])
		}
		return strings.TrimSpace(rest[1:])
	}
	// When reading unquoted `ps` output, spaces can appear inside profile paths
	// (e.g. "Application Support"). Stop at the next Chromium flag or trailing URL.
	end := len(rest)
	for _, marker := range []string{" --", "\t--", " about:", "\tabout:", " http://", " https://"} {
		if idx := strings.Index(rest, marker); idx >= 0 && idx < end {
			end = idx
		}
	}
	return strings.TrimSpace(rest[:end])
}

func isSpaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

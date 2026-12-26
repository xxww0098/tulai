package kernel

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	currentPlatform = runtime.GOOS + "/" + runtime.GOARCH
	releaseTag      = "chromium-kernels"
	releaseAPI      = "https://api.github.com/repos/yushui2022/Moltskin-Browser/releases/tags/" + releaseTag
	releaseBase     = "https://github.com/yushui2022/Moltskin-Browser/releases/download/" + releaseTag + "/"
)

type kernelBuild struct {
	File, SHA256, RelExe string
}

// First installs (including offline installs) use only these reviewed digests.
// The publisher ships independent versions and revisions per target.
var pinnedBuilds = map[string]kernelBuild{
	"darwin/arm64": {
		File:   "moltskin-kernel-159.0.8154.113-macos-arm64-v118.tar.gz",
		SHA256: "8f010b9c86949ba23b6fe3b6ccd951d86e967f3bf16df360d26192e169cb2314",
		RelExe: "Moltskin Browser.app/Contents/MacOS/Chromium",
	},
	"windows/amd64": {
		File:   "moltskin-kernel-159.0.8154.113-windows-x64-v118.zip",
		SHA256: "9981ae0aace7f164733ae67280623c90839e2412ecb2b3ecac5a1cf2020368af",
		RelExe: "chrome.exe",
	},
	"linux/amd64": {
		File:   "moltskin-kernel-159.0.8154.59-linux-x64.tar.gz",
		SHA256: "94d42a58e78b612b726bc91845ac06632575d90a1872a98036307e71bedaa575",
		RelExe: "chrome",
	},
}

// Release binds an update preview to one verified asset. Consumers receive the
// version without needing to pass URLs or checksums through the UI.
type Release struct {
	Version string
	build   kernelBuild
}

func (r Release) url() string { return releaseBase + r.build.File }

type releaseEntry struct {
	Tag    string         `json:"tag_name"`
	Draft  bool           `json:"draft"`
	Assets []releaseAsset `json:"assets"`
}

type releaseAsset struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}

var assetPattern = regexp.MustCompile(`^moltskin-kernel-(\d+\.\d+\.\d+\.\d+)-(macos-arm64|windows-x64|linux-x64)(-v[1-9]\d*)?\.(tar\.gz|zip)$`)

// Asset names are also the only source of version information in the shared tag.
func assetVersion(file, platform string) string {
	m := assetPattern.FindStringSubmatch(file)
	if m == nil {
		return ""
	}
	switch platform {
	case "darwin/arm64":
		if m[2] != "macos-arm64" || m[4] != "tar.gz" {
			return ""
		}
	case "windows/amd64":
		if m[2] != "windows-x64" || m[4] != "zip" {
			return ""
		}
	case "linux/amd64":
		if m[2] != "linux-x64" || m[4] != "tar.gz" {
			return ""
		}
	default:
		return ""
	}
	return m[1] + m[3]
}

// Version returns the pinned first-install version for the current platform.
// Installed runtimes may have a newer browser.
func Version() string { return assetVersion(pinnedBuilds[currentPlatform].File, currentPlatform) }

func versionParts(tag string) ([5]int, bool) {
	var v [5]int
	base, revision, hasRevision := strings.Cut(tag, "-v")
	parts := strings.Split(base, ".")
	if len(parts) != 4 {
		return v, false
	}
	if hasRevision {
		parts = append(parts, revision)
	}
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 31)
		if err != nil || (len(part) > 1 && part[0] == '0') {
			return v, false
		}
		v[i] = int(n)
	}
	return v, v[0] > 0 && (!hasRevision || v[4] > 0)
}

func compatible(version string) bool {
	current, ok := versionParts(version)
	minimum, supported := versionParts(Version())
	return ok && supported && slices.Compare(current[:], minimum[:]) >= 0
}

func sha256Value(value string) string {
	if raw, err := hex.DecodeString(value); err == nil && len(raw) == 32 {
		return strings.ToLower(value)
	}
	return ""
}

func selectRelease(entry releaseEntry, current, platform string) (*Release, error) {
	latest, ok := versionParts(current)
	if !ok {
		return nil, errors.New("当前内核版本无效")
	}
	// The publisher marks its permanent asset bucket as a prerelease to
	// separate it from desktop releases. Only the exact published tag and
	// versioned kernel artifacts with GitHub SHA-256 metadata are eligible.
	if entry.Tag != releaseTag || entry.Draft {
		return nil, errors.New("不是已发布的 Chromium 内核目录")
	}
	var best *Release
	for _, asset := range entry.Assets {
		version := assetVersion(asset.Name, platform)
		next, valid := versionParts(version)
		if !valid || slices.Compare(next[:], latest[:]) <= 0 || asset.Size <= 0 || asset.Size > maxArchiveSize {
			continue
		}
		digest, ok := strings.CutPrefix(asset.Digest, "sha256:")
		if !ok || sha256Value(digest) == "" {
			continue
		}
		latest = next
		best = &Release{Version: version, build: kernelBuild{File: asset.Name, SHA256: sha256Value(digest), RelExe: pinnedBuilds[platform].RelExe}}
	}
	return best, nil
}

// AvailableUpdate reads metadata from the publisher. Download mirrors cannot
// supply the trusted checksum or change the selected file. A nil client uses
// http.DefaultClient. Applications can supply their own HTTP proxy policy.
func (rt Runtime) AvailableUpdate(ctx context.Context, client *http.Client) (*Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseAPI, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "tulai-fingerprint")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("检查浏览器内核更新 HTTP %d", resp.StatusCode)
	}
	const limit = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, errors.New("内核更新信息过大")
	}
	var entry releaseEntry
	if err := json.Unmarshal(raw, &entry); err != nil {
		return nil, fmt.Errorf("读取内核发行信息: %w", err)
	}
	return selectRelease(entry, rt.Version, currentPlatform)
}

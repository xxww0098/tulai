package kernel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestPinnedAssetsAndPlatform(t *testing.T) {
	for platform, build := range pinnedBuilds {
		version := assetVersion(build.File, platform)
		if parts, valid := versionParts(version); !valid || parts[0] != 159 || sha256Value(build.SHA256) == "" || build.RelExe == "" {
			t.Errorf("incomplete build for %s: %+v", platform, build)
		}
		for other := range pinnedBuilds {
			if other != platform && assetVersion(build.File, other) != "" {
				t.Errorf("%s selected for %s", build.File, other)
			}
		}
		if _, err := selectRelease(releaseEntry{Tag: releaseTag}, version, platform); err != nil {
			t.Error(err)
		}
	}
	for _, name := range []string{
		"../moltskin-kernel-160.0.0.1-windows-x64-v1.zip",
		"moltskin-kernel-160.0.0.1-windows-arm64-v1.zip",
		"moltskin-kernel-160.0.0.1-windows-x64-v1.tar.gz",
		"moltskin-kernel-160.0.0.1-windows-x64-v1.zip.exe",
		"moltskin-kernel-160.0.0.1-windows-x64-beta.zip",
	} {
		if assetVersion(name, "windows/amd64") != "" {
			t.Errorf("accepted %q", name)
		}
	}
	for _, v := range []string{"v159.0.1.2", "159", "159.0.0.01", "159.0.0.1-v", "159.0.0.1-v0", "159.0.0.1-v10.zip", "159.0.0.2147483648"} {
		if _, ok := versionParts(v); ok {
			t.Errorf("accepted %q", v)
		}
	}
}

func TestSelectReleaseRequiresMatchingVerifiedAssetAndComparesRevisions(t *testing.T) {
	digest := strings.Repeat("ab", 32)
	const selected = "moltskin-kernel-160.0.11.4-windows-x64-v121.zip"
	const future = "moltskin-kernel-161.0.0.1-windows-x64.zip"
	entry := releaseEntry{Tag: releaseTag, Assets: []releaseAsset{
		{"moltskin-kernel-160.0.9.8-windows-x64-v942.zip", "sha256:" + digest, 4096},
		{selected, "sha256:" + digest, 4096},
		{"moltskin-kernel-160.0.11.4-windows-x64-v99.zip", "sha256:" + digest, 4096},
		{"moltskin-kernel-160.0.11.4-windows-x64.zip", "sha256:" + digest, 4096},
		{"moltskin-kernel-165.0.0.1-linux-x64.tar.gz", "sha256:" + digest, 4096},
		{future, "sha256:" + digest, maxArchiveSize + 1},
		{future, "sha256:" + digest, 0},
		{future, "sha256:invalid", 4096},
		{future, "sha1:" + digest, 4096},
		{future, "", 4096},
	}}
	got, err := selectRelease(entry, "160.0.11.4-v117", "windows/amd64")
	if err != nil || got == nil || got.Version != "160.0.11.4-v121" || got.build.SHA256 != digest || got.build.RelExe != "chrome.exe" || got.url() != releaseBase+selected {
		t.Fatalf("wrong update: %+v %v", got, err)
	}
	if next, err := selectRelease(entry, got.Version, "windows/amd64"); err != nil || next != nil {
		t.Fatalf("unexpected update: %+v %v", next, err)
	}
	for _, bad := range []releaseEntry{{Tag: "other"}, {Tag: releaseTag, Draft: true}} {
		if _, err := selectRelease(bad, got.Version, "windows/amd64"); err == nil {
			t.Errorf("invalid catalog: %+v", bad)
		}
	}
	if _, err := selectRelease(entry, "broken", "windows/amd64"); err == nil {
		t.Fatal("accepted invalid installed version")
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (fn transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestUpdatePreviewBindsVersionAndFile(t *testing.T) {
	if _, ok := pinnedBuilds[currentPlatform]; !ok {
		t.Skip("unsupported host")
	}
	build := pinnedBuilds[currentPlatform]
	entry := releaseEntry{Tag: releaseTag, Assets: []releaseAsset{{build.File, "sha256:" + build.SHA256, 1024}}}
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != releaseAPI || req.Method != http.MethodGet {
			t.Fatalf("untrusted request: %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})}
	rt := Runtime{Version: "1.0.0.0"}
	release, err := rt.AvailableUpdate(t.Context(), client)
	if err != nil || release == nil || release.build != build || release.Version != Version() {
		t.Fatalf("preview: %+v %v", release, err)
	}
	release.Version = "999.0.0.0"
	if _, err := rt.Update(t.Context(), "", *release, nil); err == nil || !strings.Contains(err.Error(), "预览") {
		t.Fatalf("tampered version: %v", err)
	}
}

func TestUpdateCancellationDoesNotFetchReleases(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (Runtime{Version: Version()}).AvailableUpdate(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled update: %v", err)
	}
}

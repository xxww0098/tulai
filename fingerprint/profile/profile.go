// Package profile owns tulai's per-account browser settings and device identity.
package profile

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/xxww0098/tulai/fingerprint/internal/state"
)

const (
	profileFile    = ".tulai-profile.json"
	editLock       = ".tulai-profile.lock"
	generationLock = ".tulai-profile-gen.lock"
	maxFileSize    = 64 << 10
)

// Preferences contains account settings that can change between launches.
type Preferences struct {
	Lang         string `json:"lang,omitempty"`
	Timezone     string `json:"timezone,omitempty"`
	WindowWidth  int    `json:"windowWidth,omitempty"`
	WindowHeight int    `json:"windowHeight,omitempty"`
	ColorScheme  string `json:"colorScheme,omitempty"`
	// Only allow preset IDs in profiles. Native flags and API values are
	// resolved together, never accepted from an imported template.
	Platform      string  `json:"platform,omitempty"`
	Cores         int     `json:"cores,omitempty"`
	Memory        int     `json:"memory,omitempty"`
	Display       string  `json:"display,omitempty"`
	GPU           string  `json:"gpu,omitempty"`
	Canvas        string  `json:"canvas,omitempty"`
	Audio         string  `json:"audio,omitempty"`
	ClientRects   string  `json:"clientRects,omitempty"`
	WebGL         string  `json:"webgl,omitempty"`
	Fonts         string  `json:"fonts,omitempty"`
	Speech        string  `json:"speech,omitempty"`
	MediaCapture  string  `json:"mediaCapture,omitempty"`
	Geolocation   string  `json:"geolocation,omitempty"`
	Latitude      float64 `json:"latitude,omitempty"`
	Longitude     float64 `json:"longitude,omitempty"`
	Accuracy      int     `json:"accuracy,omitempty"`
	WebRTC        string  `json:"webRtc,omitempty"`
	KernelVersion string  `json:"kernelVersion,omitempty"`
	FollowExit    bool    `json:"followExit,omitempty"`
}

type Screen struct {
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	AvailTop     int     `json:"availTop"`
	AvailBottom  int     `json:"availBottom"`
	DPR          float64 `json:"dpr"`
	WindowWidth  int     `json:"windowWidth"`
	WindowHeight int     `json:"windowHeight"`
	WindowX      int     `json:"windowX"`
	WindowY      int     `json:"windowY"`
}

// Identity is generated once, independently of editable preferences.
type Identity struct {
	Seed                uint32 `json:"seed"`
	HardwareConcurrency int    `json:"hardwareConcurrency"`
	DeviceMemory        int    `json:"deviceMemory"`
	Screen              Screen `json:"screen"`
}

type Profile struct {
	Identity    `json:"identity,omitzero"`
	Preferences `json:"preferences"`
}

var (
	languageTag = regexp.MustCompile(`^[a-zA-Z]{2,8}(-[a-zA-Z0-9]{1,8})*$`)
	errInvalid  = errors.New("指纹配置不完整或无效，请恢复原文件后重试")
)

func (p Preferences) Validate() error {
	if p.Lang != "" && (len(p.Lang) > 64 || !languageTag.MatchString(p.Lang)) {
		return errors.New("语言须为语言标签，例如 zh-CN")
	}
	if p.Timezone != "" {
		if _, err := time.LoadLocation(p.Timezone); err != nil || p.Timezone == "Local" {
			return errors.New("时区须为 IANA 时区，例如 Asia/Shanghai")
		}
	}
	if (p.WindowWidth == 0) != (p.WindowHeight == 0) || p.WindowWidth < 0 || p.WindowHeight < 0 || p.WindowWidth > 32768 || p.WindowHeight > 32768 {
		return errors.New("窗口宽高须同时留空，或填写 1 至 32768 之间的像素数")
	}
	switch p.ColorScheme {
	case "", "system", "dark", "light":
		return p.validateDevice()
	}
	return errors.New("网页外观须为默认、跟随系统、深色或浅色")
}

func (s Screen) valid() bool {
	if s.Width < 1024 || s.Width > 7680 || s.Height < 720 || s.Height > 4320 ||
		s.AvailTop < 0 || s.AvailTop >= s.Height || s.AvailBottom < 0 || s.AvailBottom >= s.Height ||
		s.WindowWidth < 1024 || s.WindowWidth > s.Width ||
		s.WindowHeight < 600 || s.WindowHeight > s.Height-s.AvailTop-s.AvailBottom {
		return false
	}
	switch s.DPR {
	case 1, 1.25, 1.5, 2:
	default:
		return false
	}
	return s.WindowX >= 0 && s.WindowX <= s.Width-s.WindowWidth &&
		s.WindowY >= s.AvailTop && s.WindowY <= s.Height-s.AvailBottom-s.WindowHeight
}

func (id Identity) validate(platform string) error {
	if id.Seed < minSeed || id.Seed > maxSeed || !id.Screen.valid() ||
		!platforms[platform].supports(id) {
		return errInvalid
	}
	return nil
}

func decode(data []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(dst) != nil || dec.Decode(new(any)) != io.EOF {
		return errInvalid
	}
	return nil
}

// Read never creates a directory or generates an identity. A preferences-only
// file is valid before first launch. An incomplete identity is never repaired.
func Read(dir string) (Profile, error) {
	if strings.TrimSpace(dir) == "" {
		return Profile{}, errors.New("缺少浏览器资料目录")
	}
	data, err := state.Read(filepath.Join(dir, profileFile), maxFileSize)
	if errors.Is(err, os.ErrNotExist) {
		return Profile{}, nil
	}
	if err != nil {
		return Profile{}, err
	}
	var record struct {
		Identity    json.RawMessage `json:"identity"`
		Preferences *Preferences    `json:"preferences"`
	}
	if decode(data, &record) != nil || record.Preferences == nil {
		return Profile{}, errInvalid
	}
	p := Profile{Preferences: *record.Preferences}
	if record.Identity != nil && (decode(record.Identity, &p.Identity) != nil || p.Identity.validate(hostPlatform()) != nil) {
		return Profile{}, errInvalid
	}
	return p, p.Preferences.Validate()
}

// Save updates only the preferences, even during concurrent first launches.
func (p Preferences) Save(ctx context.Context, dir string) error {
	p.Lang, p.Timezone = strings.TrimSpace(p.Lang), strings.TrimSpace(p.Timezone)
	if err := p.Validate(); err != nil {
		return err
	}
	if err := prepareDir(dir); err != nil {
		return err
	}
	return p.Apply(ctx, []string{dir})
}

// Apply edits pre-resolved account directories. Check every existing record
// before writing any, acquire locks in one order, and restore earlier writes
// if a later rename fails or the request is canceled. Never copy an identity.
func (p Preferences) Apply(ctx context.Context, dirs []string) error {
	if len(dirs) == 0 {
		return errors.New("请选择要应用指纹设置的账号")
	}
	p.Lang, p.Timezone = strings.TrimSpace(p.Lang), strings.TrimSpace(p.Timezone)
	if err := p.Validate(); err != nil {
		return err
	}
	paths := make([]string, len(dirs))
	seen := make([]os.FileInfo, 0, len(dirs))
	for i, dir := range dirs {
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() || filepath.Clean(dir) == "." || filepath.Clean(dir) == filepath.Dir(dir) {
			return errors.New("账号资料必须是独立目录")
		}
		if slices.ContainsFunc(seen, func(other os.FileInfo) bool { return os.SameFile(info, other) }) {
			return errors.New("多个账号指向了同一个浏览器资料目录")
		}
		seen = append(seen, info)
		abs, err := filepath.Abs(dir)
		if err != nil {
			return err
		}
		paths[i], err = filepath.EvalSymlinks(abs)
		if err != nil {
			return err
		}
	}
	slices.SortFunc(paths, func(a, b string) int {
		if order := strings.Compare(strings.ToLower(a), strings.ToLower(b)); order != 0 {
			return order
		}
		return strings.Compare(a, b)
	})
	records := make([]Profile, len(paths))
	for i, dir := range paths {
		unlock, err := state.Lock(ctx, filepath.Join(dir, editLock), nil)
		if err != nil {
			return err
		}
		defer unlock()
		records[i], err = Read(dir)
		if err != nil {
			return err
		}
	}
	for i, dir := range paths {
		next := records[i]
		next.Preferences = p
		if err := next.save(ctx, dir); err != nil {
			for j := i - 1; j >= 0; j-- {
				if undo := records[j].save(context.WithoutCancel(ctx), paths[j]); undo != nil {
					err = errors.Join(err, errors.New("部分账号未能还原，请核对指纹设置"), undo)
				}
			}
			return err
		}
	}
	return nil
}

func prepareDir(dir string) error {
	if clean := filepath.Clean(dir); strings.TrimSpace(dir) == "" || clean == "." || clean == filepath.Dir(clean) {
		return errors.New("缺少浏览器资料目录")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return errors.New("浏览器资料必须是独立目录")
	}
	return nil
}

func (p Profile) save(ctx context.Context, dir string) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil || len(data)+1 > maxFileSize {
		return errInvalid
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return state.Write(filepath.Join(dir, profileFile), append(data, '\n'))
}

package ui

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/xxww0098/tulai/fingerprint/kernel"
	"github.com/xxww0098/tulai/fingerprint/network"
	"github.com/xxww0098/tulai/fingerprint/profile"
	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/store"
)

// The editable type deliberately excludes the generated identifier.
type BrowserFingerprintDTO profile.Preferences

type BrowserDeviceDTO struct {
	HardwareConcurrency int     `json:"hardwareConcurrency"`
	DeviceMemory        int     `json:"deviceMemory"`
	ScreenWidth         int     `json:"screenWidth"`
	ScreenHeight        int     `json:"screenHeight"`
	DevicePixelRatio    float64 `json:"devicePixelRatio"`
	GPU                 string  `json:"gpu,omitempty"`
}

type BrowserFingerprintInfoDTO struct {
	Preferences BrowserFingerprintDTO `json:"preferences"`
	Device      *BrowserDeviceDTO     `json:"device,omitempty"`
	Report      *kernel.Report        `json:"report,omitempty"`
}

type FingerprintCatalogDTO struct {
	Systems         []profile.DeviceOptions `json:"systems"`
	Kernels         []kernel.Edition        `json:"kernels"`
	Templates       []profile.Template      `json:"templates"`
	TemplateProblem string                  `json:"templateProblem,omitempty"`
}

// Resolve all IDs in a single actor call. Browser work, file locks, network
// activity and native dialogs must not hold up the UI actor.
func (s *BrowserService) fingerprintAccounts(ctx context.Context, ids []int64) ([]store.Browser, error) {
	if s.app == nil {
		return nil, errors.New("应用尚未就绪")
	}
	if len(ids) == 0 {
		return nil, errors.New("请先选择浏览器账号")
	}
	rows, err := callValue(s.app, ctx, func() []store.Browser {
		result := make([]store.Browser, 0, len(ids))
		seen := make(map[int64]bool)
		for _, id := range ids {
			b, ok := s.app.browserByID(id)
			if !ok || seen[id] {
				return nil
			}
			seen[id] = true
			result = append(result, b)
		}
		return result
	})
	if err != nil {
		return nil, err
	}
	if len(rows) != len(ids) {
		return nil, errors.New("找不到浏览器账号或重复选择了账号，请刷新后重试")
	}
	return rows, nil
}

func (s *BrowserService) GetAccountFingerprint(ctx context.Context, id int64) (BrowserFingerprintInfoDTO, error) {
	var info BrowserFingerprintInfoDTO
	rows, err := s.fingerprintAccounts(ctx, []int64{id})
	if err != nil {
		return info, err
	}
	dir, err := browser.AccountProfileDir(s.app.dataRoot, rows[0], false)
	if err != nil {
		return info, err
	}
	saved, err := profile.Read(dir)
	if err != nil {
		return info, err
	}
	info.Preferences = BrowserFingerprintDTO(saved.Preferences)
	if saved.Seed != 0 {
		device, err := saved.Device()
		if err != nil {
			return info, err
		}
		info.Device = &BrowserDeviceDTO{
			HardwareConcurrency: device.HardwareConcurrency, DeviceMemory: device.DeviceMemory,
			ScreenWidth: device.Screen.Width, ScreenHeight: device.Screen.Height, DevicePixelRatio: device.Screen.DPR,
			GPU: device.Graphics.Name,
		}
		info.Report = kernel.LastReport(s.app.manager.RuntimeDir(), dir, saved)
	}
	return info, nil
}

func (s *BrowserService) GetFingerprintCatalog(ctx context.Context) (FingerprintCatalogDTO, error) {
	if s.app == nil {
		return FingerprintCatalogDTO{}, errors.New("应用尚未就绪")
	}
	templates, err := profile.Templates(s.app.dataRoot)
	catalog := FingerprintCatalogDTO{Systems: profile.Catalog(), Templates: templates, Kernels: kernel.Editions(ctx, s.app.manager.RuntimeDir())}
	if err != nil {
		catalog.TemplateProblem = "无法读取自定义模板，请检查本地模板文件"
	}
	return catalog, ctx.Err()
}

func (s *BrowserService) SaveAccountFingerprint(ctx context.Context, id int64, prefs BrowserFingerprintDTO) error {
	return s.ApplyAccountFingerprints(ctx, []int64{id}, prefs)
}

func (s *BrowserService) ApplyAccountFingerprints(ctx context.Context, ids []int64, prefs BrowserFingerprintDTO) error {
	if s.app == nil {
		return errors.New("应用尚未就绪")
	}
	p := profile.Preferences(prefs)
	rows, err := s.fingerprintAccounts(ctx, ids)
	if err != nil {
		return err
	}
	dirs := make([]string, len(rows))
	for i, b := range rows {
		dir, err := browser.AccountProfileDir(s.app.dataRoot, b, false)
		if err != nil {
			return fmt.Errorf("账号 %s 的资料无效: %w", b.Name, err)
		}
		dirs[i] = dir
	}
	if err := kernel.ValidatePreferences(ctx, s.app.manager.RuntimeDir(), p, dirs...); err != nil {
		return err
	}
	// Capability discovery may take a few seconds. Verify that each account
	// still owns the same path before creating any missing directories.
	prepareErr, err := callValue(s.app, ctx, func() error {
		for i, row := range rows {
			current, ok := s.app.browserByID(row.ID)
			if !ok || current.UserDataDir != row.UserDataDir {
				return errors.New("账号已更改，请刷新后重试")
			}
			dir, err := browser.AccountProfileDir(s.app.dataRoot, current, true)
			if err != nil {
				return err
			}
			if dir != dirs[i] {
				return errors.New("账号资料目录已更改，请刷新后重试")
			}
		}
		return nil
	})
	if err != nil || prepareErr != nil {
		return errors.Join(err, prepareErr)
	}
	return p.Apply(ctx, dirs)
}

func (s *BrowserService) InspectAccountFingerprint(ctx context.Context, id int64) (BrowserFingerprintInfoDTO, error) {
	rows, err := s.fingerprintAccounts(ctx, []int64{id})
	if err != nil {
		return BrowserFingerprintInfoDTO{}, err
	}
	dir, err := browser.AccountProfileDir(s.app.dataRoot, rows[0], true)
	if err != nil {
		return BrowserFingerprintInfoDTO{}, err
	}
	if _, err := kernel.Inspect(ctx, s.app.manager.RuntimeDir(), dir, nil); err != nil {
		return BrowserFingerprintInfoDTO{}, err
	}
	return s.GetAccountFingerprint(ctx, id)
}

func (s *BrowserService) CheckAccountExit(ctx context.Context, id int64) (network.Exit, error) {
	rows, err := s.fingerprintAccounts(ctx, []int64{id})
	if err != nil {
		return network.Exit{}, err
	}
	proxy, err := browser.AccountProxy(rows[0].Proxy)
	if err != nil {
		return network.Exit{}, err
	}
	return network.Check(ctx, proxy)
}

func (s *BrowserService) SaveFingerprintTemplate(ctx context.Context, name string, prefs BrowserFingerprintDTO) ([]profile.Template, error) {
	if s.app == nil {
		return nil, errors.New("应用尚未就绪")
	}
	if err := os.MkdirAll(s.app.dataRoot, 0700); err != nil {
		return nil, err
	}
	return profile.SaveTemplate(ctx, s.app.dataRoot, name, profile.Preferences(prefs))
}

func (s *BrowserService) DeleteFingerprintTemplate(ctx context.Context, name string) ([]profile.Template, error) {
	if s.app == nil {
		return nil, errors.New("应用尚未就绪")
	}
	return profile.DeleteTemplate(ctx, s.app.dataRoot, name)
}

func (s *BrowserService) ExportFingerprint(ctx context.Context, prefs BrowserFingerprintDTO) (bool, error) {
	if s.app == nil {
		return false, errors.New("应用尚未就绪")
	}
	data, err := profile.Preferences(prefs).Export()
	if err != nil {
		return false, err
	}
	saved, _, err := s.app.saveFileAsync(ctx, "tulai-chromium.json", "application/json", data)
	return saved, err
}

// Import returns a draft. Only explicit Save/Apply may change an account.
func (s *BrowserService) ImportFingerprint(ctx context.Context) (*BrowserFingerprintDTO, error) {
	if s.app == nil {
		return nil, errors.New("应用尚未就绪")
	}
	paths, err := s.app.pickFilesAsync(ctx, "导入指纹配置", false, []string{"json"}, "图来 Chromium 配置")
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	p, err := profile.Import(paths[0])
	if err != nil {
		return nil, err
	}
	out := BrowserFingerprintDTO(p)
	return &out, nil
}

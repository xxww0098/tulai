package profile

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/xxww0098/tulai/fingerprint/internal/state"
)

const (
	templateFormat = "tulai.chromium.preferences.v1"
	templateFile   = ".tulai-device-templates.json"
	maxTemplates   = 50
)

// Template deliberately excludes identity, proxy, account ID and browser data.
type Template struct {
	Name        string      `json:"name"`
	Preferences Preferences `json:"preferences"`
	BuiltIn     bool        `json:"builtIn,omitempty"`
}

func builtIns() []Template {
	return []Template{
		{"自动分配", Preferences{}, true},
		{"限制访问", Preferences{Fonts: "restrict", MediaCapture: "block", Geolocation: "block", WebRTC: "proxy", WebGL: "block"}, true},
		{"桌面 · Windows", Preferences{Platform: "windows:15.0.0:x86_64", Display: "1920x1080@1.25", Cores: 8, Memory: 8}, true},
		{"桌面 · macOS", Preferences{Platform: "macos:15.5.0:arm64", Display: "1512x982@2", Cores: 10, Memory: 8}, true},
		{"桌面 · Linux", Preferences{Platform: "linux:6.8.0:x86_64", Display: "1920x1080@1", Cores: 8, Memory: 8}, true},
		{"触控 · Android", Preferences{Platform: "android:15.0.0:arm64", Display: "412x915@2.625", Cores: 8, Memory: 8}, true},
		{"触控 · iOS", Preferences{Platform: "ios:18.2:arm64", Display: "393x852@3", Cores: 6, Memory: 8}, true},
	}
}

// A shared template must not carry position data or opt another account into
// network access. Keep custom geolocation private by blocking it on export.
func (p Preferences) shareable() Preferences {
	p.FollowExit = false
	if p.Geolocation == "custom" {
		p.Geolocation = "block"
		p.Latitude, p.Longitude, p.Accuracy = 0, 0, 0
	}
	return p
}

type templateDocument struct {
	Format      string       `json:"format"`
	Preferences *Preferences `json:"preferences"`
}

func (p Preferences) Export() ([]byte, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	safe := p.shareable()
	return json.MarshalIndent(templateDocument{templateFormat, &safe}, "", "  ")
}

func Import(path string) (Preferences, error) {
	data, err := state.Read(path, maxFileSize)
	if err != nil {
		return Preferences{}, err
	}
	var doc templateDocument
	if decode(data, &doc) != nil || doc.Format != templateFormat || doc.Preferences == nil {
		return Preferences{}, errors.New("请导入图来导出的 Chromium 指纹配置文件")
	}
	p := *doc.Preferences
	if p != p.shareable() {
		return Preferences{}, errors.New("不能从模板导入定位坐标或自动联网授权")
	}
	return p, p.Validate()
}

func validTemplateName(name string) bool {
	return strings.TrimSpace(name) != "" && utf8.RuneCountInString(name) <= 40 && strings.IndexFunc(name, unicode.IsControl) < 0
}

func Templates(root string) ([]Template, error) {
	list := builtIns()
	if root == "" {
		return list, nil
	}
	data, err := state.Read(filepath.Join(root, templateFile), 256<<10)
	if errors.Is(err, os.ErrNotExist) {
		return list, nil
	}
	if err != nil {
		return list, err
	}
	var custom []Template
	if decode(data, &custom) != nil || len(custom) > maxTemplates {
		return list, errors.New("本机指纹模板文件无效")
	}
	for _, item := range custom {
		if !validTemplateName(item.Name) || item.BuiltIn || item.Preferences != item.Preferences.shareable() || item.Preferences.Validate() != nil ||
			slices.ContainsFunc(list, func(t Template) bool { return t.Name == item.Name }) {
			return builtIns(), errors.New("本机指纹模板内容无效")
		}
		list = append(list, item)
	}
	return list, nil
}

// Mutations read the newest library under a separate lock shared by app
// instances. Name collisions never overwrite an existing template.
func changeTemplates(ctx context.Context, root, name string, p *Preferences) ([]Template, error) {
	name = strings.TrimSpace(name)
	if !validTemplateName(name) {
		return nil, errors.New("请填写 1 至 40 个字符的模板名称")
	}
	if root == "" {
		return nil, errors.New("没有应用数据目录")
	}
	unlock, err := state.Lock(ctx, filepath.Join(root, templateFile+".lock"), nil)
	if err != nil {
		return nil, err
	}
	defer unlock()
	list, err := Templates(root)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(list, func(t Template) bool { return t.Name == name })
	n := len(builtIns())
	if p == nil {
		if idx < n {
			return nil, errors.New("找不到可删除的自定义模板")
		}
		list = slices.Delete(list, idx, idx+1)
	} else {
		if idx >= 0 {
			return nil, errors.New("模板名称已存在")
		}
		if len(list)-n >= maxTemplates {
			return nil, errors.New("最多保存 50 个自定义模板")
		}
		if err := p.Validate(); err != nil {
			return nil, err
		}
		list = append(list, Template{Name: name, Preferences: p.shareable()})
	}
	data, err := json.Marshal(list[n:])
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return list, state.Write(filepath.Join(root, templateFile), data)
}

func SaveTemplate(ctx context.Context, root, name string, p Preferences) ([]Template, error) {
	return changeTemplates(ctx, root, name, &p)
}

func DeleteTemplate(ctx context.Context, root, name string) ([]Template, error) {
	return changeTemplates(ctx, root, name, nil)
}

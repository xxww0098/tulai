package extbundle

import (
	"embed"
	"io/fs"
)

//go:embed refuse.js
//go:embed doubao/page.js doubao/raw.js doubao/source_map.js
var packed embed.FS

// RefuseJS 是豆包和千问共用的审核话术。桌面端页面脚本也注入这一份。
func RefuseJS() string {
	body, err := fs.ReadFile(packed, "refuse.js")
	if err != nil {
		return ""
	}
	return string(body)
}

// DoubaoRawJS 同时供扩展和桌面端提取豆包响应中的原图。
func DoubaoRawJS() string {
	body, err := fs.ReadFile(packed, "doubao/raw.js")
	if err != nil {
		return ""
	}
	return string(body)
}

// DoubaoPageJS is shared by the extension and the desktop result boundary.
func DoubaoPageJS() string {
	body, err := fs.ReadFile(packed, "doubao/page.js")
	if err != nil {
		return ""
	}
	return string(body)
}

// DoubaoSourceMapJS matches generated images to this turn's uploaded attachments.
func DoubaoSourceMapJS() string {
	body, err := fs.ReadFile(packed, "doubao/source_map.js")
	if err != nil {
		return ""
	}
	return string(body)
}

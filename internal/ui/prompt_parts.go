package ui

import (
	"encoding/json"
	"fmt"
	"strings"
)

type promptPart struct {
	Enabled bool   `json:"enabled"`
	Value   string `json:"value"`
}

type promptParts struct {
	Subject    promptPart `json:"subject"`
	Background promptPart `json:"background"`
	Style      promptPart `json:"style"`
	Light      promptPart `json:"light"`
	Layout     promptPart `json:"layout"`
	Text       promptPart `json:"text"`
	Other      promptPart `json:"other"`
}

type promptPartRow struct {
	name string
	part *promptPart
}

func defaultPromptParts() promptParts {
	return promptParts{
		Subject:    promptPart{Value: "主体突出，关键特征清晰可辨"},
		Background: promptPart{Value: "纯白背景"},
		Style:      promptPart{Value: "写实摄影"},
		Light:      promptPart{Value: "光线柔和均匀"},
		Layout:     promptPart{Value: "主体居中，完整展示"},
		Text:       promptPart{Value: "不新增文字、标志或水印"},
	}
}

func (p *promptParts) rows() []promptPartRow {
	return []promptPartRow{
		{"主体", &p.Subject}, {"背景", &p.Background}, {"风格", &p.Style},
		{"光线", &p.Light}, {"构图", &p.Layout}, {"文字", &p.Text}, {"其他", &p.Other},
	}
}

func (p *promptParts) validate() error {
	for _, row := range p.rows() {
		if row.part.Enabled && strings.TrimSpace(row.part.Value) == "" {
			return fmt.Errorf("请填写已勾选的%s参数", row.name)
		}
	}
	return nil
}

func (p *promptParts) text() string {
	var lines []string
	for _, row := range p.rows() {
		if value := strings.TrimSpace(row.part.Value); row.part.Enabled && value != "" {
			lines = append(lines, row.name+"："+value)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n")
}

func (a *App) loadPromptParts() {
	a.structuredGen, a.structuredWash = defaultPromptParts(), defaultPromptParts()
	if a.store != nil {
		for _, item := range []struct {
			key string
			dst *promptParts
		}{{"structured_prompt_gen", &a.structuredGen}, {"structured_prompt_wash", &a.structuredWash}} {
			if raw := a.store.Get(item.key); raw != "" {
				candidate := defaultPromptParts()
				if json.Unmarshal([]byte(raw), &candidate) == nil {
					*item.dst = candidate
				}
			}
		}
	}
	a.structuredReady = true
}

func (a *App) savePromptParts() {
	if a.store == nil {
		return
	}
	if !a.structuredReady {
		a.loadPromptParts()
	}
	for _, item := range []struct {
		key string
		src promptParts
	}{{"structured_prompt_gen", a.structuredGen}, {"structured_prompt_wash", a.structuredWash}} {
		if raw, err := json.Marshal(item.src); err == nil {
			a.store.Set(item.key, string(raw))
		}
	}
}

func (a *App) currentPromptParts() *promptParts {
	if !a.structuredReady {
		a.loadPromptParts()
	}
	if a.statePage == pageWash {
		return &a.structuredWash
	}
	return &a.structuredGen
}

func (a *App) promptPartsForPage(page int) *promptParts {
	if !a.structuredReady {
		a.loadPromptParts()
	}
	if page == pageWash {
		return &a.structuredWash
	}
	return &a.structuredGen
}

func (a *App) buildPromptPartsState() PromptPartsStateDTO {
	parts := a.currentPromptParts()
	rows := parts.rows()
	items := make([]PromptPartItemDTO, 0, len(rows))
	keys := []string{"subject", "background", "style", "light", "layout", "text", "other"}
	for i, r := range rows {
		items = append(items, PromptPartItemDTO{
			Key:     keys[i],
			Name:    r.name,
			Enabled: r.part.Enabled,
			Value:   r.part.Value,
		})
	}
	return PromptPartsStateDTO{
		Open:  a.structuredOpen,
		Page:  a.statePage,
		Items: items,
	}
}

func (a *App) setPromptPart(key string, enabled bool, value string) {
	parts := a.currentPromptParts()
	switch key {
	case "subject":
		parts.Subject = promptPart{Enabled: enabled, Value: value}
	case "background":
		parts.Background = promptPart{Enabled: enabled, Value: value}
	case "style":
		parts.Style = promptPart{Enabled: enabled, Value: value}
	case "light":
		parts.Light = promptPart{Enabled: enabled, Value: value}
	case "layout":
		parts.Layout = promptPart{Enabled: enabled, Value: value}
	case "text":
		parts.Text = promptPart{Enabled: enabled, Value: value}
	case "other":
		parts.Other = promptPart{Enabled: enabled, Value: value}
	}
	a.savePromptParts()
	a.emit("workbench")
}

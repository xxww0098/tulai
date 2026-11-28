// Package provider defines the single source of truth for supported AI image
// generation providers, including canonical IDs, display names, URLs, setting
// keys, DTO field names, and capabilities.
package provider

import (
	"net/url"
	"slices"
	"strings"
)

// ID identifies a supported provider in canonical snake_case form.
type ID string

const (
	Doubao   ID = "doubao"
	Qianwen  ID = "qianwen"
	QwenIntl ID = "qwen_intl"
	Gemini   ID = "gemini"
	Jimeng   ID = "jimeng"
)

// Canonical display/storage names for supported providers.
const (
	NameDoubao   = "豆包"
	NameQianwen  = "千问"
	NameQwenIntl = "千问国际"
	NameGemini   = "Gemini"
	NameJimeng   = "即梦"
)

// Spec describes all static metadata and configuration keys for one provider.
type Spec struct {
	ID                       ID
	Name                     string
	Aliases                  []string
	HomeURL                  string
	HostSuffixes             []string
	RegionBanMarkers         []string
	DefaultDailyCap          int
	DailyCapSettingKey       string
	ConcurrencySettingKey    string
	ConcurrencyMaxSettingKey string
	ConcurrencyAutoField     string
	ConcurrencyMaxField      string
	DailyCapField            string
	OutputCapsSettingKey     string
	OutputPrefPrefix         string
	WorkspaceKeySuffix       string
	SessionPagePrefix        string
	QuotaTracked             bool
	SupportsWatermarkRemoval bool
}

var registry = []Spec{
	{
		ID:                       Doubao,
		Name:                     NameDoubao,
		Aliases:                  []string{"doubao"},
		HomeURL:                  "https://www.doubao.com/chat/",
		HostSuffixes:             []string{"doubao.com"},
		RegionBanMarkers:         []string{"/security/doubao-region-ban"},
		DefaultDailyCap:          0,
		DailyCapSettingKey:       "daily_cap",
		ConcurrencySettingKey:    "concurrency",
		ConcurrencyMaxSettingKey: "concurrency_max",
		ConcurrencyAutoField:     "concurrencyAutoDoubao",
		ConcurrencyMaxField:      "concurrencyMaxDoubao",
		DailyCapField:            "dailyCapDoubao",
		OutputCapsSettingKey:     "output_caps_doubao",
		OutputPrefPrefix:         "doubao_output_",
		WorkspaceKeySuffix:       "",
		SessionPagePrefix:        "",
		QuotaTracked:             true,
		SupportsWatermarkRemoval: true,
	},
	{
		ID:                       Qianwen,
		Name:                     NameQianwen,
		Aliases:                  []string{"qianwen"},
		HomeURL:                  "https://www.qianwen.com/",
		HostSuffixes:             []string{"qianwen.com", "tongyi.com"},
		RegionBanMarkers:         []string{"qianwen-region-ban", "tongyi-region-ban"},
		DefaultDailyCap:          100,
		DailyCapSettingKey:       "daily_cap_qianwen",
		ConcurrencySettingKey:    "concurrency_qianwen",
		ConcurrencyMaxSettingKey: "concurrency_max_qianwen",
		ConcurrencyAutoField:     "concurrencyAutoQianwen",
		ConcurrencyMaxField:      "concurrencyMaxQianwen",
		DailyCapField:            "dailyCapQianwen",
		OutputCapsSettingKey:     "output_caps_qianwen",
		OutputPrefPrefix:         "qianwen_output_",
		WorkspaceKeySuffix:       "qianwen",
		SessionPagePrefix:        "qianwen:",
		QuotaTracked:             true,
		SupportsWatermarkRemoval: true,
	},
	{
		ID:                       QwenIntl,
		Name:                     NameQwenIntl,
		Aliases:                  []string{"qwen_intl", "qwen-intl"},
		HomeURL:                  "https://chat.qwen.ai/",
		HostSuffixes:             []string{"qwen.ai"},
		RegionBanMarkers:         []string{"qwen-region-ban"},
		DefaultDailyCap:          100,
		DailyCapSettingKey:       "daily_cap_qwen_intl",
		ConcurrencySettingKey:    "concurrency_qwen_intl",
		ConcurrencyMaxSettingKey: "concurrency_max_qwen_intl",
		ConcurrencyAutoField:     "concurrencyAutoQwenIntl",
		ConcurrencyMaxField:      "concurrencyMaxQwenIntl",
		DailyCapField:            "dailyCapQwenIntl",
		OutputCapsSettingKey:     "output_caps_qwen_intl",
		OutputPrefPrefix:         "qwen_intl_output_",
		WorkspaceKeySuffix:       "qwen_intl",
		SessionPagePrefix:        "qwen_intl:",
		QuotaTracked:             false,
		SupportsWatermarkRemoval: true,
	},
	{
		ID:                       Gemini,
		Name:                     NameGemini,
		Aliases:                  []string{"gemini"},
		HomeURL:                  "https://gemini.google.com/app",
		HostSuffixes:             []string{"gemini.google.com"},
		RegionBanMarkers:         []string{"gemini-region-ban", "gemini.google.com/unsupported"},
		DefaultDailyCap:          100,
		DailyCapSettingKey:       "daily_cap_gemini",
		ConcurrencySettingKey:    "concurrency_gemini",
		ConcurrencyMaxSettingKey: "concurrency_max_gemini",
		ConcurrencyAutoField:     "concurrencyAutoGemini",
		ConcurrencyMaxField:      "concurrencyMaxGemini",
		DailyCapField:            "dailyCapGemini",
		OutputCapsSettingKey:     "output_caps_gemini",
		OutputPrefPrefix:         "gemini_output_",
		WorkspaceKeySuffix:       "gemini",
		SessionPagePrefix:        "gemini:",
		QuotaTracked:             true,
		SupportsWatermarkRemoval: false,
	},
	{
		ID:                       Jimeng,
		Name:                     NameJimeng,
		Aliases:                  []string{"jimeng"},
		HomeURL:                  "https://jimeng.jianying.com/ai-tool/generate/?type=image",
		HostSuffixes:             []string{"jimeng.jianying.com"},
		RegionBanMarkers:         []string{"jimeng-region-ban"},
		DefaultDailyCap:          100,
		DailyCapSettingKey:       "daily_cap_jimeng",
		ConcurrencySettingKey:    "concurrency_jimeng",
		ConcurrencyMaxSettingKey: "concurrency_max_jimeng",
		ConcurrencyAutoField:     "concurrencyAutoJimeng",
		ConcurrencyMaxField:      "concurrencyMaxJimeng",
		DailyCapField:            "dailyCapJimeng",
		OutputCapsSettingKey:     "output_caps_jimeng",
		OutputPrefPrefix:         "jimeng_output_",
		WorkspaceKeySuffix:       "jimeng",
		SessionPagePrefix:        "jimeng:",
		QuotaTracked:             true,
		SupportsWatermarkRemoval: true,
	},
}

func cloneSpec(s Spec) Spec {
	s.Aliases = slices.Clone(s.Aliases)
	s.HostSuffixes = slices.Clone(s.HostSuffixes)
	s.RegionBanMarkers = slices.Clone(s.RegionBanMarkers)
	return s
}

// All returns all supported providers in canonical UI/navigation order.
func All() []Spec {
	out := make([]Spec, len(registry))
	for i, s := range registry {
		out[i] = cloneSpec(s)
	}
	return out
}

// Names returns all canonical provider display names in canonical order.
func Names() []string {
	out := make([]string, len(registry))
	for i, s := range registry {
		out[i] = s.Name
	}
	return out
}

// ByID looks up a provider by its canonical snake_case ID.
func ByID(id ID) (Spec, bool) {
	for _, s := range registry {
		if s.ID == id {
			return cloneSpec(s), true
		}
	}
	return Spec{}, false
}

// MustByID returns the provider spec for a built-in ID or panics if unknown.
func MustByID(id ID) Spec {
	spec, ok := ByID(id)
	if !ok {
		panic("unknown provider ID: " + string(id))
	}
	return spec
}

// ByName looks up a provider by its canonical display name (trimmed).
func ByName(name string) (Spec, bool) {
	trimmed := strings.TrimSpace(name)
	for _, s := range registry {
		if s.Name == trimmed {
			return cloneSpec(s), true
		}
	}
	return Spec{}, false
}

// Lookup resolves a provider by ID, canonical name, or alias (case-insensitive).
func Lookup(raw string) (Spec, bool) {
	key := strings.ToLower(strings.TrimSpace(raw))
	if key == "" {
		return Spec{}, false
	}
	for _, s := range registry {
		if strings.ToLower(string(s.ID)) == key || strings.ToLower(s.Name) == key {
			return cloneSpec(s), true
		}
		for _, alias := range s.Aliases {
			if strings.ToLower(alias) == key {
				return cloneSpec(s), true
			}
		}
	}
	return Spec{}, false
}

// CanonicalName resolves any recognized ID, name, or alias to its canonical display name.
func CanonicalName(raw string) (string, bool) {
	spec, ok := Lookup(raw)
	if !ok {
		return "", false
	}
	return spec.Name, true
}

// MatchesHost reports whether host belongs to this provider's known domains.
func (s Spec) MatchesHost(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if h == "" {
		return false
	}
	for _, suffix := range s.HostSuffixes {
		if h == suffix || strings.HasSuffix(h, "."+suffix) {
			return true
		}
	}
	return false
}

// ByHost resolves a provider from a hostname.
func ByHost(host string) (Spec, bool) {
	for _, s := range registry {
		if s.MatchesHost(host) {
			return cloneSpec(s), true
		}
	}
	return Spec{}, false
}

// ByURL resolves a provider from an HTTP/HTTPS URL's hostname.
func ByURL(rawURL string) (Spec, bool) {
	raw := strings.TrimSpace(rawURL)
	if raw == "" {
		return Spec{}, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return Spec{}, false
	}
	return ByHost(u.Hostname())
}

// IsRegionBlockedURL reports whether rawURL matches any provider's region-ban marker.
func IsRegionBlockedURL(rawURL string) bool {
	u := strings.ToLower(strings.TrimSpace(rawURL))
	if u == "" {
		return false
	}
	for _, s := range registry {
		for _, marker := range s.RegionBanMarkers {
			if strings.Contains(u, marker) {
				return true
			}
		}
	}
	return false
}

// SettingKind identifies which per-provider setting an IPC setting field targets.
type SettingKind string

const (
	SettingConcurrencyAuto SettingKind = "concurrency_auto"
	SettingConcurrencyMax  SettingKind = "concurrency_max"
	SettingDailyCap        SettingKind = "daily_cap"
)

// SettingField represents a parsed provider-scoped settings field.
type SettingField struct {
	Provider Spec
	Kind     SettingKind
}

// ParseSettingField resolves a SettingsService field name (including legacy
// Doubao aliases concurrencyAuto / concurrencyMax) to its provider and setting kind.
func ParseSettingField(field string) (SettingField, bool) {
	switch field {
	case "concurrencyAuto":
		return SettingField{Provider: MustByID(Doubao), Kind: SettingConcurrencyAuto}, true
	case "concurrencyMax":
		return SettingField{Provider: MustByID(Doubao), Kind: SettingConcurrencyMax}, true
	}
	for _, s := range registry {
		switch field {
		case s.ConcurrencyAutoField:
			return SettingField{Provider: cloneSpec(s), Kind: SettingConcurrencyAuto}, true
		case s.ConcurrencyMaxField:
			return SettingField{Provider: cloneSpec(s), Kind: SettingConcurrencyMax}, true
		case s.DailyCapField:
			return SettingField{Provider: cloneSpec(s), Kind: SettingDailyCap}, true
		}
	}
	return SettingField{}, false
}

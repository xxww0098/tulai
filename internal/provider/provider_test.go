package provider

import (
	"slices"
	"testing"
)

func TestAllOrderAndMetadataUniqueness(t *testing.T) {
	all := All()
	wantIDs := []ID{Doubao, Qianwen, QwenIntl, Gemini, Jimeng}
	wantNames := []string{NameDoubao, NameQianwen, NameQwenIntl, NameGemini, NameJimeng}
	if len(all) != len(wantIDs) {
		t.Fatalf("All() len = %d, want %d", len(all), len(wantIDs))
	}
	seenIDs := map[ID]bool{}
	seenNames := map[string]bool{}
	seenCapKeys := map[string]bool{}
	seenOutKeys := map[string]bool{}

	for i, s := range all {
		if s.ID != wantIDs[i] || s.Name != wantNames[i] {
			t.Fatalf("All()[%d] = (%s, %s), want (%s, %s)", i, s.ID, s.Name, wantIDs[i], wantNames[i])
		}
		if s.HomeURL == "" {
			t.Fatalf("provider %s missing HomeURL", s.ID)
		}
		if seenIDs[s.ID] || seenNames[s.Name] || seenCapKeys[s.DailyCapSettingKey()] || seenOutKeys[s.OutputCapsSettingKey()] {
			t.Fatalf("duplicate metadata in provider %+v", s)
		}
		seenIDs[s.ID] = true
		seenNames[s.Name] = true
		seenCapKeys[s.DailyCapSettingKey()] = true
		seenOutKeys[s.OutputCapsSettingKey()] = true
	}
	if !slices.Equal(Names(), wantNames) {
		t.Fatalf("Names() = %v, want %v", Names(), wantNames)
	}

	// Mutating returned slice/spec must not corrupt registry.
	all[0].Name = "mutated"
	all[0].Aliases[0] = "mutated"
	fresh, ok := ByID(Doubao)
	if !ok || fresh.Name != NameDoubao || slices.Contains(fresh.Aliases, "mutated") {
		t.Fatalf("registry mutated through All(): %+v", fresh)
	}
}

func TestExactSQLiteAndCapabilityContract(t *testing.T) {
	cases := []struct {
		id              ID
		capKey          string
		concKey         string
		concMaxKey      string
		defaultCap      int
		outCapsKey      string
		outPrefPrefix   string
		wsSuffix        string
		sessPrefix      string
		quotaTracked    bool
		watermarkRemove bool
	}{
		{Doubao, "daily_cap_doubao", "concurrency_doubao", "concurrency_max_doubao", 0, "output_caps_doubao", "doubao_output_", "doubao", "doubao:", true, true},
		{Qianwen, "daily_cap_qianwen", "concurrency_qianwen", "concurrency_max_qianwen", 100, "output_caps_qianwen", "qianwen_output_", "qianwen", "qianwen:", true, true},
		{QwenIntl, "daily_cap_qwen_intl", "concurrency_qwen_intl", "concurrency_max_qwen_intl", 100, "output_caps_qwen_intl", "qwen_intl_output_", "qwen_intl", "qwen_intl:", false, true},
		{Gemini, "daily_cap_gemini", "concurrency_gemini", "concurrency_max_gemini", 100, "output_caps_gemini", "gemini_output_", "gemini", "gemini:", true, false},
		{Jimeng, "daily_cap_jimeng", "concurrency_jimeng", "concurrency_max_jimeng", 100, "output_caps_jimeng", "jimeng_output_", "jimeng", "jimeng:", true, true},
	}
	for _, tc := range cases {
		s, ok := ByID(tc.id)
		if !ok {
			t.Fatalf("ByID(%s) not found", tc.id)
		}
		if s.DailyCapSettingKey() != tc.capKey || s.ConcurrencySettingKey() != tc.concKey ||
			s.ConcurrencyMaxSettingKey() != tc.concMaxKey || s.DefaultDailyCap != tc.defaultCap ||
			s.OutputCapsSettingKey() != tc.outCapsKey || s.OutputPrefPrefix() != tc.outPrefPrefix ||
			s.WorkspaceKeySuffix() != tc.wsSuffix || s.SessionPagePrefix() != tc.sessPrefix ||
			s.QuotaTracked != tc.quotaTracked || s.SupportsWatermarkRemoval != tc.watermarkRemove {
			t.Fatalf("%s spec mismatch: %+v", tc.id, s)
		}
	}
}

func TestLookupByNameAndCanonicalName(t *testing.T) {
	cases := []struct {
		raw      string
		wantID   ID
		wantName string
		ok       bool
	}{
		{"豆包", Doubao, NameDoubao, true},
		{" doubao ", Doubao, NameDoubao, true},
		{"DOUBAO", Doubao, NameDoubao, true},
		{"千问", Qianwen, NameQianwen, true},
		{"qianwen", Qianwen, NameQianwen, true},
		{"千问国际", QwenIntl, NameQwenIntl, true},
		{"qwen_intl", QwenIntl, NameQwenIntl, true},
		{"qwen-intl", QwenIntl, NameQwenIntl, true},
		{"Gemini", Gemini, NameGemini, true},
		{"gemini", Gemini, NameGemini, true},
		{"即梦", Jimeng, NameJimeng, true},
		{"jimeng", Jimeng, NameJimeng, true},
		{"", "", "", false},
		{"chatgpt", "", "", false},
	}
	for _, tc := range cases {
		spec, ok := Lookup(tc.raw)
		if ok != tc.ok {
			t.Fatalf("Lookup(%q) ok = %v, want %v", tc.raw, ok, tc.ok)
		}
		if ok && (spec.ID != tc.wantID || spec.Name != tc.wantName) {
			t.Fatalf("Lookup(%q) = (%s, %s), want (%s, %s)", tc.raw, spec.ID, spec.Name, tc.wantID, tc.wantName)
		}
		name, nameOK := CanonicalName(tc.raw)
		if nameOK != tc.ok || name != tc.wantName {
			t.Fatalf("CanonicalName(%q) = (%q, %v), want (%q, %v)", tc.raw, name, nameOK, tc.wantName, tc.ok)
		}
	}

	if s, ok := ByName(" 千问国际 "); !ok || s.ID != QwenIntl {
		t.Fatalf("ByName trimmed failed: %+v ok=%v", s, ok)
	}
	if _, ok := ByName("doubao"); ok {
		t.Fatal("ByName should only match canonical display name, not alias")
	}
}

func TestHostURLAndRegionBlockedHelpers(t *testing.T) {
	urlCases := []struct {
		raw    string
		wantID ID
		ok     bool
	}{
		{"https://www.doubao.com/chat/", Doubao, true},
		{"https://login.doubao.com/", Doubao, true},
		{"https://www.qianwen.com/", Qianwen, true},
		{"https://www.tongyi.com/?ch=1", Qianwen, true},
		{"https://chat.qwen.ai/c/abc", QwenIntl, true},
		{"https://gemini.google.com/app", Gemini, true},
		{"https://jimeng.jianying.com/ai-tool/generate/?type=image", Jimeng, true},
		{"https://accounts.google.com/ServiceLogin", "", false},
		{"https://not-qianwen.com/", "", false},
		{"about:blank", "", false},
	}
	for _, tc := range urlCases {
		spec, ok := ByURL(tc.raw)
		if ok != tc.ok || (ok && spec.ID != tc.wantID) {
			t.Fatalf("ByURL(%q) = (%s, %v), want (%s, %v)", tc.raw, spec.ID, ok, tc.wantID, tc.ok)
		}
	}

	if !IsRegionBlockedURL("https://www.doubao.com/security/doubao-region-ban") ||
		!IsRegionBlockedURL("https://gemini.google.com/unsupported") ||
		!IsRegionBlockedURL("https://chat.qwen.ai/security/qwen-region-ban") ||
		IsRegionBlockedURL("https://www.doubao.com/chat/") {
		t.Fatal("IsRegionBlockedURL mismatch")
	}
}

func TestParseSettingKind(t *testing.T) {
	cases := []struct {
		field string
		kind  SettingKind
		ok    bool
	}{
		{"concurrencyAuto", SettingConcurrencyAuto, true},
		{"concurrencyMax", SettingConcurrencyMax, true},
		{"dailyCap", SettingDailyCap, true},
		{"concurrencyAutoDoubao", "", false},
		{"dailyCapJimeng", "", false},
		{"outputPath", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		got, ok := ParseSettingKind(tc.field)
		if ok != tc.ok || got != tc.kind {
			t.Fatalf("ParseSettingKind(%q) = (%s, %v), want (%s, %v)", tc.field, got, ok, tc.kind, tc.ok)
		}
	}
}

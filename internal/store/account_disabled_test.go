package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestAccountDisabledPersistsWithoutChangingHealth(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.AddBrowser("豆包", "主力", "/data/primary")
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.AddBrowser("豆包", "备用", "/data/other")
	if err != nil {
		t.Fatal(err)
	}
	s.UpdateBrowser(b.ID, true, true)
	// 冷却还没到期：这次要验证的是禁用只改 disabled，重启后冷却照旧留着。
	until := time.Now().Add(time.Hour).Unix()
	s.UpdateBrowserHealth(b.ID, HealthCooling, until, "等待恢复")
	if err := s.SetBrowserDisabled(b.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got := browser(t, s, b.ID)
	if !got.Disabled || !got.IsLoggedIn || got.Health != HealthCooling || got.CoolUntil != until || got.LastError != "等待恢复" {
		t.Fatalf("保存后账号状态变化: %+v", got)
	}
	if browser(t, s, other.ID).Disabled {
		t.Fatal("其他账号受到影响")
	}
	if err := s.SetBrowserDisabled(b.ID, false); err != nil || browser(t, s, b.ID).Disabled {
		t.Fatalf("重新启用失败: %v", err)
	}
	if err := s.SetBrowserDisabled(9999, true); err == nil {
		t.Fatal("不存在的账号应返回错误")
	}
}

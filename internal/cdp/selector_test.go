package cdp

import (
	"strings"
	"testing"
	"time"

	"github.com/xxww0098/tulai/internal/logging"
)

func TestFingerprintSelectorCommandLog(t *testing.T) {
	s := newFixtureSession(t, "about:blank")
	if _, err := s.Evaluate(`document.body.innerHTML = '<textarea id="box"></textarea><button disabled>提交</button><button id="send">发送</button>'`); err != nil {
		t.Fatal(err)
	}
	start := len(logging.Log.Entries())
	if err := s.WaitForSelector("xpath=//textarea[@id='box']", 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitForSelector("//textarea", 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := s.WaitForSelector("xpath=//missing", 300*time.Millisecond); err == nil {
		t.Fatal("missing XPath succeeded")
	}
	if err := s.InsertText("#box", "不得记录的提示词"); err != nil {
		t.Fatal(err)
	}
	if err := s.Click("button[disabled]"); err == nil {
		t.Fatal("disabled click succeeded")
	}
	if err := s.Click("#missing"); err == nil {
		t.Fatal("missing click succeeded")
	}
	if err := s.Click("#send"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Evaluate(`document.body.insertAdjacentHTML('beforeend', '<div style="position:fixed;inset:0">私密弹窗</div>')`); err != nil {
		t.Fatal(err)
	}
	if err := s.Click("#send"); err == nil {
		t.Fatal("covered click succeeded")
	}
	rows := logging.Filter(logging.Log.Entries()[start:], logging.View{Level: logging.Debug, Query: "[选择器]"})
	want := []struct{ selector, status string }{
		{"XPath xpath=//textarea[@id='box']", "成功"}, {"XPath //textarea", "成功"}, {"XPath xpath=//missing", "超时"},
		{"CSS #box", "成功"}, {"CSS button[disabled] · 已禁用", "失败"}, {"CSS #missing · 未找到目标", "失败"},
		{"CSS #send", "成功"}, {"CSS #send · 点击位置被遮挡或无法命中", "失败"},
	}
	if len(rows) != len(want) {
		t.Fatalf("selector logs = %+v", rows)
	}
	for i, tc := range want {
		if !strings.Contains(rows[i].Detail, tc.selector) || !strings.Contains(rows[i].Text, tc.status) {
			t.Errorf("selector result = %+v, want %+v", rows[i], tc)
		}
	}
	if text := logging.ExportText(rows); strings.Contains(text, "不得记录的提示词") || strings.Contains(text, "私密弹窗") {
		t.Fatal("selector logs included input or page contents")
	}
}

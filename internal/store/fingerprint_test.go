package store

import (
	"path/filepath"
	"testing"
)

func TestManagedChromiumAccountAndProxy(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	var columns int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('browsers') WHERE name = 'browser_engine'").Scan(&columns); err != nil || columns != 0 {
		t.Fatalf("per-account engine column count=%d, err=%v", columns, err)
	}

	root := t.TempDir()
	fpDir := filepath.Join(root, "Fingerprint", "account-fp")
	fp, err := s.AddBrowser("千问", "主力账号", fpDir)
	if err != nil {
		t.Fatal(err)
	}
	if fp.UserDataDir != fpDir {
		t.Fatalf("unexpected managed browser: %+v", fp)
	}
	if _, err := s.AddBrowser("未知平台", "bad", fpDir); err == nil {
		t.Fatal("unsupported account platform accepted")
	}

	if err := s.SetBrowserProxy(fp.ID, "http://user:pass@127.0.0.1:8080"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetBrowserProxy(999, ""); err == nil {
		t.Fatal("unknown account accepted proxy")
	}
	for _, b := range s.Browsers() {
		if b.ID == fp.ID && b.Proxy != "http://user:pass@127.0.0.1:8080" {
			t.Fatalf("proxy not saved: %+v", b)
		}
	}
}

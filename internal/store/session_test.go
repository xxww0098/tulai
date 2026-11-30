package store

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestSessionRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.db")
	kept := filepath.Join(dir, "kept.png")
	if err := os.WriteFile(kept, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	at := time.Now().Unix()
	id, err := s.SaveActive(Session{
		Page: PageGen, Prompts: "窗边的猫\n傍晚的街", Images: "/ref/a.png\n/ref/b.png",
		Progress: 0.5, ProgText: "1 / 2",
	}, []SessionTask{
		{Ord: 1, Prompt: "窗边的猫", Source: "/ref/a.png", Platform: "豆包", AccountID: 7, AccountName: "豆包主力", Status: "成功", Outputs: kept + "\n/out/b.png", At: at},
		{Ord: 2, Prompt: "傍晚的街", Platform: "千问", Status: "失败", Error: "上传失败", At: at},
	})
	if err != nil || id == 0 {
		t.Fatalf("save id=%d err=%v", id, err)
	}
	again, err := s.SaveActive(Session{
		ID: id, Page: PageGen, Prompts: "窗边的猫\n傍晚的街", Images: "/ref/a.png",
		Progress: 1, ProgText: "2 / 2",
	}, []SessionTask{
		{Ord: 1, Prompt: "窗边的猫", Platform: "豆包", AccountID: 7, AccountName: "豆包主力", Status: "成功", Outputs: kept, At: at},
	})
	if err != nil || again != id {
		t.Fatalf("update id=%d (%d) err=%v", again, id, err)
	}
	var active int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE page=? AND active=1`, PageGen).Scan(&active); err != nil || active != 1 {
		t.Fatalf("active gen sessions=%d err=%v", active, err)
	}

	washID, err := s.SaveActive(Session{Page: PageWash, Prompts: "白底", Images: "/wash/a.png"}, []SessionTask{
		{Ord: 1, Prompt: "白底", Source: "/wash/a.png", Platform: "豆包", Status: "等待", At: at},
	})
	if err != nil || washID == 0 {
		t.Fatal(err)
	}

	sess, items, ok, err := s.ActiveSession(PageGen)
	if err != nil || !ok {
		t.Fatalf("active gen ok=%v err=%v", ok, err)
	}
	if sess.ID != id || sess.Prompts != "窗边的猫\n傍晚的街" || sess.Images != "/ref/a.png" || sess.ProgText != "2 / 2" || sess.Progress != 1 {
		t.Fatalf("session %+v", sess)
	}
	if len(items) != 1 || items[0].Outputs != kept || items[0].AccountName != "豆包主力" || items[0].AccountID != 7 || items[0].At != at {
		t.Fatalf("tasks %+v", items)
	}
	if _, _, ok, err := s.ActiveSession(PageWash); err != nil || !ok || washID == 0 {
		t.Fatalf("wash active ok=%v err=%v", ok, err)
	}

	s.Close()
	reopen, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopen.Close()
	loaded, loadedTasks, ok, err := reopen.ActiveSession(PageWash)
	if err != nil || !ok || loaded.ID != washID || loaded.Prompts != "白底" || len(loadedTasks) != 1 || loadedTasks[0].Source != "/wash/a.png" {
		t.Fatalf("reopen %+v tasks=%+v ok=%v err=%v", loaded, loadedTasks, ok, err)
	}
}

func TestSessionSourceProgressRoundTrip(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, err := st.SaveActive(Session{
		Page: PageWash, Images: "/wash/done.png\n/wash/pending.png",
		Sources: []SessionSource{
			{Path: "/wash/done.png", Washed: true, Output: "/out/done_01.png"},
			{Path: "/wash/pending.png"},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sess, _, ok, err := st.ActiveSession(PageWash)
	if err != nil || !ok || sess.ID != id || len(sess.Sources) != 2 {
		t.Fatalf("active wash session=%+v ok=%v err=%v", sess, ok, err)
	}
	if !sess.Sources[0].Washed || sess.Sources[0].Output != "/out/done_01.png" ||
		sess.Sources[1].Washed || sess.Sources[1].Output != "" {
		t.Fatalf("source progress=%+v", sess.Sources)
	}

	loaded, _, err := st.Session(id)
	if err != nil || len(loaded.Sources) != 2 || !loaded.Sources[0].Washed {
		t.Fatalf("session source load=%+v err=%v", loaded.Sources, err)
	}
}

func TestFailedSessionReplacementKeepsActiveSnapshot(t *testing.T) {
	stores := openConcurrentStores(t, 2)
	writer, reader := stores[0], stores[1]
	page := PageWash
	id, err := writer.SaveActive(Session{Page: page, Prompts: "原草稿", Sources: []SessionSource{{Path: "原图", Washed: true, Output: "成图"}}},
		[]SessionTask{{Prompt: "原任务", Status: "需核对", Outputs: "成图"}})
	if err != nil {
		t.Fatal(err)
	}
	before, tasksBefore, err := reader.Session(id)
	if err != nil {
		t.Fatal(err)
	}
	// Source writes are last, after replacing the header, active pointer and task rows.
	if _, err := writer.db.Exec(`CREATE TRIGGER fail_source BEFORE INSERT ON session_sources
		WHEN NEW.path='故障' BEGIN SELECT RAISE(FAIL, 'source write failed'); END`); err != nil {
		t.Fatal(err)
	}
	for _, targetID := range []int64{id, 0} {
		savedID, err := writer.SaveActive(Session{ID: targetID, Page: page, Prompts: "新草稿", Sources: []SessionSource{{Path: "故障"}}},
			[]SessionTask{{Prompt: "新任务"}})
		if err == nil || savedID != 0 {
			t.Fatalf("expected write failure for ID %d, got %d, %v", targetID, savedID, err)
		}
		got, tasks, found, err := reader.ActiveSession(page)
		if err != nil || !found || !reflect.DeepEqual(got, before) || !reflect.DeepEqual(tasks, tasksBefore) {
			t.Fatalf("partial write for ID %d: session=%+v tasks=%+v found=%v err=%v", targetID, got, tasks, found, err)
		}
	}
}

func TestMissingSessionLookupContracts(t *testing.T) {
	s := openConcurrentStores(t, 1)[0]
	if _, items, found, err := s.ActiveSession(PageGen); err != nil || found || items != nil {
		t.Fatalf("empty active page: found=%v tasks=%v err=%v", found, items, err)
	}
	if _, items, err := s.Session(99); err == nil || err.Error() != "任务记录不存在" || items != nil {
		t.Fatalf("missing history ID: tasks=%v err=%v", items, err)
	}
}

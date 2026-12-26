package store

import (
	"fmt"
	"path/filepath"
	"testing"
)

func BenchmarkSaveActiveIncremental1000(b *testing.B) {
	st, err := Open(filepath.Join(b.TempDir(), "bench.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer st.Close()
	const n = 1000
	items := make([]SessionTask, n)
	sources := make([]SessionSource, n)
	for i := range n {
		p := fmt.Sprintf("/tmp/src_%04d.png", i)
		sources[i] = SessionSource{Path: p, Washed: i < 500, Output: fmt.Sprintf("/tmp/out_%04d.png", i)}
		items[i] = SessionTask{
			Ord:         i + 1,
			Prompt:      "保持主体结构与材质纹理一致，重新构图拍摄商业主图",
			Source:      p,
			Platform:    "豆包",
			AccountID:   1,
			AccountName: "豆包-01",
			Status:      "成功",
			Outputs:     fmt.Sprintf("/tmp/out_%04d.png", i),
			At:          1700000000 + int64(i),
			ElapsedMS:   4200,
		}
	}
	id, err := st.SaveActive(Session{Page: PageWash, Prompts: "wash", ProgText: "init", Sources: sources}, items)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		idx := i % n
		items[idx].ElapsedMS = 4200 + int64(i+1)
		sources[idx].Washed = (i % 2) == 0
		if _, err := st.SaveActive(Session{ID: id, Page: PageWash, Prompts: "wash", ProgText: fmt.Sprintf("%d", i), Sources: sources}, items); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSetManySettings(b *testing.B) {
	st, err := Open(filepath.Join(b.TempDir(), "bench_settings.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer st.Close()
	keys := []string{
		"imageedit_options", "imageedit_enabled", "imageedit_expanded",
		"imageedit_outdir", "imageedit_suffix", "imageedit_recipes",
		"imageedit_ratios", "imageedit_sizes", "imageedit_uniform_crop",
	}
	b.Run("Individual", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; b.Loop(); i++ {
			v := fmt.Sprintf("val-%d", i)
			for _, k := range keys {
				st.Set(k, v)
			}
		}
	})
	b.Run("BatchedSetMany", func(b *testing.B) {
		pairs := make(map[string]string, len(keys))
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; b.Loop(); i++ {
			v := fmt.Sprintf("val-%d", i)
			for _, k := range keys {
				pairs[k] = v
			}
			if err := st.SetMany(pairs); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkBrowsersQuery(b *testing.B) {
	st, err := Open(filepath.Join(b.TempDir(), "bench_browsers.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer st.Close()
	for i := range 20 {
		if _, err := st.AddBrowser("豆包", fmt.Sprintf("账号-%02d", i+1), ""); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		rows := st.Browsers()
		if len(rows) != 20 {
			b.Fatalf("len=%d", len(rows))
		}
	}
}

func BenchmarkGetSetting(b *testing.B) {
	st, err := Open(filepath.Join(b.TempDir(), "bench_get.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer st.Close()
	st.Set("bench_key", "bench_val")
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if v := st.Get("bench_key"); v != "bench_val" {
			b.Fatalf("got %q", v)
		}
	}
}

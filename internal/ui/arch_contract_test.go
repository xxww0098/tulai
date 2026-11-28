package ui

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/xxww0098/tulai/internal/browser"
	"github.com/xxww0098/tulai/internal/provider"
	"github.com/xxww0098/tulai/internal/store"
	"github.com/xxww0098/tulai/internal/tasks"
)

func TestArchContractProviderSettingsDispatchAndBrowsersEmit(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "config.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	eng := tasks.NewEngine(st, browser.NewManager(), nil, dir)
	defer eng.Shutdown()

	a := NewApp(st, nil, eng, dir)
	svc := &SettingsService{app: a}
	ctx := context.Background()

	subID, ch := a.subscribeEvents()
	defer a.unsubscribeEvents(subID)

	drain := func() []string {
		var out []string
		for {
			select {
			case topic := <-ch:
				out = append(out, topic)
			default:
				return out
			}
		}
	}

	for _, spec := range provider.All() {
		drain()
		svc.SetSettingField(ctx, spec.ConcurrencyAutoField, "false")
		if topics := drain(); !slices.Contains(topics, "browsers") {
			t.Fatalf("%s did not emit browsers topic: %v", spec.ConcurrencyAutoField, topics)
		}
		if a.concurrencyAutoFor(spec.Name) {
			t.Fatalf("%s failed to set concurrencyAuto=false", spec.Name)
		}

		drain()
		svc.SetSettingField(ctx, spec.ConcurrencyMaxField, "6")
		if topics := drain(); !slices.Contains(topics, "browsers") {
			t.Fatalf("%s did not emit browsers topic: %v", spec.ConcurrencyMaxField, topics)
		}
		if got := a.concurrencyMaxFor(spec.Name); got != 6 {
			t.Fatalf("%s concurrencyMax = %d, want 6", spec.Name, got)
		}

		drain()
		svc.SetSettingField(ctx, spec.DailyCapField, "55")
		if topics := drain(); !slices.Contains(topics, "browsers") {
			t.Fatalf("%s did not emit browsers topic: %v", spec.DailyCapField, topics)
		}
		if got := a.shownDailyCapFor(spec.Name); got != 55 {
			t.Fatalf("%s shownDailyCap = %d, want 55", spec.Name, got)
		}
	}
}

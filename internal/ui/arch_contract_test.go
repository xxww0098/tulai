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
		for _, tc := range []struct {
			field string
			value string
		}{
			{"concurrencyAuto", "false"},
			{"concurrencyMax", "6"},
			{"dailyCap", "55"},
		} {
			drain()
			svc.SetProviderSetting(ctx, string(spec.ID), tc.field, tc.value)
			topics := drain()
			for _, want := range []string{"settings", "workbench", "browsers"} {
				if !slices.Contains(topics, want) {
					t.Fatalf("%s %s did not emit %q topic: %v", spec.ID, tc.field, want, topics)
				}
			}
		}
		if a.concurrencyAutoFor(spec.Name) {
			t.Fatalf("%s failed to set concurrencyAuto=false", spec.Name)
		}
		if got := a.concurrencyMaxFor(spec.Name); got != 6 {
			t.Fatalf("%s concurrencyMax = %d, want 6", spec.Name, got)
		}
		if got := a.shownDailyCapFor(spec.Name); got != 55 {
			t.Fatalf("%s shownDailyCap = %d, want 55", spec.Name, got)
		}
	}

	// Unknown provider IDs and unknown field names must safely no-op without emitting topics.
	drain()
	svc.SetProviderSetting(ctx, "unknown_provider", "dailyCap", "10")
	svc.SetProviderSetting(ctx, string(provider.Doubao), "unknownField", "10")
	if topics := drain(); len(topics) != 0 {
		t.Fatalf("invalid SetProviderSetting calls unexpectedly emitted topics: %v", topics)
	}
}

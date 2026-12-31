package nsapp

import (
	"testing"

	nsgocore "github.com/nsgo-dev/nsgo/core"
)

func TestPluginShortcutStore_ScopesAndPriority(t *testing.T) {
	store := newPluginShortcutStore()
	nav := pluginPageNav("official.infinite-canvas", "canvas")

	var fired []string
	tok := store.openSession(nav, func(actionID, key, scope string) {
		fired = append(fired, scope+":"+actionID+":"+key)
	})

	store.register(tok, "default", 1, true, []pluginShortcutBinding{
		{Key: "mod+z", ActionID: "undo", When: nsgocore.KeyNotEditing},
		{Key: "v", ActionID: "select", When: nsgocore.KeyNotEditing},
	})
	store.register(tok, "draw", 20, false, []pluginShortcutBinding{
		{Key: "mod+z", ActionID: "draw.undo", When: nsgocore.KeyNotEditing},
	})

	entries := store.activeEntriesForNav(nav)
	if len(entries) != 2 {
		t.Fatalf("expected 2 active entries, got %d", len(entries))
	}

	store.enableScope(tok, "draw", true)
	entries = store.activeEntriesForNav(nav)
	if len(entries) != 3 {
		t.Fatalf("expected 3 active entries, got %d", len(entries))
	}
	if entries[0].Scope != "draw" || entries[0].Binding.ActionID != "draw.undo" {
		t.Fatalf("expected highest priority scope 'draw' first, got %+v", entries[0])
	}

	entries[0].Dispatch(entries[0].Binding.ActionID, entries[0].Binding.Key, entries[0].Scope)
	if len(fired) != 1 || fired[0] != "draw:draw.undo:mod+z" {
		t.Fatalf("unexpected dispatch result: %v", fired)
	}

	store.setActiveScopes(tok, []string{"default"})
	entries = store.activeEntriesForNav(nav)
	if len(entries) != 2 || entries[0].Scope != "default" {
		t.Fatalf("expected only 'default' active, got %+v", entries)
	}

	store.clear(tok, "default")
	if len(store.activeEntriesForNav(nav)) != 0 {
		t.Fatalf("expected 0 active entries after clear")
	}

	store.closeSession(tok)
	if len(store.activeEntriesForNav(nav)) != 0 {
		t.Fatalf("expected 0 active entries after closeSession")
	}
}

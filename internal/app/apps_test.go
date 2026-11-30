package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/EcoPasteHub/EcoPaste/internal/database"
	"github.com/EcoPasteHub/EcoPaste/internal/native/macos"
	"github.com/EcoPasteHub/EcoPaste/internal/storage"
)

func testAppRegistry(t *testing.T) (*appRegistry, *database.DB, *storage.AppIconStore) {
	t.Helper()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store := storage.NewAppIconStore(dir)
	icons := newAppIconCache(store)
	icons.load = func(string) []byte { return testPNG(t) }
	registry := newAppRegistry(db, store, icons)
	registry.running = func() []macos.RunningApp { return nil }
	registry.pathForID = func(string) string { return "" }
	return registry, db, store
}

func TestAppRegistryMergesRunningApps(t *testing.T) {
	registry, db, _ := testAppRegistry(t)
	ctx := context.Background()
	if err := db.EnsureApp(ctx, "com.example.zebra", "Zebra", nil); err != nil {
		t.Fatal(err)
	}
	registry.running = func() []macos.RunningApp {
		return []macos.RunningApp{
			{BundleID: "com.example.apple", Name: "apple"},
			{BundleID: "com.example.zebra", Name: "Zebra"},
		}
	}

	apps, err := registry.List(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 2 || apps[0].ID != "com.example.apple" || apps[1].ID != "com.example.zebra" {
		t.Fatalf("apps = %+v", apps)
	}
	for _, app := range apps {
		if app.IconFile == nil {
			t.Errorf("%s has no icon", app.ID)
		}
	}
}

func TestAppRegistrySortsNamesCaseInsensitivelyAndByID(t *testing.T) {
	registry, db, _ := testAppRegistry(t)
	ctx := context.Background()
	for _, app := range []database.App{
		{ID: "com.example.z", Name: "alpha"},
		{ID: "com.example.a", Name: "ALPHA"},
		{ID: "com.example.m", Name: "Beta"},
	} {
		if err := db.EnsureApp(ctx, app.ID, app.Name, nil); err != nil {
			t.Fatal(err)
		}
	}

	apps, err := registry.List(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"com.example.a", "com.example.z", "com.example.m"}
	if len(apps) != len(want) {
		t.Fatalf("apps = %+v", apps)
	}
	for i := range want {
		if apps[i].ID != want[i] {
			t.Errorf("apps[%d].ID = %q, want %q", i, apps[i].ID, want[i])
		}
	}
}

func TestAppRegistryIncludesRequiredApps(t *testing.T) {
	registry, _, _ := testAppRegistry(t)
	ctx := context.Background()
	registry.pathForID = func(id string) string { return "/Applications/" + id + ".app" }
	registry.resolve = func(path string) (macos.RunningApp, error) {
		return macos.RunningApp{BundleID: "com.example.configured", Name: "Configured " + path, Path: path}, nil
	}
	registry.icons.loadPath = func(string) []byte { return testPNG(t) }

	apps, err := registry.List(ctx, []string{"com.example.configured", "com.apple.Passwords"})
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 2 {
		t.Fatalf("apps = %+v", apps)
	}
	byID := map[string]database.App{}
	for _, app := range apps {
		byID[app.ID] = app
	}
	if byID["com.apple.Passwords"].Name != "Configured /Applications/com.apple.Passwords.app" {
		t.Errorf("configured app = %+v", byID["com.example.configured"])
	}
	for _, id := range []string{"com.example.configured", "com.apple.Passwords"} {
		if byID[id].IconFile == nil {
			t.Errorf("%s has no icon", id)
		}
	}
}

func TestAppRegistrySkipsRequiredPathsForResolvedIcons(t *testing.T) {
	registry, db, store := testAppRegistry(t)
	ctx := context.Background()
	icon, err := store.StorePNG(testPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureApp(ctx, "com.example.persisted", "Zebra", &icon); err != nil {
		t.Fatal(err)
	}
	registry.running = func() []macos.RunningApp {
		return []macos.RunningApp{
			{BundleID: "com.example.running", Name: "alpha"},
			{BundleID: "com.example.persisted", Name: "Changed name"},
		}
	}
	pathCalls := 0
	registry.pathForID = func(string) string {
		pathCalls++
		return "/Applications/unused.app"
	}
	apps, err := registry.List(ctx, []string{
		"", "com.example.persisted", "com.example.running",
		"com.example.running", "com.example.persisted",
	})
	if err != nil {
		t.Fatal(err)
	}
	if pathCalls != 0 {
		t.Errorf("bundle path lookups = %d, want 0 for resolved icons", pathCalls)
	}
	if len(apps) != 2 || apps[0].ID != "com.example.running" || apps[0].Name != "alpha" ||
		apps[1].ID != "com.example.persisted" || apps[1].Name != "Zebra" {
		t.Fatalf("listed apps = %+v", apps)
	}
	for _, app := range apps {
		if app.IconFile == nil {
			t.Errorf("%s lost its icon", app.ID)
		}
	}
	persisted, err := db.ListApps(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(persisted) != 1 || persisted[0].ID != "com.example.persisted" || persisted[0].Name != "Zebra" {
		t.Errorf("persisted apps = %+v", persisted)
	}
}

func TestAppRegistryKeepsRequiredPathFallbacks(t *testing.T) {
	registry, db, _ := testAppRegistry(t)
	ctx := context.Background()
	if err := db.EnsureApp(ctx, "com.example.missing", "delta", nil); err != nil {
		t.Fatal(err)
	}
	registry.icons.load = func(string) []byte { return nil }
	pathCalls := map[string]int{}
	registry.pathForID = func(id string) string {
		pathCalls[id]++
		if id == "com.example.unresolved" {
			return ""
		}
		return "/Applications/" + id + ".app"
	}
	resolveCalls := 0
	registry.resolve = func(path string) (macos.RunningApp, error) {
		resolveCalls++
		return macos.RunningApp{Name: "Beta", Path: path}, nil
	}
	registry.icons.loadPath = func(string) []byte { return testPNG(t) }
	apps, err := registry.List(ctx, []string{
		"com.example.missing", "com.example.new", "com.example.unresolved",
		"com.example.missing", "com.example.new", "com.example.unresolved",
	})
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]int{
		"com.example.missing": 2, "com.example.new": 1, "com.example.unresolved": 2,
	} {
		if pathCalls[id] != want {
			t.Errorf("bundle path lookups for %s = %d, want %d", id, pathCalls[id], want)
		}
	}
	if resolveCalls != 1 {
		t.Errorf("metadata lookups = %d, want 1 for the new app", resolveCalls)
	}
	if len(apps) != 3 || apps[0].ID != "com.example.new" || apps[0].Name != "Beta" ||
		apps[1].ID != "com.example.unresolved" || apps[1].Name != "com.example.unresolved" ||
		apps[2].ID != "com.example.missing" || apps[2].Name != "delta" {
		t.Fatalf("listed apps = %+v", apps)
	}
	if apps[0].IconFile == nil || apps[1].IconFile != nil || apps[2].IconFile != nil {
		t.Errorf("required app icons = %+v", apps)
	}
	persisted, err := db.ListApps(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(persisted) != 1 || persisted[0].ID != "com.example.missing" || persisted[0].IconFile != nil {
		t.Errorf("persisted apps = %+v", persisted)
	}
}

func TestAppRegistryAddRefreshesWithoutDuplicates(t *testing.T) {
	registry, db, store := testAppRegistry(t)
	ctx := context.Background()
	registry.resolve = func(path string) (macos.RunningApp, error) {
		return macos.RunningApp{BundleID: "com.example.editor", Name: path, Path: path}, nil
	}
	registry.iconFromPath = func(string) []byte { return testPNG(t) }

	first, err := registry.Add(ctx, "First")
	if err != nil {
		t.Fatal(err)
	}
	second, err := registry.Add(ctx, "Renamed")
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID || second.Name != "Renamed" {
		t.Errorf("first = %+v, second = %+v", first, second)
	}
	apps, err := db.ListApps(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(apps) != 1 {
		t.Fatalf("apps = %+v", apps)
	}
	if second.IconFile == nil || !store.Exists(*second.IconFile) {
		t.Errorf("icon = %v", second.IconFile)
	}
}

func TestAppRegistryDeletePrunesUnusedIcon(t *testing.T) {
	registry, db, store := testAppRegistry(t)
	ctx := context.Background()
	keptIcon, err := store.StorePNG(testPNGBytes(t, 16, 16, 20))
	if err != nil {
		t.Fatal(err)
	}
	removedIcon, err := store.StorePNG(testPNGBytes(t, 16, 16, 80))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureApp(ctx, "com.example.kept", "Kept", &keptIcon); err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureApp(ctx, "com.example.removed", "Removed", &removedIcon); err != nil {
		t.Fatal(err)
	}
	source := "com.example.kept"
	item := &database.Item{Kind: database.KindText, Content: "hello", SourceAppID: &source}
	if _, _, err := db.Upsert(ctx, item); err != nil {
		t.Fatal(err)
	}

	deleted, err := registry.DeleteUnreferenced(ctx, []string{"com.example.kept", "com.example.removed"})
	if err != nil {
		t.Fatal(err)
	}
	if len(deleted) != 1 || deleted[0] != "com.example.removed" {
		t.Errorf("deleted = %v", deleted)
	}
	if !store.Exists(keptIcon) {
		t.Error("referenced icon was removed")
	}
	if store.Exists(removedIcon) {
		t.Error("unreferenced icon still exists")
	}
}

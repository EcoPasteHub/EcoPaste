package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestDisplayClampsStoredDensity(t *testing.T) {
	root := t.TempDir()
	store, err := settings.Open(filepath.Join(root, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{
		"clipboard": map[string]any{
			"display": map[string]any{
				"textMaxLines": 0, "imageMaxHeight": 400, "fileMaxCount": 9,
			},
			"content": map[string]any{"showOriginalPreview": false},
		},
	}); err != nil {
		t.Fatal(err)
	}
	display := (&historyModel{store: store}).PanelOptions().Display
	if display.TextMaxLines != 1 || display.ImageMaxHeight != 100 || display.FileMaxCount != 5 || display.ShowOriginal {
		t.Errorf("display = %+v", display)
	}
}

func TestPanelOptionsReadSettings(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{
		"clipboard": map[string]any{
			"search":  map[string]any{"clearOnHide": false},
			"preview": map[string]any{"spaceEnabled": false},
			"content": map[string]any{"autoPaste": string(settings.AutoPasteSingleClickCopy), "showOriginalPreview": false},
			"display": map[string]any{"textMaxLines": 2, "imageMaxHeight": 48, "fileMaxCount": 4},
		},
	}); err != nil {
		t.Fatal(err)
	}

	options := (&historyModel{store: store}).PanelOptions()
	if options.Behavior.ClearOnHide || options.Behavior.SpacePreview {
		t.Errorf("panel search/preview options = %+v", options.Behavior)
	}
	if !options.Behavior.SingleClick || options.Behavior.DoubleClick || options.Behavior.Paste {
		t.Errorf("panel click options = %+v", options.Behavior)
	}
	if options.Display != (presentation.PanelDisplay{
		TextMaxLines: 2, ImageMaxHeight: 48, FileMaxCount: 4, ShowOriginal: false,
	}) {
		t.Errorf("panel display options = %+v", options.Display)
	}
}

func BenchmarkHistoryPanelOptionReads(b *testing.B) {
	store, err := settings.Open(filepath.Join(b.TempDir(), settings.FileName))
	if err != nil {
		b.Fatal(err)
	}
	model := &historyModel{store: store}
	b.Run("four snapshots", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			for range 4 {
				model.clipboardConfig()
			}
		}
	})
	b.Run("combined snapshot", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			model.PanelOptions()
		}
	})
}

func TestHistoryItemHonorsFileMaxCount(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store, err := settings.Open(filepath.Join(root, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{
		"clipboard": map[string]any{"display": map[string]any{"fileMaxCount": 2}},
	}); err != nil {
		t.Fatal(err)
	}
	model := &historyModel{
		store: store,
		runtime: &clipboardRuntime{
			db:     db,
			images: storage.NewImageStore(filepath.Join(root, "resources")),
		},
	}
	item := database.Item{
		Kind:    database.KindFiles,
		Content: "/tmp/a.txt\n/tmp/b.txt\n/tmp/c.txt\n/tmp/d.txt",
	}
	row := model.historyItem(context.Background(), item, model.clipboardConfig())
	if row.Title != "a.txt、b.txt 等 4 项" {
		t.Errorf("title = %q", row.Title)
	}
}

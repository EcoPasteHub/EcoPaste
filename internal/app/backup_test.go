package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/EcoPasteHub/EcoPaste/internal/backup"
	"github.com/EcoPasteHub/EcoPaste/internal/database"
	"github.com/EcoPasteHub/EcoPaste/internal/native/macos"
	"github.com/EcoPasteHub/EcoPaste/internal/settings"
	"github.com/EcoPasteHub/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

func TestFirstBackupPath(t *testing.T) {
	path, ok := firstBackupPath([]string{"/tmp/notes.txt", "/tmp/history.ECOPASTEBAK"})
	if !ok || path != "/tmp/history.ECOPASTEBAK" {
		t.Errorf("firstBackupPath = %q, %t", path, ok)
	}
	if _, ok := firstBackupPath([]string{"/tmp/notes.txt"}); ok {
		t.Error("accepted a file that is not a backup")
	}
}

func TestBackupOverwriteStagesBeforePostingRestart(t *testing.T) {
	originalShowNotice := showNotice
	notices := []macos.Notice{}
	showNotice = func(notice macos.Notice) *macos.NoticeHandle {
		notices = append(notices, notice)
		return nil
	}
	t.Cleanup(func() { showNotice = originalShowNotice })
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "source.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	settingsPath := filepath.Join(root, settings.FileName)
	if _, err := settings.Open(settingsPath); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "source.ecopastebak")
	if _, err := backup.Export(ctx, backup.Source{Database: db, Settings: settingsPath, AppVersion: "2.0.0"}, archive, backup.ExportOptions{Mode: backup.ModePlain}); err != nil {
		t.Fatal(err)
	}
	posts := make(chan func(), 1)
	app := core.NewRoot(core.RootOptions{Post: func(fn func()) { posts <- fn }})
	defer app.Dispose()
	state := filepath.Join(root, "state")
	runtime := &clipboardRuntime{ctx: ctx, paths: &storage.Paths{State: state}}
	runBackupOverwrite(app, runtime, archive, "")
	runBackupOverwrite(app, runtime, archive, "")
	if len(notices) != 1 || notices[0].Kind != macos.NoticeLoading || notices[0].ID != backupOverwriteNoticeID {
		t.Fatalf("backup staging feedback = %+v, want one loading notice", notices)
	}
	select {
	case complete := <-posts:
		pending := filepath.Join(state, storage.PendingBackupDir, "db", "clipboard.db")
		if _, err := os.Stat(pending); err != nil {
			t.Fatalf("restart posted before validated backup was staged: %v", err)
		}
		// Quit after staging but before the graph processes completion. The
		// queued callback must neither restart nor show native UI on shutdown.
		cancel()
		complete()
		if runtime.backupOverwritePending.Load() {
			t.Error("canceled completion retained the backup staging guard")
		}
		if len(notices) != 1 {
			t.Fatalf("shutdown completion showed more native UI: %+v", notices)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("backup worker did not post completion")
	}
}

package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/ayangweb/EcoPaste/internal/update"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

type trayMenu struct {
	app           *core.Scope
	runtime       *clipboardRuntime
	store         *settings.Store
	showPanel     func()
	openSettings  func()
	shortcuts     func() (string, string)
	reloadHotkeys func() error
	autostart     *autostartService
}

func (t trayMenu) items() []desktop.MenuItem {
	hotKey, preferenceHotKey := t.shortcuts()
	pauseLabel := i18n.T(i18n.TrayPause)
	if t.runtime != nil && t.runtime.watcher.Paused() {
		pauseLabel = i18n.T(i18n.TrayResume)
	}
	return []desktop.MenuItem{
		{Label: i18n.T(i18n.TrayShow), Shortcut: hotKey, OnSelect: t.showPanel},
		{Label: pauseLabel, Disabled: t.runtime == nil, OnSelect: t.togglePause},
		{Label: i18n.T(i18n.TrayReadClipboard), OnSelect: t.readClipboard},
		{Label: i18n.T(i18n.TraySettings), Shortcut: preferenceHotKey, OnSelect: t.openSettings},
		{Separator: true},
		{Label: i18n.T(i18n.TrayExportBackup), OnSelect: func() {
			exportBackupWithUI(t.app, t.runtime)
		}},
		{Label: i18n.T(i18n.TrayImportBackup), OnSelect: func() {
			importBackupWithUI(t.app, t.runtime, t.store, t.reloadHotkeys, t.autostart)
		}},
		{Label: i18n.T(i18n.TrayClearHistory), OnSelect: t.clearHistory},
		{Separator: true},
		{Label: i18n.T(i18n.TrayStorageUsage), OnSelect: t.showStorageUsage},
		{Label: i18n.T(i18n.TrayCleanCache), OnSelect: t.cleanCache},
		{Label: i18n.T(i18n.TrayOpenDataDir), OnSelect: func() {
			if t.runtime == nil {
				return
			}
			if err := macos.OpenPath(t.runtime.paths.Root); err != nil {
				showNotice(macos.Notice{Kind: macos.NoticeError,
					Title: i18n.T(i18n.OpenDataDirFailed), Message: err.Error()})
			}
		}},
		{Label: i18n.T(i18n.TrayOpenLogs), OnSelect: func() {
			if t.runtime == nil {
				return
			}
			if err := macos.OpenPath(t.runtime.paths.Logs); err != nil {
				showNotice(macos.Notice{Kind: macos.NoticeError,
					Title: i18n.T(i18n.OpenLogsFailed), Message: err.Error()})
			}
		}},
		{Separator: true},
		{Label: i18n.T(i18n.TraySource), OnSelect: func() {
			if err := macos.OpenURL(macos.SourceURL); err != nil {
				slog.Error("open source page", "module", "app.tray", "error", err)
				showNotice(macos.Notice{Kind: macos.NoticeError,
					Title: i18n.T(i18n.ErrorOpenLink), Message: err.Error()})
			}
		}},
		{Label: i18n.T(i18n.TrayCheckUpdates), OnSelect: func() { update.CheckNow(t.app) }},
		{Label: i18n.Tf(i18n.TrayVersion, core.App().Version), Disabled: true},
		{Label: i18n.T(i18n.TrayRestart), OnSelect: func() { desktop.Restart(t.app) }},
		{Separator: true},
		{Label: i18n.T(i18n.TrayQuit), Shortcut: "mod+q", OnSelect: t.app.Quit},
	}
}

func (t trayMenu) togglePause() {
	if t.runtime != nil {
		watcher := t.runtime.watcher
		watcher.SetPaused(!watcher.Paused())
	}
}

func (t trayMenu) readClipboard() {
	if t.runtime == nil {
		return
	}
	runProgressAction(t.app, t.runtime.ctx, progressAction{
		NoticeID: clipboardReadNoticeID,
		Loading:  i18n.NoticeClipboardReading,
		Failure:  i18n.NoticeClipboardReadFailed,
		Action:   "read clipboard",
		Module:   "app.tray",
		Timeout:  30 * time.Second,
		Work:     t.runtime.readClipboard,
		Finish: func(notice progressNotice) {
			notice.Update(macos.Notice{Kind: macos.NoticeSuccess, Title: i18n.T(i18n.NoticeClipboardRead)})
		},
	})
}

func (t trayMenu) clearHistory() {
	if t.runtime == nil {
		return
	}
	choice := macos.ConfirmClearHistory()
	if choice == macos.ClearHistoryCancel {
		return
	}
	runProgressAction(t.app, t.runtime.ctx, progressAction{
		NoticeID: historyClearNoticeID,
		Loading:  i18n.NoticeHistoryClearing,
		Failure:  i18n.NoticeHistoryClearFailed,
		Action:   "clear history",
		Module:   "app.tray",
		Timeout:  time.Minute,
		Work: func(ctx context.Context) error {
			return t.runtime.clearHistory(ctx, choice == macos.ClearHistoryAll)
		},
		Finish: func(notice progressNotice) {
			notice.Update(macos.Notice{Kind: macos.NoticeSuccess, Title: i18n.T(i18n.NoticeHistoryCleared)})
		},
	})
}

func (t trayMenu) showStorageUsage() {
	if t.runtime == nil {
		return
	}
	runProgress(t.app, t.runtime.ctx, progressTask[storage.Usage]{
		NoticeID: storageUsageNoticeID,
		Loading:  i18n.NoticeStorageMeasuring,
		Failure:  i18n.StorageUsageFailed,
		Action:   "measure storage usage",
		Module:   "app.tray",
		Work:     t.runtime.storageUsage,
		Finish: func(notice progressNotice, usage storage.Usage) {
			notice.Update(macos.Notice{Kind: macos.NoticeInfo, Title: i18n.T(i18n.StorageUsageTitle),
				Message: i18n.Tf(i18n.StorageUsageBody,
					presentation.FormatBytes(usage.Database), presentation.FormatBytes(usage.Resource),
					presentation.FormatBytes(usage.Config), presentation.FormatBytes(usage.Total)), Duration: 8 * time.Second})
		},
	})
}

type cacheCleanResult struct {
	files int
	freed int64
}

func (t trayMenu) cleanCache() {
	if t.runtime == nil || !macos.Confirm(i18n.T(i18n.CleanCacheTitle),
		i18n.T(i18n.CleanCacheBody), i18n.T(i18n.CleanCacheConfirm)) {
		return
	}
	runProgress(t.app, t.runtime.ctx, progressTask[cacheCleanResult]{
		NoticeID: cacheCleanNoticeID,
		Loading:  i18n.NoticeCacheCleaning,
		Failure:  i18n.CleanCacheFailed,
		Action:   "clean cache",
		Module:   "app.tray",
		Timeout:  time.Minute,
		Work: func(ctx context.Context) (cacheCleanResult, error) {
			files, freed, err := t.runtime.cleanCache(ctx)
			return cacheCleanResult{files: files, freed: freed}, err
		},
		Finish: func(notice progressNotice, result cacheCleanResult) {
			if result.files == 0 {
				notice.Update(macos.Notice{Kind: macos.NoticeInfo,
					Title: i18n.T(i18n.CleanCacheEmptyTitle), Message: i18n.T(i18n.CleanCacheEmptyBody)})
				return
			}
			notice.Update(macos.Notice{Kind: macos.NoticeSuccess, Title: i18n.T(i18n.CleanCacheDoneTitle),
				Message: i18n.Tf(i18n.CleanCacheDoneBody, result.files, presentation.FormatBytes(result.freed))})
		},
	})
}

package ui

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/EcoPasteHub/EcoPaste/internal/i18n"
	"github.com/EcoPasteHub/EcoPaste/internal/native/macos"
	"github.com/nsgo-dev/nsgo/core"
)

type noticeRecorder struct {
	notices []macos.Notice
}

func (r *noticeRecorder) Command(name string, args any) {
	if name == "notice" {
		r.notices = append(r.notices, args.(macos.Notice))
	}
}

func captureWindowNotices(n *windowNotices) *noticeRecorder {
	r := &noticeRecorder{}
	n.target = r
	return r
}

func TestWindowNoticesPreserveRepeatedErrorsAndIgnoreCanceledWork(t *testing.T) {
	cx := core.NewRoot(core.RootOptions{})
	t.Cleanup(cx.Dispose)
	n := newWindowNotices(cx, nil)
	recorder := captureWindowNotices(n)
	failure := errors.New("copy failed")
	n.failure(i18n.NoticeOperationFailed, failure)
	n.failure(i18n.NoticeOperationFailed, failure)
	n.failure(i18n.NoticeOperationFailed, fmt.Errorf("stopped action: %w", context.Canceled))
	if len(recorder.notices) != 2 {
		t.Fatalf("notices = %+v, want both repeated errors", recorder.notices)
	}
	for _, notice := range recorder.notices {
		if notice.Kind != macos.NoticeError || notice.Message != failure.Error() || notice.ID != "" {
			t.Errorf("error notice = %+v", notice)
		}
	}
	cx.Dispose()
	n.failure(i18n.NoticeOperationFailed, failure)
	n.success(i18n.NoticeCopied)
	if len(recorder.notices) != 2 {
		t.Fatal("disposed window published feedback")
	}
}

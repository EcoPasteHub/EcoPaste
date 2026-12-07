package ui

import (
	"context"
	"errors"

	"github.com/EcoPasteHub/EcoPaste/internal/i18n"
	"github.com/EcoPasteHub/EcoPaste/internal/native/macos"
	"github.com/nsgo-dev/nsgo/core"
)

type noticeCommands interface {
	Command(string, any)
}

// windowNotices keeps feedback bound to the view that started the action.
// Commands preserve repeated events, unlike a string signal with equal values.
type windowNotices struct {
	ctx    context.Context
	target noticeCommands
}

func newWindowNotices(cx *core.Scope, target noticeCommands) *windowNotices {
	return &windowNotices{ctx: cx.Context(), target: target}
}

func (n *windowNotices) show(notice macos.Notice) {
	if n == nil || n.ctx.Err() != nil || n.target == nil {
		return
	}
	n.target.Command("notice", notice)
}

func (n *windowNotices) failure(title i18n.Key, err error) {
	if err == nil || errors.Is(err, context.Canceled) {
		return
	}
	n.show(macos.Notice{Kind: macos.NoticeError, Title: i18n.T(title), Message: err.Error()})
}

func (n *windowNotices) success(title i18n.Key) {
	n.show(macos.Notice{Kind: macos.NoticeSuccess, Title: i18n.T(title)})
}

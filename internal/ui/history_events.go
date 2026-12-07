package ui

import (
	"context"

	"github.com/EcoPasteHub/EcoPaste/internal/i18n"
	"github.com/EcoPasteHub/EcoPaste/internal/native/macos"
)

var historyRowEvents = map[string]func(*historyPanel, any){
	"toggleFavorite":   toggleRowFavorite,
	"togglePinned":     toggleRowPinned,
	"delete":           deleteRow,
	"preview":          previewRow,
	"previewSelection": previewSelection,
	"hidePreview":      hideRowPreview,
	"open":             openRow,
	"reveal":           revealRow,
	"saveImage":        saveRowImage,
	"saveNote":         saveRowNote,
	"moveGroup":        moveRowGroup,
}

var historyGroupEvents = map[string]func(*historyPanel, any){
	"createGroup":  createGroup,
	"renameGroup":  renameGroup,
	"deleteGroup":  deleteGroup,
	"clearHistory": clearHistory,
}

func toggleRowFavorite(p *historyPanel, data any) {
	p.actions.run(p.actionID(data), true, func(ctx context.Context, id string) error {
		_, err := p.model.ToggleFavorite(ctx, id)
		return err
	})
}

func toggleRowPinned(p *historyPanel, data any) {
	p.actions.run(p.actionID(data), true, func(ctx context.Context, id string) error {
		_, err := p.model.TogglePinned(ctx, id)
		return err
	})
}

func deleteRow(p *historyPanel, data any) {
	id := p.actionID(data)
	if id == "" || p.model == nil {
		return
	}
	ctx := p.ctx
	go func() {
		err := p.model.Delete(ctx, id)
		p.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				logHistoryFailure("delete history item", err)
				p.notices.failure(i18n.NoticeOperationFailed, err)
				return
			}
			if p.selectedID == id {
				p.selectedID = ""
			}
			p.reload()
		})
	}()
}

func previewRow(p *historyPanel, data any) {
	if p.preview.GetUntracked().Active {
		p.actions.clearPreview()
		return
	}
	p.actions.showPreview(p.actionID(data))
}

// previewSelection refreshes an open preview after keyboard navigation moved
// the selection, without toggling it closed.
func previewSelection(p *historyPanel, data any) {
	p.actions.showPreview(p.actionID(data))
}

func hideRowPreview(p *historyPanel, _ any) {
	p.actions.clearPreview()
}

func openRow(p *historyPanel, data any) {
	if p.model != nil {
		p.actions.run(p.actionID(data), false, p.model.Open)
	}
}

func revealRow(p *historyPanel, data any) {
	if p.model != nil {
		p.actions.run(p.actionID(data), false, p.model.Reveal)
	}
}

func saveRowImage(p *historyPanel, data any) {
	if p.model != nil {
		p.actions.run(p.actionID(data), false, p.model.SaveImage)
	}
}

func saveRowNote(p *historyPanel, data any) {
	payload, ok := data.(macos.NoteSave)
	if !ok || payload.ID == "" || p.model == nil {
		return
	}
	ctx := p.ctx
	go func() {
		err := p.model.SaveNote(ctx, payload.ID, payload.Text)
		p.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				logHistoryFailure("save history note", err)
				p.notices.failure(i18n.NoticeOperationFailed, err)
				return
			}
			p.reload()
			p.notices.success(i18n.NoticeNoteSaved)
		})
	}()
}

func moveRowGroup(p *historyPanel, data any) {
	groupID, _ := data.(string)
	p.actions.run(p.selectedID, true, func(ctx context.Context, id string) error {
		return p.model.MoveToGroup(ctx, id, groupID)
	})
}

func createGroup(p *historyPanel, data any) {
	name, _ := data.(string)
	if p.model == nil || name == "" {
		return
	}
	ctx := p.ctx
	go func() {
		created, err := p.model.CreateGroup(ctx, name)
		p.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				logHistoryFailure("create group", err)
				p.notices.failure(i18n.NoticeOperationFailed, err)
				return
			}
			if created != nil {
				// Creating a group refreshes the group list without leaving
				// the group the user is currently viewing.
				p.loadGroups("", false)
				p.notices.success(i18n.NoticeGroupCreated)
			}
		})
	}()
}

func renameGroup(p *historyPanel, _ any) {
	if p.model == nil || p.groupID == "" {
		return
	}
	ctx := p.ctx
	go func(id string) {
		renamed, err := p.model.RenameGroup(ctx, id)
		p.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				logHistoryFailure("rename group", err)
				p.notices.failure(i18n.NoticeOperationFailed, err)
				return
			}
			if renamed {
				p.loadGroups(id, false)
				p.notices.success(i18n.NoticeGroupRenamed)
			}
		})
	}(p.groupID)
}

func deleteGroup(p *historyPanel, _ any) {
	if p.model == nil || p.groupID == "" {
		return
	}
	ctx := p.ctx
	go func(id string) {
		deleted, err := p.model.DeleteGroup(ctx, id)
		p.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				logHistoryFailure("delete group", err)
				p.notices.failure(i18n.NoticeOperationFailed, err)
				return
			}
			if deleted {
				p.groupID = ""
				p.group.Set("")
				p.loadGroups("", true)
				p.notices.success(i18n.NoticeGroupDeleted)
			}
		})
	}(p.groupID)
}

func clearHistory(p *historyPanel, _ any) {
	if p.model == nil {
		return
	}
	ctx := p.ctx
	go func() {
		err := p.model.ClearHistory(ctx)
		p.cx.Post(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				logHistoryFailure("clear history", err)
				p.notices.failure(i18n.NoticeOperationFailed, err)
				return
			}
			p.selectedID = ""
			p.reload()
		})
	}()
}

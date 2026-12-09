package ui

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

type behaviorModel struct {
	HistoryModel
	behavior presentation.PanelBehavior
}

func (m *behaviorModel) PanelOptions() presentation.HistoryPanelOptions {
	return presentation.HistoryPanelOptions{
		Behavior: m.behavior,
		Display:  presentation.PanelDisplay{},
	}
}
func (m *behaviorModel) OpenBehavior() presentation.HistoryOpenBehavior {
	return presentation.HistoryOpenBehavior{Filter: "preserve", GroupID: "preserve"}
}

func TestPanelBehaviorFollowsSettingsOnEveryPropsPass(t *testing.T) {
	cx := core.NewRoot(core.RootOptions{Post: func(fn func()) { fn() }})
	t.Cleanup(cx.Dispose)
	model := &behaviorModel{
		behavior: presentation.PanelBehavior{ClearOnHide: true, SpacePreview: false},
	}
	panel := newHistoryPanel(cx, model, nil)
	node := panel.node().(core.Native)
	behavior, _ := node.PropsFunc()["behavior"].(presentation.PanelBehavior)
	if !behavior.ClearOnHide || behavior.SpacePreview {
		t.Fatalf("initial behavior = %+v", behavior)
	}

	model.behavior = presentation.PanelBehavior{ClearOnHide: false, SpacePreview: true}
	behavior, _ = node.PropsFunc()["behavior"].(presentation.PanelBehavior)
	if behavior.ClearOnHide || !behavior.SpacePreview {
		t.Fatalf("updated behavior = %+v", behavior)
	}
}

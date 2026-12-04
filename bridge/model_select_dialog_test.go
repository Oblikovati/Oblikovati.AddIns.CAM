// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"testing"

	"oblikovati.org/api/wire"
)

// TestModelSelectDialogPrechecksJobModel checks ShowModelSelectDialog switches the unified Right
// Dock CAM Inspector to Model Selection with breadcrumbs, pre-checked solids, and Apply/Cancel footer.
func TestModelSelectDialogPrechecksJobModel(t *testing.T) {
	h := &recordingHost{bodies: []wire.BodyInfo{
		{Index: 0, Name: "A", Solid: true, Visible: true},
		{Index: 1, Name: "B", Solid: true, Visible: true},
	}}
	e := NewEngine(h)
	e.lastJob = &Job{ModelBodies: []int{1}}

	if _, err := e.ShowModelSelectDialog(); err != nil {
		t.Fatalf("ShowModelSelectDialog: %v", err)
	}
	win := h.dockWindows[len(h.dockWindows)-1]
	if win.ID != CAMPanelID || win.Title != InspectorTitle {
		t.Errorf("window id/title = %q/%q, want %q/%q", win.ID, win.Title, CAMPanelID, InspectorTitle)
	}
	if len(win.Breadcrumbs) != 2 || win.Breadcrumbs[1].ID != "model" {
		t.Errorf("breadcrumbs = %+v, want [Job, Model Selection]", win.Breadcrumbs)
	}
	one, ok := findControl(win.Controls, func(c wire.PanelControlSpec) bool { return c.ID == "ms_model_1" })
	if !ok || one.Value != "true" {
		t.Errorf("body 1 should be pre-checked, got %+v", one)
	}
	zero, _ := findControl(win.Controls, func(c wire.PanelControlSpec) bool { return c.ID == "ms_model_0" })
	if zero.Value == "true" {
		t.Error("body 0 should be unchecked")
	}
	if win.Footer == nil || win.Footer.PrimaryCommandID != ModelSelectApplyCommandID || win.Footer.SecondaryCommandID != ModelSelectCancelCommandID {
		t.Errorf("missing Apply/Cancel footer: %+v", win.Footer)
	}
}

// TestModelSelectApplyUpdatesJobModel checks toggling the checklist then Apply updates ModelBodies.
func TestModelSelectApplyUpdatesJobModel(t *testing.T) {
	h := &recordingHost{bodies: []wire.BodyInfo{
		{Index: 0, Name: "A", Solid: true, Visible: true},
		{Index: 1, Name: "B", Solid: true, Visible: true},
	}}
	e := NewEngine(h)
	e.lastJob = &Job{ModelBodies: []int{0}}

	if _, err := e.ShowModelSelectDialog(); err != nil {
		t.Fatalf("ShowModelSelectDialog: %v", err)
	}
	e.applyModelSelectEdit("ms_model_0", "false")
	e.applyModelSelectEdit("ms_model_1", "true")
	if _, err := e.applyModelSelectAction(); err != nil {
		t.Fatalf("applyModelSelectAction: %v", err)
	}
	if len(e.lastJob.ModelBodies) != 1 || e.lastJob.ModelBodies[0] != 1 {
		t.Errorf("job model = %v, want [1]", e.lastJob.ModelBodies)
	}
}

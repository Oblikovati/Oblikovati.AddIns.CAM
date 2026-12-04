// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"encoding/json"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

func findControl(controls []wire.PanelControlSpec, pred func(wire.PanelControlSpec) bool) (wire.PanelControlSpec, bool) {
	for _, c := range controls {
		if pred(c) {
			return c, true
		}
		if got, ok := findControl(c.Children, pred); ok {
			return got, true
		}
	}
	return wire.PanelControlSpec{}, false
}

func hasGroupTitled(controls []wire.PanelControlSpec, title string) bool {
	_, ok := findControl(controls, func(c wire.PanelControlSpec) bool {
		return (c.Kind == types.PanelGroup || c.Kind == types.PanelAccordion) && c.Title == title
	})
	return ok
}

// TestNewJobDialogStructure checks ShowNewJobDialog opens a centered ModalDialogSpec via
// Dialogs().ShowModal rather than spawning a dockable window.
func TestNewJobDialogStructure(t *testing.T) {
	h := &recordingHost{bodies: []wire.BodyInfo{
		{Index: 0, Name: "Plate", Solid: true, Visible: true},
		{Index: 1, Name: "Bracket", Solid: true, Visible: true},
	}}
	e := NewEngine(h)
	if _, err := e.ShowNewJobDialog(); err != nil {
		t.Fatalf("ShowNewJobDialog: %v", err)
	}
	if len(h.dockWindows) != 0 {
		t.Fatalf("New Job must be a centered modal, got %d dockable windows", len(h.dockWindows))
	}
	if len(h.modals) == 0 {
		t.Fatal("New Job modal was not shown via Dialogs().ShowModal")
	}
	modal := h.modals[len(h.modals)-1]
	if modal.ID != NewJobDialogID || modal.Title != "New CAM Job" {
		t.Errorf("modal id/title = %q/%q", modal.ID, modal.Title)
	}
	if modal.OKLabel != "Create Job" || modal.CancelLabel != "Cancel" {
		t.Errorf("modal buttons = %q/%q", modal.OKLabel, modal.CancelLabel)
	}
	for _, group := range []string{"Template", "Model", "Document Units"} {
		if !hasGroupTitled(modal.Controls, group) {
			t.Errorf("missing %q group in New Job modal", group)
		}
	}
	count := 0
	_, _ = findControl(modal.Controls, func(c wire.PanelControlSpec) bool {
		if c.Kind == types.PanelCheckBox {
			count++
		}
		return false
	})
	if count != 2 {
		t.Errorf("model checkboxes = %d, want 2", count)
	}
}

// TestNewJobDialogCreatesJobFromSelection checks selecting a solid and accepting the modal
// creates a CAM job targeting that solid body and refreshes the browser/inspector.
func TestNewJobDialogCreatesJobFromSelection(t *testing.T) {
	h := &recordingHost{bodies: []wire.BodyInfo{
		{Index: 0, Name: "Plate", Solid: true, Visible: true},
		{Index: 1, Name: "Bracket", Solid: true, Visible: true},
	}}
	e := NewEngine(h)
	if _, err := e.ShowNewJobDialog(); err != nil {
		t.Fatalf("ShowNewJobDialog: %v", err)
	}
	e.applyNewJobEdit("nj_model_1", "true")
	e.applyNewJobEdit("nj_units", "imperial")
	if _, err := e.createJobAction(); err != nil {
		t.Fatalf("createJobAction: %v", err)
	}
	if e.lastJob == nil {
		t.Fatal("createJobAction did not create a job")
	}
	if len(e.lastJob.ModelBodies) != 1 || e.lastJob.ModelBodies[0] != 1 {
		t.Errorf("job model bodies = %v, want [1]", e.lastJob.ModelBodies)
	}
}

// TestNewJobModalCloseEventAcceptAndCancel verifies EventModalDialogClosed handles both accept and cancel.
func TestNewJobModalCloseEventAcceptAndCancel(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	_, _ = e.ShowNewJobDialog()
	cancelEv, _ := json.Marshal(wire.ModalDialogClosedEvent{
		Type: wire.EventModalDialogClosed, ID: NewJobDialogID, Accepted: false,
	})
	e.Notify(cancelEv)
	waitSimIdle(t, e)
	if e.lastJob != nil {
		t.Fatal("cancelling New Job modal must not create a job")
	}

	acceptEv, _ := json.Marshal(wire.ModalDialogClosedEvent{
		Type: wire.EventModalDialogClosed, ID: NewJobDialogID, Accepted: true,
	})
	e.Notify(acceptEv)
	h.waitForCall(t, wire.MethodStatusSetText)
	waitSimIdle(t, e)
	if e.lastJob == nil {
		t.Fatal("accepting New Job modal should create the job")
	}
}

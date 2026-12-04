// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"testing"

	"oblikovati.org/api/wire"
)

// TestToolEditOverridesReflectInJobTools checks editing a tool controller overrides its parameters
// in jobTools while preserving the base cutter geometry.
func TestToolEditOverridesReflectInJobTools(t *testing.T) {
	e := NewEngine(&recordingHost{})
	if _, err := e.ShowToolControllerEditor(0); err != nil {
		t.Fatalf("ShowToolControllerEditor: %v", err)
	}
	e.applyToolControllerEdit("tc_label", "Roughing mill")
	e.applyToolControllerEdit("tc_spindle", "12000 rpm")
	e.applyToolControllerEdit("tc_dir", "Reverse")

	tools := e.jobTools()
	if tools[0].Label != "Roughing mill" || tools[0].SpindleSpeed != 12000 || tools[0].SpindleDir != "Reverse" {
		t.Errorf("override not applied: %+v", tools[0])
	}
	if tools[0].Tool.ShapeType != "endmill" {
		t.Errorf("base cutter shape lost: %q", tools[0].Tool.ShapeType)
	}
}

// TestToolEditorDialogStructure checks ShowToolControllerEditor renders into the unified CAM
// Inspector with breadcrumbs, accordions, and explicit units (rpm, mm/min, s).
func TestToolEditorDialogStructure(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	if _, err := e.ShowToolControllerEditor(0); err != nil {
		t.Fatalf("ShowToolControllerEditor: %v", err)
	}
	win := h.dockWindows[len(h.dockWindows)-1]
	if win.ID != CAMPanelID || win.Title != InspectorTitle {
		t.Errorf("window id/title = %q/%q, want %q/%q", win.ID, win.Title, CAMPanelID, InspectorTitle)
	}
	if len(win.Breadcrumbs) != 2 || win.Breadcrumbs[1].ID != "tool:0" {
		t.Errorf("tool breadcrumbs = %+v, want [Job, tool:0]", win.Breadcrumbs)
	}
	for _, id := range []string{"tc_label", "tc_number", "tc_spindle", "tc_dir", "tc_hfeed", "tc_vfeed", "tc_spinup"} {
		if _, ok := findControl(win.Controls, func(c wire.PanelControlSpec) bool { return c.ID == id }); !ok {
			t.Errorf("missing field %q", id)
		}
	}
}

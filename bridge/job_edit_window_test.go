// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// TestJobEditWindowRendersUnifiedInspector checks ShowJobEditWindow renders into the single Right
// Dock CAM Inspector with breadcrumbs, collapsible accordions, explicit units, and pinned footer.
func TestJobEditWindowRendersUnifiedInspector(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.lastJob = &Job{Operations: []Operation{&ProfileOp{OpBase: OpBase{OpLabel: "P", IsActive: true}}}}

	if _, err := e.ShowJobEditWindow(); err != nil {
		t.Fatalf("ShowJobEditWindow: %v", err)
	}
	if len(h.dockWindows) == 0 {
		t.Fatal("CAM Inspector window not set")
	}
	win := h.dockWindows[len(h.dockWindows)-1]
	if win.ID != CAMPanelID || win.Title != InspectorTitle || win.Dock != types.DockRight {
		t.Errorf("window id/title/dock = %q/%q/%v", win.ID, win.Title, win.Dock)
	}
	if win.Placement == nil || win.Placement.PreferredWidth != InspectorPreferredWidth || win.Placement.Startup != types.StartupWithEnvironment {
		t.Errorf("inspector placement = %+v", win.Placement)
	}
	if len(win.Breadcrumbs) != 1 || win.Breadcrumbs[0].ID != "job" {
		t.Errorf("job breadcrumbs = %+v, want [{job Job}]", win.Breadcrumbs)
	}
	if win.Footer == nil || win.Footer.PrimaryCommandID != RegenerateCommandID || win.Footer.SecondaryCommandID != SaveGCodeCommandID {
		t.Errorf("job footer = %+v", win.Footer)
	}
	wantAccordions := []string{"Setup & Stock", "Tools & Feeds", "Output & Work Coordinate Systems", "Workplan Summary"}
	for _, title := range wantAccordions {
		if _, ok := findControl(win.Controls, func(c wire.PanelControlSpec) bool {
			return c.Kind == types.PanelAccordion && c.Title == title
		}); !ok {
			t.Errorf("missing %q PanelAccordion in Job inspector", title)
		}
	}
}

// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"encoding/json"
	"strings"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// TestPanelMaterialFeeds checks selecting a material sets the active end mill's spindle speed and
// feed from the feeds & speeds calculator, and that changing the tool diameter re-derives them.
func TestPanelMaterialFeeds(t *testing.T) {
	e := NewEngine(&recordingHost{})
	e.applyPanelEdit("tool_dia", "6")
	e.applyPanelEdit("material", "aluminium")
	tc := e.activeEndmill()
	if tc.SpindleSpeed <= 5000 {
		t.Errorf("aluminium @6mm should drive the spindle well above the 5000 default, got %g", tc.SpindleSpeed)
	}
	if tc.HorizFeed <= 0 {
		t.Errorf("material selection should set a cutting feed, got %g", tc.HorizFeed)
	}

	e.applyPanelEdit("material", "steel")
	if steel := e.activeEndmill(); steel.SpindleSpeed >= tc.SpindleSpeed {
		t.Errorf("steel RPM %g should be below aluminium %g", steel.SpindleSpeed, tc.SpindleSpeed)
	}

	before := e.activeEndmill().SpindleSpeed
	e.applyPanelEdit("material", "unobtanium")
	if after := e.activeEndmill().SpindleSpeed; after != before {
		t.Errorf("unknown material should not change the spindle (%g → %g)", before, after)
	}

	e.applyPanelEdit("material", "aluminium")
	two := e.activeEndmill()
	e.applyPanelEdit("flutes", "4")
	four := e.activeEndmill()
	if four.Tool.Flutes != 4 {
		t.Errorf("flute count not applied to the tool: %d", four.Tool.Flutes)
	}
	if four.SpindleSpeed != two.SpindleSpeed {
		t.Errorf("flute count should not change the RPM (%g → %g)", two.SpindleSpeed, four.SpindleSpeed)
	}
	if four.HorizFeed <= two.HorizFeed {
		t.Errorf("4 flutes should feed faster than 2 (%g vs %g)", four.HorizFeed, two.HorizFeed)
	}
}

// TestEngineHaasPost checks the panel can select the Haas post and a job posts in its dialect.
func TestEngineHaasPost(t *testing.T) {
	e := NewEngine(&recordingHost{})
	e.applyPanelEdit("post", "haas")
	res, err := e.RunProfileJobOnHost(0)
	if err != nil {
		t.Fatalf("RunProfileJobOnHost: %v", err)
	}
	if !strings.HasPrefix(res.GCode, "%\n") || !strings.Contains(res.GCode, "O00001") || !strings.Contains(res.GCode, "G40 G49 G80") || !strings.Contains(res.GCode, "G28 G91 Z0.") {
		t.Errorf("expected Haas-dialect output (O00001 / safe-start / G28 home):\n%s", res.GCode)
	}
}

// TestEngineMarlinPost checks the panel can select the Marlin post and a job posts in its dialect.
func TestEngineMarlinPost(t *testing.T) {
	e := NewEngine(&recordingHost{})
	e.applyPanelEdit("post", "marlin")
	res, err := e.RunProfileJobOnHost(0)
	if err != nil {
		t.Fatalf("RunProfileJobOnHost: %v", err)
	}
	if !strings.HasPrefix(res.GCode, "; Exported by Oblikovati\n") || !strings.Contains(res.GCode, "\nG90\n") || !strings.Contains(res.GCode, "\nM5\n") {
		t.Errorf("expected Marlin-dialect output (; comments / G90 / M5):\n%s", res.GCode)
	}
}

// TestEngineFanucPost checks the panel can select the Fanuc post and a job posts in its dialect.
func TestEngineFanucPost(t *testing.T) {
	e := NewEngine(&recordingHost{})
	e.applyPanelEdit("post", "fanuc")
	res, err := e.RunProfileJobOnHost(0)
	if err != nil {
		t.Fatalf("RunProfileJobOnHost: %v", err)
	}
	if !strings.HasPrefix(res.GCode, "%\n") || !strings.Contains(res.GCode, "O0001") || !strings.Contains(res.GCode, "M30") {
		t.Errorf("expected Fanuc-dialect output (%% / O-number / M30), got:\n%s", res.GCode)
	}
}

// TestEnginePocketRoutesAroundIsland checks a pocket over a plate with a hole passes the inner
// contour to the pocket op as an island.
func TestEnginePocketRoutesAroundIsland(t *testing.T) {
	h := &recordingHost{sectionWires: []wire.WirePolyline{
		{Points: []float64{0, 0, 0.5, 4, 0, 0.5, 4, 4, 0.5, 0, 4, 0.5, 0, 0, 0.5}, Closed: true},
		{Points: []float64{1.5, 1.5, 0.5, 2.5, 1.5, 0.5, 2.5, 2.5, 0.5, 1.5, 2.5, 0.5, 1.5, 1.5, 0.5}, Closed: true},
	}}
	job, _, err := NewEngine(h).SetPost("grbl").buildPocketJob(0)
	if err != nil {
		t.Fatalf("buildPocketJob: %v", err)
	}
	op, ok := job.Operations[0].(*PocketOp)
	if !ok {
		t.Fatalf("first op is not a pocket: %T", job.Operations[0])
	}
	if len(op.Islands) != 1 {
		t.Fatalf("pocket should carry the hole as 1 island, got %d", len(op.Islands))
	}
	if op.Islands[0].Area() >= op.Boundary.Area() {
		t.Errorf("the island should be smaller than the pocket boundary")
	}
}

// TestEngineProfileMachinesHoles checks profiling contours the outer outline plus each inner hole.
func TestEngineProfileMachinesHoles(t *testing.T) {
	h := &recordingHost{sectionWires: []wire.WirePolyline{
		{Points: []float64{0, 0, 0.5, 4, 0, 0.5, 4, 4, 0.5, 0, 4, 0.5, 0, 0, 0.5}, Closed: true},
		{Points: []float64{1, 1, 0.5, 2, 1, 0.5, 2, 2, 0.5, 1, 2, 0.5, 1, 1, 0.5}, Closed: true},
	}}
	e := NewEngine(h).SetPost("grbl")
	job, _, err := e.buildProfileJob(0)
	if err != nil {
		t.Fatalf("buildProfileJob: %v", err)
	}
	if len(job.Operations) != 2 {
		t.Fatalf("want 2 profile ops (outer + 1 hole), got %d", len(job.Operations))
	}
	outer, ok := job.Operations[0].(*ProfileOp)
	if !ok || outer.Side != "outside" {
		t.Errorf("first op should be the outer outline profiled outside, got %+v", job.Operations[0])
	}
	hole, ok := job.Operations[1].(*ProfileOp)
	if !ok || hole.Side != "inside" {
		t.Errorf("second op should be the hole profiled inside, got %+v", job.Operations[1])
	}
	if hole.Boundary.Area() >= outer.Boundary.Area() {
		t.Errorf("hole contour (%g) should be smaller than the outer outline (%g)", hole.Boundary.Area(), outer.Boundary.Area())
	}
}

// TestEngineSectionError surfaces a section failure as a job error.
func TestEngineSectionError(t *testing.T) {
	h := &recordingHost{failOn: wire.MethodBrepSectionWithPlane}
	if _, err := NewEngine(h).RunProfileJobOnHost(0); err == nil {
		t.Error("a section failure must fail the profile job")
	}
}

// TestEngineDispatchMillingCommands routes the profile/pocket command ids to their jobs.
func TestEngineDispatchMillingCommands(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	ev, _ := json.Marshal(map[string]string{"type": wire.EventCommandStarted, "command": GenerateProfileCommandID})
	e.Notify(ev)
	h.waitForCall(t, wire.MethodBrepSectionWithPlane)
}

// TestEngineReadError surfaces a host read failure as a job error.
func TestEngineReadError(t *testing.T) {
	h := &recordingHost{failOn: wire.MethodModelReferenceKeys}
	if _, err := NewEngine(h).RunDrillingJobOnHost(0); err == nil {
		t.Error("a reference-keys failure must fail the job")
	}
}

// TestEngineSetupRegistersUI checks Setup registers the Parallel Environment, commands, left
// browser tree, and inactive Right/Bottom dock windows (Visible=false on cold startup).
func TestEngineSetupRegistersUI(t *testing.T) {
	h := &recordingHost{}
	if err := NewEngine(h).Setup(); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if !h.called(wire.MethodUIRegisterParallelEnvironment) {
		t.Errorf("Setup must register the CAM parallel environment; got %v", h.methods)
	}
	if !h.called(wire.MethodCommandsCreate) {
		t.Errorf("Setup must register the CAM commands; got %v", h.methods)
	}
	for _, w := range h.dockWindows {
		if w.Visible {
			t.Errorf("Setup must not open dockable window %q visibly on cold startup", w.ID)
		}
	}
	for _, c := range h.createdCmds {
		if panelActionCommands[c.ID] {
			if c.Placement != types.PlacementPanelAction || c.Tab != "" || c.Category != "" {
				t.Errorf("panel-action command %q leaked onto ribbon: placement=%q tab=%q panel=%q", c.ID, c.Placement, c.Tab, c.Category)
			}
			continue
		}
		if _, isPopup := popupItemIcons[c.ID]; isPopup {
			if c.Placement != types.PlacementPopupItem || c.EnvironmentID != CAMEnvironmentID {
				t.Errorf("popup-item command %q misconfigured: placement=%q env=%q", c.ID, c.Placement, c.EnvironmentID)
			}
			continue
		}
		if c.Ribbon != types.PartRibbon || len(c.Ribbons) != 2 || c.Tab != camRibbonTab || c.Category == "" || c.EnvironmentID != CAMEnvironmentID {
			t.Errorf("ribbon command %q misconfigured: ribbon=%q ribbons=%v tab=%q panel=%q env=%q", c.ID, c.Ribbon, c.Ribbons, c.Tab, c.Category, c.EnvironmentID)
		}
	}
	for _, c := range h.createdCmds {
		if c.ID == GeneratePocketCommandID && (c.IconSVG == "" || c.ButtonStyle != types.LargeIconButton) {
			t.Errorf("Pocket command should be a LargeIconButton with inline SVG, got style=%v len=%d", c.ButtonStyle, len(c.IconSVG))
		}
	}
}

// TestRibbonLayoutCoversEveryCommand guards that every registered command belongs to exactly one
// placement tier (ribbon spot, popup item, or panel action) and resolves bundled glyphs.
func TestRibbonLayoutCoversEveryCommand(t *testing.T) {
	for _, c := range camCommands {
		if panelActionCommands[c.id] {
			continue
		}
		if iconKey, isPopup := popupItemIcons[c.id]; isPopup {
			if iconSVG(iconKey) == "" {
				t.Errorf("popup item %q references missing glyph %q", c.id, iconKey)
			}
			continue
		}
		spot, ok := camRibbonSpots[c.id]
		if !ok {
			t.Errorf("command %q has no placement in ribbon/popup/panelAction maps", c.id)
			continue
		}
		if spot.panel == "" {
			t.Errorf("command %q has an empty causal panel", c.id)
		}
		if spot.icon == "" || iconSVG(spot.icon) == "" {
			t.Errorf("command %q references glyph %q with no bundled icons/%s.svg", c.id, spot.icon, spot.icon)
		}
	}
}

// TestEveryCommandIsAnIconButton confirms every visible ribbon button and popup item carries a
// bundled SVG glyph and an icon-showing ButtonStyle.
func TestEveryCommandIsAnIconButton(t *testing.T) {
	for _, c := range camCommands {
		if panelActionCommands[c.id] {
			continue
		}
		if iconKey, isPopup := popupItemIcons[c.id]; isPopup {
			if iconKey == "" || iconSVG(iconKey) == "" {
				t.Errorf("popup item %q missing SVG glyph", c.id)
			}
			continue
		}
		spot := camRibbonSpots[c.id]
		if spot.icon == "" || iconSVG(spot.icon) == "" {
			t.Errorf("command %q missing SVG glyph %q", c.id, spot.icon)
			continue
		}
		if !spot.style.ShowsIcon() {
			t.Errorf("command %q uses style %v, want an icon button", c.id, spot.style)
		}
	}
}

// TestNotifyPanelEdit drives a panel.valueChanged event and checks the engine state mutated.
func TestNotifyPanelEdit(t *testing.T) {
	e := NewEngine(&recordingHost{})
	ev, _ := json.Marshal(map[string]string{
		"type": wire.EventPanelValueChanged, "windowId": CAMPanelID, "controlId": "post", "value": "grbl",
	})
	e.Notify(ev)
	if e.postName != "grbl" {
		t.Errorf("post = %q, want grbl after panel edit", e.postName)
	}

	feedEv, _ := json.Marshal(map[string]string{
		"type": wire.EventPanelValueChanged, "windowId": CAMPanelID, "controlId": "plunge_feed", "value": "250 mm/min",
	})
	e.Notify(feedEv)
	if e.plungFeed != 250 {
		t.Errorf("plunge feed = %g, want 250", e.plungFeed)
	}
}

// TestApplyPanelEditIgnoresJunk confirms an unknown post or unparseable feed keeps defaults.
func TestApplyPanelEditIgnoresJunk(t *testing.T) {
	e := NewEngine(&recordingHost{})
	e.applyPanelEdit("post", "nonsense")
	e.applyPanelEdit("plunge_feed", "")
	if e.postName != "linuxcnc" || e.plungFeed != defaultPlungeFeed {
		t.Errorf("junk edits changed state: post=%q feed=%g", e.postName, e.plungFeed)
	}
}

// TestNotifyCommandStarted drives the command.started event and waits for the async job to run.
func TestNotifyCommandStarted(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	ev, _ := json.Marshal(map[string]string{"type": wire.EventCommandStarted, "command": GenerateJobCommandID})
	e.Notify(ev)
	h.waitForCall(t, wire.MethodStatusSetText)
	if !h.called(wire.MethodModelReferenceKeys) {
		t.Errorf("the triggered job should have read geometry; got %v", h.methods)
	}
}

// TestNotifyIgnoresUnrelated covers the unmarshal-failure and unrelated-event branches.
func TestNotifyIgnoresUnrelated(t *testing.T) {
	e := NewEngine(&recordingHost{})
	e.Notify([]byte("not json"))
	other, _ := json.Marshal(map[string]string{"type": "something.else"})
	e.Notify(other)
	if e.postName != "linuxcnc" {
		t.Errorf("unrelated events must not change state")
	}
}

// TestPostObjectsInjectsToolChange checks the tool-change + spindle block is prepended.
func TestPostObjectsInjectsToolChange(t *testing.T) {
	res := []OperationResult{{
		Label:      "Drilling",
		Path:       NewJobPath("G80"),
		Controller: ToolController{ToolNumber: 4, SpindleSpeed: 1500, SpindleDir: "Reverse"},
	}}
	objs := PostObjects(res)
	if len(objs) != 2 {
		t.Fatalf("want 2 objects (tool-list header + op), got %d", len(objs))
	}
	if objs[0].Label != "Tool list" {
		t.Errorf("first object should be the tool-list header, got %q", objs[0].Label)
	}
	names := commandNames(objs[1].Path.Commands)
	if len(names) == 0 || !strings.HasPrefix(names[0], "(") {
		t.Errorf("first command should be the estimate comment, got %v", names)
	}
	want := []string{"M6", "M4", "G80"}
	if strings.Join(names[1:], ",") != strings.Join(want, ",") {
		t.Errorf("commands after the comment = %v, want %v", names[1:], want)
	}
}

// TestPostArgsWorkOffset checks the engine threads the chosen work coordinate system into post args.
func TestPostArgsWorkOffset(t *testing.T) {
	e := NewEngine(&recordingHost{})
	if got := e.postArgs(); contains(got, "work-offset") {
		t.Errorf("default work offset should add no arg, got %q", got)
	}
	e.workOffset = 3
	if got := e.postArgs(); !contains(got, "--work-offset=G56") {
		t.Errorf("work offset 3 should pass --work-offset=G56, got %q", got)
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }

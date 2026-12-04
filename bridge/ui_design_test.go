// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/cam/bridge/gen"
)

// TestParallelEnvironmentSpecAndExit verifies RegisterEnvironment submits the Tier 4 CAM
// Parallel Environment on Part + Assembly ribbons with 1+1+1 WorkspaceLayoutSpec and Exit action.
func TestParallelEnvironmentSpecAndExit(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	if err := e.Setup(); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if len(h.registeredEnvs) != 1 {
		t.Fatalf("registered environments = %d, want 1", len(h.registeredEnvs))
	}
	assertCAMEnvironmentSpec(t, h.registeredEnvs[0])

	if _, err := e.finishCAMAction(); err != nil {
		t.Fatalf("finishCAMAction: %v", err)
	}
	if h.exitedEnv != 1 {
		t.Errorf("ExitParallelEnvironment count = %d, want 1", h.exitedEnv)
	}

	envEv, _ := json.Marshal(wire.EnvironmentChangedEvent{Type: wire.EventEnvironmentChanged, ID: CAMEnvironmentID})
	e.Notify(envEv)
	h.waitForCall(t, wire.MethodStatusSetText)
	waitSimIdle(t, e)
}

func assertCAMEnvironmentSpec(t *testing.T, env wire.EnvironmentSpec) {
	t.Helper()
	if env.ID != CAMEnvironmentID || env.DisplayName != "CAM Manufacturing" || env.ExitLabel != "Finish CAM" {
		t.Errorf("environment metadata = %+v", env)
	}
	if len(env.Ribbons) != 2 || env.Ribbons[0] != types.PartRibbon || env.Ribbons[1] != types.AssemblyRibbon {
		t.Errorf("environment ribbons = %v, want [part, assembly]", env.Ribbons)
	}
	if env.Layout == nil || env.Layout.LeftBrowserPaneID != CAMBrowserPaneID {
		t.Fatalf("environment layout missing left browser pane: %+v", env.Layout)
	}
	if len(env.Layout.RightWindowIDs) != 1 || env.Layout.RightWindowIDs[0] != CAMPanelID || env.Layout.RightWidthPx != InspectorPreferredWidth {
		t.Errorf("right dock layout = %+v", env.Layout)
	}
	if len(env.Layout.BottomWindowIDs) != 1 || env.Layout.BottomWindowIDs[0] != SimPanelID || env.Layout.BottomHeightPx != SimulatorPreferredHeight {
		t.Errorf("bottom dock layout = %+v", env.Layout)
	}
}

// TestCausalPanelsAndPopupMenus verifies the 6 causal CAM panels and 4 PopupControl flyouts.
func TestCausalPanelsAndPopupMenus(t *testing.T) {
	h := &recordingHost{}
	if err := NewEngine(h).RegisterCommands(); err != nil {
		t.Fatalf("RegisterCommands: %v", err)
	}
	panels := map[string]bool{}
	popups := map[string][]string{}
	for _, c := range h.createdCmds {
		if c.Placement == types.PlacementRibbon {
			panels[c.Category] = true
		}
		if c.Kind == types.PopupControl {
			popups[c.ID] = c.Items
		}
	}
	for _, wantPanel := range []string{PanelSetup, Panel25DMilling, PanelHoles, Panel3DAndTools, PanelVerifyAndPost, PanelExit} {
		if !panels[wantPanel] {
			t.Errorf("missing causal ribbon panel %q (got %v)", wantPanel, panels)
		}
	}
	for _, popupID := range []string{SecondaryMillingPopupID, SecondaryHolesPopupID, DressupsPopupID, ProbingPopupID} {
		if len(popups[popupID]) == 0 {
			t.Errorf("PopupControl %q missing child items", popupID)
		}
	}
}

// TestStrictOnePlusOnePlusOneConsolidation exercises every UI surface and proves CAM never registers
// more than 1 Left BrowserPane, 1 Right Dock window, 1 Bottom Dock window, and 2 centered Modals.
func TestStrictOnePlusOnePlusOneConsolidation(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	job := twoOpJob()
	e.lastJob = job
	e.lastGCode = simProgram

	exerciseAllCAMSurfaces(t, e, job)

	dockIDs := map[string]types.DockingState{}
	for _, w := range h.dockWindows {
		dockIDs[w.ID] = w.Dock
	}
	if len(dockIDs) != 2 || dockIDs[CAMPanelID] != types.DockRight || dockIDs[SimPanelID] != types.DockBottom {
		t.Fatalf("dockable windows = %v, want strictly {%s: DockRight, %s: DockBottom}", dockIDs, CAMPanelID, SimPanelID)
	}
	for _, p := range h.browserPanes {
		if p.ID != CAMBrowserPaneID {
			t.Errorf("unexpected browser pane %q", p.ID)
		}
	}
	modalIDs := map[string]bool{}
	for _, m := range h.modals {
		modalIDs[m.ID] = true
	}
	if len(modalIDs) != 2 || !modalIDs[NewJobDialogID] || !modalIDs[ToolsBrowserID] {
		t.Errorf("modals = %v, want {%s, %s}", modalIDs, NewJobDialogID, ToolsBrowserID)
	}
}

func exerciseAllCAMSurfaces(t *testing.T, e *Engine, job *Job) {
	t.Helper()
	if err := e.Setup(); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	_, _ = e.ShowPanel()
	_, _ = e.ShowJobEditWindow()
	_, _ = e.ShowOperationEditor(job, 0)
	_, _ = e.ShowModelSelectDialog()
	_, _ = e.ShowToolControllerEditor(0)
	_, _ = e.ShowOperationsBrowser(job)
	_, _ = e.ShowNewJobDialog()
	_, _ = e.ShowToolLibraryModal()
	_, _ = e.simulateAction()
}

// TestBreadcrumbThreeLevelNavigation verifies Job -> Operation -> Tool Controller breadcrumb
// drill-down and ancestor click navigation via EventPanelBreadcrumbClicked.
func TestBreadcrumbThreeLevelNavigation(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	job := twoOpJob()
	if _, err := e.ShowOperationEditor(job, 0); err != nil {
		t.Fatalf("ShowOperationEditor: %v", err)
	}
	if _, err := e.showToolEditAction(); err != nil {
		t.Fatalf("showToolEditAction: %v", err)
	}
	win, _ := lastDock(h, CAMPanelID)
	if len(win.Breadcrumbs) != 3 || win.Breadcrumbs[0].ID != "job" || win.Breadcrumbs[1].ID != "op:0" || win.Breadcrumbs[2].ID != "tool:0" {
		t.Fatalf("3-level breadcrumbs = %+v, want [job, op:0, tool:0]", win.Breadcrumbs)
	}

	clickBreadcrumb(t, e, h, "op:0")
	if e.currentInspectorMode() != InspectorModeOperation {
		t.Errorf("after clicking op:0 mode = %q, want %q", e.currentInspectorMode(), InspectorModeOperation)
	}
	clickBreadcrumb(t, e, h, "job")
	if e.currentInspectorMode() != InspectorModeJob {
		t.Errorf("after clicking job mode = %q, want %q", e.currentInspectorMode(), InspectorModeJob)
	}
}

func clickBreadcrumb(t *testing.T, e *Engine, h *recordingHost, crumbID string) {
	t.Helper()
	before := h.callCount()
	ev, _ := json.Marshal(wire.PanelBreadcrumbClickedEvent{
		Type: wire.EventPanelBreadcrumbClicked, WindowId: CAMPanelID, BreadcrumbId: crumbID,
	})
	e.Notify(ev)
	waitSimIdle(t, e)
	if h.callCount() <= before {
		h.waitForCall(t, wire.MethodStatusSetText)
		waitSimIdle(t, e)
	}
}

// TestBrowserTreeStatusBadgesVisibilityAndSync verifies Valid/Dirty/Suppressed badges, nested
// dress-up child nodes, eye-icon visibility toggles, and selection syncing to the Right Inspector.
func TestBrowserTreeStatusBadgesVisibilityAndSync(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	if _, err := e.RunProfileJobOnHost(0); err != nil {
		t.Fatalf("RunProfileJobOnHost: %v", err)
	}
	if _, err := e.addTabsAction(); err != nil {
		t.Fatalf("addTabsAction: %v", err)
	}
	pane := h.browserPanes[len(h.browserPanes)-1]
	op0, ok := findNode(pane.Nodes, "op:0")
	if !ok || op0.Status != types.BrowserStatusStale || op0.BadgeText != "Dirty" {
		t.Errorf("mutated op0 status/badge = %q/%q, want stale/Dirty", op0.Status, op0.BadgeText)
	}
	if _, hasDressup := findNode(pane.Nodes, "op:0:dressup:0"); !hasDressup {
		t.Error("expected nested op:0:dressup:0 child node under op:0")
	}

	if _, err := e.regenerateAction(); err != nil {
		t.Fatalf("regenerateAction: %v", err)
	}
	pane = h.browserPanes[len(h.browserPanes)-1]
	op0, _ = findNode(pane.Nodes, "op:0")
	if op0.Status != types.BrowserStatusValid || op0.BadgeText != "" {
		t.Errorf("regenerated op0 status/badge = %q/%q, want valid/empty", op0.Status, op0.BadgeText)
	}

	verifyBrowserVisibilityAndSelectionEvents(t, e, h)
}

func verifyBrowserVisibilityAndSelectionEvents(t *testing.T, e *Engine, h *recordingHost) {
	t.Helper()
	visEv, _ := json.Marshal(wire.BrowserNodeEvent{
		Type: wire.EventBrowserNode, Pane: CAMBrowserPaneID, Node: "op:0", Gesture: "visibility",
	})
	e.Notify(visEv)
	h.waitForCall(t, wire.MethodStatusSetText)
	waitSimIdle(t, e)
	pane := h.browserPanes[len(h.browserPanes)-1]
	op0, _ := findNode(pane.Nodes, "op:0")
	if op0.Status != types.BrowserStatusSuppressed || op0.Visible == nil || *op0.Visible {
		t.Errorf("suppressed op0 = %+v", op0)
	}

	stockEv, _ := json.Marshal(wire.BrowserNodeEvent{
		Type: wire.EventBrowserNode, Pane: CAMBrowserPaneID, Node: "stock", Gesture: "visibility",
	})
	e.Notify(stockEv)
	waitSimIdle(t, e)

	selEv, _ := json.Marshal(wire.BrowserNodeEvent{
		Type: wire.EventBrowserNode, Pane: CAMBrowserPaneID, Node: "tool:0", Gesture: "select",
	})
	e.Notify(selEv)
	waitSimIdle(t, e)
	if e.currentInspectorMode() != InspectorModeToolController {
		t.Errorf("selecting tool:0 in tree should switch inspector to tool mode, got %q", e.currentInspectorMode())
	}
}

// TestToolLibraryModalTableAndRowRemoval verifies the centered Tool Library modal uses a PanelTable,
// updates in place on Add/Remove, and handles row selection + Import/Export file dialogs.
func TestToolLibraryModalTableAndRowRemoval(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.lastJob = twoOpJob()
	if _, err := e.ShowToolLibraryModal(); err != nil {
		t.Fatalf("ShowToolLibraryModal: %v", err)
	}
	modal := h.modals[len(h.modals)-1]
	table, ok := findControl(modal.Controls, func(c wire.PanelControlSpec) bool {
		return c.Kind == types.PanelTable && c.ID == "tool_table"
	})
	if !ok || len(table.TableColumns) != 7 || len(table.TableRows) != len(e.jobTools()) {
		t.Fatalf("tool library table = %+v", table)
	}

	selEv, _ := json.Marshal(wire.PanelValueChangedEvent{
		Type: wire.EventPanelValueChanged, WindowId: ToolsBrowserID, ControlId: "tool_table", Value: "tool:1",
	})
	e.Notify(selEv)
	if e.editingTool != 1 {
		t.Errorf("editingTool = %d, want 1", e.editingTool)
	}
	before := len(e.library.Tools)
	if _, err := e.removeToolAction(); err != nil {
		t.Fatalf("removeToolAction: %v", err)
	}
	if len(e.library.Tools) != before-1 {
		t.Errorf("library count = %d, want %d", len(e.library.Tools), before-1)
	}

	path := filepath.Join(t.TempDir(), "lib.json")
	e.exportTools(path)
	exportCount := h.callCount()
	exportEv, _ := json.Marshal(wire.FileDialogChosenEvent{
		Type: wire.EventFileDialogChosen, ID: ToolsImportDialogID, Paths: []string{path},
	})
	e.Notify(exportEv)
	for h.callCount() < exportCount+4 {
		h.waitForCall(t, wire.MethodStatusSetText)
	}

	closeEv, _ := json.Marshal(wire.ModalDialogClosedEvent{
		Type: wire.EventModalDialogClosed, ID: ToolsBrowserID, Accepted: true,
	})
	e.Notify(closeEv)
	waitSimIdle(t, e)
}

// TestSemanticViewportColorRolesAndFallbacks verifies all 5 semantic OverlayColorRoles and their
// exact fallback RGB hex values (#22C55E, #F59E0B, #38BDF8, #F43F5E, #F59E0B) are emitted.
func TestSemanticViewportColorRolesAndFallbacks(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	if _, err := e.RunMillFaceJobOnHost(0); err != nil {
		t.Fatalf("RunMillFaceJobOnHost: %v", err)
	}
	wantRoles := map[string]struct {
		role  types.OverlayColorRole
		color []float32
	}{
		ToolpathOverlayID: {types.OverlayRoleToolpathFeed, feedFallbackColor(1)},
		LeadOverlayID:     {types.OverlayRoleToolpathLead, leadFallbackColor(1)},
		RetractOverlayID:  {types.OverlayRoleToolpathRetract, retractFallbackColor(1)},
		RapidOverlayID:    {types.OverlayRoleToolpathRapid, rapidFallbackColor(1)},
		StockOverlayID:    {types.OverlayRoleStock, stockFallbackColor(1)},
	}
	for id, want := range wantRoles {
		prim, ok := lastGraphicPrimitive(h, id)
		if !ok {
			t.Errorf("expected persistent graphic %q to be emitted", id)
			continue
		}
		if prim.ColorRole != want.role || !colorEq(prim.Color, want.color) {
			t.Errorf("%s role/color = %q/%v, want %q/%v", id, prim.ColorRole, prim.Color, want.role, want.color)
		}
	}
}

func lastGraphicPrimitive(h *recordingHost, id string) (wire.GraphicsPrimitive, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := len(h.graphicsArgs) - 1; i >= 0; i-- {
		a := h.graphicsArgs[i]
		if a.ClientId == id && len(a.Nodes) > 0 && len(a.Nodes[0].Primitives) > 0 {
			return a.Nodes[0].Primitives[0], true
		}
	}
	return wire.GraphicsPrimitive{}, false
}

// TestAllInspectorUnitsExplicit checks every PanelValueEditor/PanelReadout across Job, Operation,
// Dress-up, and Tool Controller inspector modes carries an explicit engineering unit.
func TestAllInspectorUnitsExplicit(t *testing.T) {
	allowed := map[string]bool{"mm": true, "mm/min": true, "rpm": true, "s": true, "deg": true}
	h := &recordingHost{}
	e := NewEngine(h)
	prof := &ProfileOp{OpBase: OpBase{OpLabel: "Profile", IsActive: true}, Side: gen.SideOutside}
	prof.AppendDressup(NewDogboneDressup("dogbone", 2, 0.78, "left"))
	prof.AppendDressup(NewRampDressup(4, 0.26))
	job := &Job{Operations: []Operation{
		prof,
		&DrillingOp{OpBase: OpBase{OpLabel: "Drill", IsActive: true}},
		&ProbeOp{OpBase: OpBase{OpLabel: "Probe", IsActive: true}},
		&ChamferOp{OpBase: OpBase{OpLabel: "Chamfer", IsActive: true}},
	}}
	_, _ = e.ShowJobEditWindow()
	for i := range job.Operations {
		_, _ = e.ShowOperationEditor(job, i)
	}
	_, _ = e.ShowToolControllerEditor(0)

	seenUnits := map[string]bool{}
	for _, w := range h.dockWindows {
		collectUnits(t, w.Controls, allowed, seenUnits)
	}
	for unit := range allowed {
		if !seenUnits[unit] {
			t.Errorf("expected unit %q to appear across inspector views; saw %v", unit, seenUnits)
		}
	}
}

func collectUnits(t *testing.T, controls []wire.PanelControlSpec, allowed, seen map[string]bool) {
	t.Helper()
	for _, c := range controls {
		if c.Kind == types.PanelValueEditor || c.Kind == types.PanelReadout {
			if !allowed[c.Unit] {
				t.Errorf("control %q (%v) carries unexpected/empty unit %q", c.ID, c.Kind, c.Unit)
			}
			seen[c.Unit] = true
		}
		collectUnits(t, c.Children, allowed, seen)
	}
}

// TestInspectorEditRoutingAndCancelFlows covers routeInspectorEdit across modes, browser context
// menus, stock-method switching, and cancel/close return flows.
func TestInspectorEditRoutingAndCancelFlows(t *testing.T) {
	h := &recordingHost{}
	e := NewEngine(h)
	e.lastJob = twoOpJob()

	e.routeInspectorEdit("stock_method", StockBox)
	waitSimIdle(t, e)
	e.routeInspectorEdit("stock_box_l", "80 mm")
	e.routeInspectorEdit("stock_box_w", "60 mm")
	e.routeInspectorEdit("stock_box_h", "25 mm")
	_, _ = e.ShowJobEditWindow()

	e.stockMethod = StockExisting
	_, _ = e.ShowJobEditWindow()

	_, _ = e.ShowModelSelectDialog()
	e.routeInspectorEdit("ms_model_0", "true")
	_, _ = e.cancelModelSelectAction()

	_, _ = e.ShowToolControllerEditor(0)
	e.routeInspectorEdit("tc_hfeed", "450 mm/min")
	e.routeInspectorEdit("tc_vfeed", "150 mm/min")
	e.routeInspectorEdit("tc_hrapid", "3000 mm/min")
	e.routeInspectorEdit("tc_vrapid", "1500 mm/min")
	e.routeInspectorEdit("tc_spinup", "1.5 s")
	_, _ = e.closeToolEditAction()

	_, _ = e.cancelNewJobAction()
	e.browserMenu("job", "edit")
	waitSimIdle(t, e)
	e.browserMenu("op:0", "edit")
	waitSimIdle(t, e)
	e.browserDoubleClick("tools")
	waitSimIdle(t, e)
}

// TestAllDressupParametersRoundTrip exercises Parameters and WithParameter across all 5 dress-ups.
func TestAllDressupParametersRoundTrip(t *testing.T) {
	cases := []struct {
		dressup DressupEditable
		id, val string
	}{
		{NewTagsDressup(4, 3, 1), "height", "2.5 mm"},
		{NewDogboneDressup("dogbone", 2, 0.78, "left"), "minAngle", "30 deg"},
		{NewRampDressup(4, 0.26), "angle", "12 deg"},
		{NewHelicalRampDressup(3, 1), "pitch", "1.5 mm"},
		{NewLeadInOutDressup(2, "left"), "radius", "3 mm"},
	}
	for _, tc := range cases {
		if len(tc.dressup.Parameters()) == 0 {
			t.Errorf("%T returned no parameters", tc.dressup)
		}
		updated := tc.dressup.WithParameter(tc.id, tc.val)
		if updated == nil {
			t.Errorf("%T.WithParameter(%q, %q) returned nil", tc.dressup, tc.id, tc.val)
		}
	}
}

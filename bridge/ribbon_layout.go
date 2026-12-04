// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

const (
	// CAMEnvironmentID is the reverse-DNS identifier for the Tier 4 CAM Parallel Environment.
	CAMEnvironmentID = "com.oblikovati.cam.env"

	// camRibbonTab is the contextual ribbon tab activated inside the CAM Parallel Environment.
	camRibbonTab = "CAM"

	// Causal 6-panel CAM ribbon progression: Setup -> 2.5D Milling -> Holes -> 3D & Tools -> Verify & Post -> Exit.
	PanelSetup         = "Setup"
	Panel25DMilling    = "2.5D Milling"
	PanelHoles         = "Holes"
	Panel3DAndTools    = "3D & Tools"
	PanelVerifyAndPost = "Verify & Post"
	PanelExit          = "Exit"
)

type camRibbonSpot struct {
	panel string
	icon  string
	style types.ButtonStyle
	kind  types.ControlKind
	items []string
}

// camDocumentRibbons returns the document ribbons where CAM Manufacturing is available.
func camDocumentRibbons() []types.RibbonKey {
	return []types.RibbonKey{types.PartRibbon, types.AssemblyRibbon}
}

// camWorkspaceLayoutSpec declares the strict 1 + 1 + 1 dock layout for the CAM workbench.
func camWorkspaceLayoutSpec() *wire.WorkspaceLayoutSpec {
	return &wire.WorkspaceLayoutSpec{
		EnvironmentID:     CAMEnvironmentID,
		LeftBrowserPaneID: CAMBrowserPaneID,
		LeftWidthPx:       260,
		RightWindowIDs:    []string{CAMPanelID},
		RightActiveID:     CAMPanelID,
		RightWidthPx:      InspectorPreferredWidth,
		BottomWindowIDs:   []string{SimPanelID},
		BottomHeightPx:    SimulatorPreferredHeight,
	}
}

// camEnvironmentSpec builds the Tier 4 Parallel Environment specification registered with the host.
func camEnvironmentSpec() wire.EnvironmentSpec {
	return wire.EnvironmentSpec{
		ID:           CAMEnvironmentID,
		DisplayName:  "CAM Manufacturing",
		Description:  "2.5D and 3D CNC toolpath generation, touch probing, simulation, and G-code post-processing.",
		ExitLabel:    "Finish CAM",
		IconSVG:      iconSVG("cmd-cam-pocket-32"),
		IconSmallSVG: iconSVG("cmd-cam-tree-16"),
		Ribbons:      camDocumentRibbons(),
		Layout:       camWorkspaceLayoutSpec(),
	}
}

// RegisterEnvironment registers the CAM Manufacturing Parallel Environment with the host UI.
//
//	err := eng.RegisterEnvironment()
func (e *Engine) RegisterEnvironment() error {
	if _, err := e.api.UI().RegisterParallelEnvironment(camEnvironmentSpec()); err != nil {
		return fmt.Errorf("register parallel environment %s: %w", CAMEnvironmentID, err)
	}
	return nil
}

// finishCAMAction exits the CAM Manufacturing Parallel Environment back to the base modeling tab.
func (e *Engine) finishCAMAction() (*JobResult, error) {
	if _, err := e.api.UI().ExitParallelEnvironment(); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: exited CAM Manufacturing environment."}, nil
}

// camRibbonSpots maps visible top-level ribbon controls across the 6 causal CAM panels.
var camRibbonSpots = map[string]camRibbonSpot{
	// 1. Setup
	NewJobCommandID:          {panel: PanelSetup, icon: "cmd-cam-newjob-32", style: types.LargeIconButton},
	ShowPanelCommandID:       {panel: PanelSetup, icon: "cmd-cam-tree-16", style: types.SmallIconButton},
	ShowBrowserTreeCommandID: {panel: PanelSetup, icon: "cmd-cam-tree-16", style: types.SmallIconButton},
	SaveJobCommandID:         {panel: PanelSetup, icon: "cmd-cam-tree-16", style: types.SmallIconButton},
	LoadJobCommandID:         {panel: PanelSetup, icon: "cmd-cam-tree-16", style: types.SmallIconButton},

	// 2. 2.5D Milling
	GenerateMillFaceCommandID: {panel: Panel25DMilling, icon: "cmd-cam-face-32", style: types.LargeIconButton},
	GenerateAdaptiveCommandID: {panel: Panel25DMilling, icon: "cmd-cam-adaptive-32", style: types.LargeIconButton},
	GeneratePocketCommandID:   {panel: Panel25DMilling, icon: "cmd-cam-pocket-32", style: types.LargeIconButton},
	GenerateProfileCommandID:  {panel: Panel25DMilling, icon: "cmd-cam-profile-32", style: types.LargeIconButton},
	GenerateSlotCommandID:     {panel: Panel25DMilling, icon: "cmd-cam-slot-32", style: types.LargeIconButton},
	SecondaryMillingPopupID: {
		panel: Panel25DMilling, icon: "cmd-cam-rest-16", style: types.SmallIconButton,
		kind: types.PopupControl, items: []string{
			GenerateRestCommandID, GenerateTrochoidalCommandID,
			GenerateChamferCommandID, GenerateEngraveCommandID, GenerateVCarveCommandID,
		},
	},
	DressupsPopupID: {
		panel: Panel25DMilling, icon: "cmd-cam-dogbone-16", style: types.SmallIconButton,
		kind: types.PopupControl, items: []string{
			AddTabsCommandID, AddDogboneCommandID, AddRampCommandID,
			AddLeadInOutCommandID, AddHelicalRampCommandID, ClearDressupsCommandID,
		},
	},

	// 3. Holes
	GenerateJobCommandID:   {panel: PanelHoles, icon: "cmd-cam-drill-32", style: types.LargeIconButton},
	GenerateHelixCommandID: {panel: PanelHoles, icon: "cmd-cam-helix-32", style: types.LargeIconButton},
	SecondaryHolesPopupID: {
		panel: PanelHoles, icon: "cmd-cam-cbore-16", style: types.SmallIconButton,
		kind: types.PopupControl, items: []string{
			GenerateCounterboreCommandID, GenerateCountersinkCommandID,
			GenerateTappingCommandID, GenerateThreadMillCommandID,
		},
	},

	// 4. 3D & Tools
	GenerateSurfaceCommandID:    {panel: Panel3DAndTools, icon: "cmd-cam-surface-32", style: types.LargeIconButton},
	GenerateWaterlineCommandID:  {panel: Panel3DAndTools, icon: "cmd-cam-waterline-32", style: types.LargeIconButton},
	GenerateCrosshatchCommandID: {panel: Panel3DAndTools, icon: "cmd-cam-crosshatch-16", style: types.SmallIconButton},
	ShowToolsCommandID:          {panel: Panel3DAndTools, icon: "cmd-cam-tools-16", style: types.SmallIconButton},
	RegenerateCommandID:         {panel: Panel3DAndTools, icon: "cmd-cam-regen-16", style: types.SmallIconButton},

	// 5. Verify & Post
	ProbingPopupID: {
		panel: PanelVerifyAndPost, icon: "cmd-cam-probe-32", style: types.LargeIconButton,
		kind: types.PopupControl, items: []string{
			GenerateProbeCommandID, GenerateBoreProbeCommandID,
			GenerateBossProbeCommandID, GenerateToolProbeCommandID,
		},
	},
	SimulateCommandID:    {panel: PanelVerifyAndPost, icon: "cmd-cam-simulate-32", style: types.LargeIconButton},
	GenerateAllCommandID: {panel: PanelVerifyAndPost, icon: "cmd-cam-regen-16", style: types.SmallIconButton},
	SaveGCodeCommandID:   {panel: PanelVerifyAndPost, icon: "cmd-cam-post-32", style: types.LargeIconButton},

	// 6. Exit
	FinishCAMCommandID: {panel: PanelExit, icon: "cmd-finish-cam-32", style: types.LargeIconButton},
}

// popupItemIcons maps flyout child commands (PlacementPopupItem) to their Pure SVG 1.1 glyphs.
var popupItemIcons = map[string]string{
	GenerateRestCommandID:        "cmd-cam-rest-16",
	GenerateTrochoidalCommandID:  "cmd-cam-trochoid-16",
	GenerateChamferCommandID:     "cmd-cam-chamfer-16",
	GenerateEngraveCommandID:     "cmd-cam-chamfer-16",
	GenerateVCarveCommandID:      "cmd-cam-chamfer-16",
	AddTabsCommandID:             "cmd-cam-tabs-16",
	AddDogboneCommandID:          "cmd-cam-dogbone-16",
	AddRampCommandID:             "cmd-cam-leadin-16",
	AddLeadInOutCommandID:        "cmd-cam-leadin-16",
	AddHelicalRampCommandID:      "cmd-cam-leadin-16",
	ClearDressupsCommandID:       "cmd-cam-regen-16",
	GenerateCounterboreCommandID: "cmd-cam-cbore-16",
	GenerateCountersinkCommandID: "cmd-cam-cbore-16",
	GenerateTappingCommandID:     "cmd-cam-tap-16",
	GenerateThreadMillCommandID:  "cmd-cam-tap-16",
	GenerateProbeCommandID:       "cmd-cam-probe-32",
	GenerateBoreProbeCommandID:   "cmd-cam-probe-32",
	GenerateBossProbeCommandID:   "cmd-cam-probe-32",
	GenerateToolProbeCommandID:   "cmd-cam-probe-32",
}

// panelActionCommands lists internal dialog, inspector, tree, and simulator helper commands
// scoped with PlacementPanelAction so they never spill onto ribbon panels.
var panelActionCommands = map[string]bool{
	CreateJobCommandID:         true,
	CancelNewJobCommandID:      true,
	ModelSelectCommandID:       true,
	ModelSelectApplyCommandID:  true,
	ModelSelectCancelCommandID: true,
	ToolEditCommandID:          true,
	ToolEditCloseCommandID:     true,
	EditOperationCommandID:     true,
	ShowOperationsCommandID:    true,
	ToggleOpCommandID:          true,
	MoveOpUpCommandID:          true,
	MoveOpDownCommandID:        true,
	DeleteOpCommandID:          true,
	DuplicateOpCommandID:       true,
	AddCustomOpCommandID:       true,
	AddEndmillCommandID:        true,
	AddDrillCommandID:          true,
	AddBallnoseCommandID:       true,
	RemoveToolCommandID:        true,
	ExportToolsCommandID:       true,
	ImportToolsCommandID:       true,
	PreviewProfileCommandID:    true,
	ClearPreviewCommandID:      true,
	SimPlayPauseCommandID:      true,
	SimStepCommandID:           true,
	SimResetCommandID:          true,
	SimCloseCommandID:          true,
}

// commandArgs builds wire.CreateCommandArgs for a CAM command according to its placement tier.
func commandArgs(id, name, tip string) wire.CreateCommandArgs {
	if panelActionCommands[id] {
		return panelActionCommandArgs(id, name, tip)
	}
	if iconKey, isPopupItem := popupItemIcons[id]; isPopupItem {
		return popupItemCommandArgs(id, name, tip, iconKey)
	}
	return ribbonCommandArgs(id, name, tip, camRibbonSpots[id])
}

func panelActionCommandArgs(id, name, tip string) wire.CreateCommandArgs {
	return wire.CreateCommandArgs{
		ID:            id,
		DisplayName:   name,
		TooltipTitle:  name,
		Tooltip:       tip,
		Placement:     types.PlacementPanelAction,
		EnvironmentID: CAMEnvironmentID,
	}
}

func popupItemCommandArgs(id, name, tip, iconKey string) wire.CreateCommandArgs {
	svg := iconSVG(iconKey)
	return wire.CreateCommandArgs{
		ID:            id,
		DisplayName:   name,
		TooltipTitle:  name,
		Tooltip:       tip,
		Ribbon:        types.PartRibbon,
		Ribbons:       camDocumentRibbons(),
		EnvironmentID: CAMEnvironmentID,
		Placement:     types.PlacementPopupItem,
		ButtonStyle:   types.SmallIconButton,
		IconSVG:       svg,
		IconSmallSVG:  svg,
	}
}

func ribbonCommandArgs(id, name, tip string, spot camRibbonSpot) wire.CreateCommandArgs {
	svg := iconSVG(spot.icon)
	args := wire.CreateCommandArgs{
		ID:            id,
		DisplayName:   name,
		TooltipTitle:  name,
		Tooltip:       tip,
		Ribbon:        types.PartRibbon,
		Ribbons:       camDocumentRibbons(),
		EnvironmentID: CAMEnvironmentID,
		Tab:           camRibbonTab,
		Category:      spot.panel,
		Placement:     types.PlacementRibbon,
		ButtonStyle:   spot.style,
		Kind:          spot.kind,
		Items:         spot.items,
		IconSVG:       svg,
	}
	if spot.style == types.SmallIconButton {
		args.IconSmallSVG = svg
	}
	return args
}

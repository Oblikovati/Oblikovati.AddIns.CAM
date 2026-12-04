// SPDX-License-Identifier: GPL-2.0-only

package bridge

// CAM command IDs registered with the host. All existing CAM.* identifiers remain stable so
// saved scripts, MCP automation, and tests continue executing every operation and helper action.
const (
	GenerateJobCommandID         = "CAM.GenerateJob"
	GenerateProfileCommandID     = "CAM.GenerateProfile"
	GeneratePocketCommandID      = "CAM.GeneratePocket"
	GenerateAdaptiveCommandID    = "CAM.GenerateAdaptive"
	GenerateRestCommandID        = "CAM.GenerateRest"
	GenerateTrochoidalCommandID  = "CAM.GenerateTrochoidal"
	GenerateSlotCommandID        = "CAM.GenerateSlot"
	GenerateProbeCommandID       = "CAM.GenerateProbe"
	GenerateBoreProbeCommandID   = "CAM.GenerateBoreProbe"
	GenerateBossProbeCommandID   = "CAM.GenerateBossProbe"
	GenerateToolProbeCommandID   = "CAM.GenerateToolProbe"
	GenerateHelixCommandID       = "CAM.GenerateHelix"
	GenerateThreadMillCommandID  = "CAM.GenerateThreadMill"
	GenerateCounterboreCommandID = "CAM.GenerateCounterbore"
	GenerateTappingCommandID     = "CAM.GenerateTapping"
	GenerateCountersinkCommandID = "CAM.GenerateCountersink"
	GenerateMillFaceCommandID    = "CAM.GenerateMillFace"
	GenerateEngraveCommandID     = "CAM.GenerateEngrave"
	GenerateChamferCommandID     = "CAM.GenerateChamfer"
	GenerateVCarveCommandID      = "CAM.GenerateVCarve"
	GenerateSurfaceCommandID     = "CAM.GenerateSurface"
	GenerateCrosshatchCommandID  = "CAM.GenerateCrosshatch"
	GenerateWaterlineCommandID   = "CAM.GenerateWaterline"
	GenerateAllCommandID         = "CAM.GenerateAll"
	PreviewProfileCommandID      = "CAM.PreviewProfile"
	ClearPreviewCommandID        = "CAM.ClearPreview"
	ShowOperationsCommandID      = "CAM.ShowOperations"
	EditOperationCommandID       = "CAM.EditOperation"
	RegenerateCommandID          = "CAM.RegenerateJob"
	ToggleOpCommandID            = "CAM.ToggleOperation"
	MoveOpUpCommandID            = "CAM.MoveOperationUp"
	MoveOpDownCommandID          = "CAM.MoveOperationDown"
	DeleteOpCommandID            = "CAM.DeleteOperation"
	DuplicateOpCommandID         = "CAM.DuplicateOperation"
	AddCustomOpCommandID         = "CAM.AddCustomOperation"
	AddTabsCommandID             = "CAM.AddTabs"
	AddDogboneCommandID          = "CAM.AddDogbone"
	AddRampCommandID             = "CAM.AddRamp"
	AddLeadInOutCommandID        = "CAM.AddLeadInOut"
	AddHelicalRampCommandID      = "CAM.AddHelicalRamp"
	ClearDressupsCommandID       = "CAM.ClearDressups"
	ShowPanelCommandID           = "CAM.ShowPanel"
	ShowToolsCommandID           = "CAM.ShowTools"
	AddEndmillCommandID          = "CAM.AddEndmill"
	AddDrillCommandID            = "CAM.AddDrill"
	AddBallnoseCommandID         = "CAM.AddBallnose"
	RemoveToolCommandID          = "CAM.RemoveTool"
	ExportToolsCommandID         = "CAM.ExportTools"
	ImportToolsCommandID         = "CAM.ImportTools"
	SaveJobCommandID             = "CAM.SaveJob"
	LoadJobCommandID             = "CAM.LoadJob"
	SaveGCodeCommandID           = "CAM.SaveGCode"
	NewJobCommandID              = "CAM.NewJob"
	CreateJobCommandID           = "CAM.CreateJob"
	CancelNewJobCommandID        = "CAM.CancelNewJob"
	ShowBrowserTreeCommandID     = "CAM.ShowTree"
	ModelSelectCommandID         = "CAM.EditModel"
	ModelSelectApplyCommandID    = "CAM.ModelSelectApply"
	ModelSelectCancelCommandID   = "CAM.ModelSelectCancel"
	ToolEditCommandID            = "CAM.EditToolController"
	ToolEditCloseCommandID       = "CAM.CloseToolEditor"
	SimulateCommandID            = "CAM.Simulate"
	SimPlayPauseCommandID        = "CAM.SimPlayPause"
	SimStepCommandID             = "CAM.SimStep"
	SimResetCommandID            = "CAM.SimReset"
	SimCloseCommandID            = "CAM.SimClose"
	FinishCAMCommandID           = "CAM.FinishCAM"

	// Flyout PopupControl parent commands on the causal 6-panel CAM ribbon.
	SecondaryMillingPopupID = "CAM.SecondaryMilling"
	SecondaryHolesPopupID   = "CAM.SecondaryHoles"
	DressupsPopupID         = "CAM.DressupsMenu"
	ProbingPopupID          = "CAM.ProbingMenu"
)

type camCommandDef struct {
	id, name, tip string
}

// camCommands lists every command registered by the CAM add-in.
var camCommands = []camCommandDef{
	{NewJobCommandID, "New Job", "Create a new CAM job: choose model solids, template, and document units."},
	{ShowPanelCommandID, "CAM Inspector", "Open the unified Right Dock CAM Inspector."},
	{ShowBrowserTreeCommandID, "CAM Tree", "Refresh the CAM Job tree in the left browser pane."},
	{SaveJobCommandID, "Save CAM Job", "Persist the CAM job into the active document."},
	{LoadJobCommandID, "Load CAM Job", "Load the CAM job stored in the active document."},

	{GenerateMillFaceCommandID, "Face", "Machine the top of the stock over the part outline."},
	{GenerateAdaptiveCommandID, "Adaptive", "Clear the part outline region with a constant-engagement spiral."},
	{GeneratePocketCommandID, "Pocket", "Clear the part outline region with concentric offset passes."},
	{GenerateProfileCommandID, "Profile", "Contour the part outline with cutter compensation."},
	{GenerateSlotCommandID, "Slot", "Cut a full-width channel centered on the part outline."},
	{SecondaryMillingPopupID, "Secondary Milling", "Rest machining, trochoidal milling, chamfering, engraving, and V-carving."},
	{GenerateRestCommandID, "Rest Machining", "Clear wall stock left behind by a larger roughing cutter."},
	{GenerateTrochoidalCommandID, "Trochoidal Milling", "Mill the outline with low-engagement trochoidal loops."},
	{GenerateChamferCommandID, "Chamfer / Deburr", "Break the part top edge with a V-tool chamfer pass."},
	{GenerateEngraveCommandID, "Engrave", "Engrave the part outline on the tool center."},
	{GenerateVCarveCommandID, "V-Carve", "Carve the outline region along its medial spine with a V-bit."},
	{DressupsPopupID, "Dress-Ups", "Add holding tabs, dogbone corner relief, ramps, or lead-in/out arcs."},
	{AddTabsCommandID, "Add Holding Tabs", "Add holding bridge tabs to the selected operation."},
	{AddDogboneCommandID, "Add Dogbone", "Add dogbone corner relief to the selected operation."},
	{AddRampCommandID, "Add Ramp Entry", "Replace straight plunges with a ramped descent."},
	{AddLeadInOutCommandID, "Add Lead In/Out", "Ease the cutter into and out of cuts with tangential arcs."},
	{AddHelicalRampCommandID, "Add Helical Ramp", "Replace straight plunges with a helical descent."},
	{ClearDressupsCommandID, "Clear Dressups", "Remove all dress-ups from the selected operation."},

	{GenerateJobCommandID, "Drill", "Detect cylindrical holes, generate drilling cycles, and post G-code."},
	{GenerateHelixCommandID, "Helix Bore", "Interpolate cylindrical holes wider than the cutter with a helix."},
	{SecondaryHolesPopupID, "Hole Operations", "Counterbore, countersink, rigid tapping, and thread milling."},
	{GenerateCounterboreCommandID, "Counterbore", "Spot-face a flat-bottom fastener recess at each hole top."},
	{GenerateCountersinkCommandID, "Countersink", "Cut a conical recess at each hole top for flat-head screws."},
	{GenerateTappingCommandID, "Rigid Tapping", "Cut internal threads with a synchronized tap cycle (G84/G74)."},
	{GenerateThreadMillCommandID, "Thread Mill", "Thread-mill detected holes by helical interpolation."},

	{GenerateSurfaceCommandID, "3D Parallel", "Finish 3D surfaces with parallel drop-cutter passes."},
	{GenerateWaterlineCommandID, "Waterline", "Finish steep 3D walls with constant-Z contour passes."},
	{GenerateCrosshatchCommandID, "Crosshatch", "Finish 3D surfaces with orthogonal dual-pass sets."},
	{ShowToolsCommandID, "Tool Library", "Open the centered Tool Library Manager modal."},
	{RegenerateCommandID, "Regenerate", "Re-run dirty operations and re-post the NC program."},

	{ProbingPopupID, "Probing", "Touch probing cycles (G38.2) for WCS origin, bores, bosses, and tool length."},
	{GenerateProbeCommandID, "Probe WCS", "Probe stock top and two edges to establish the work origin."},
	{GenerateBoreProbeCommandID, "Bore Probe", "Probe each hole wall in four directions to locate its center."},
	{GenerateBossProbeCommandID, "Boss Probe", "Probe outer walls inward from four sides to locate boss center."},
	{GenerateToolProbeCommandID, "Tool Length Probe", "Measure active cutter against the tool setter (G10 L1)."},
	{SimulateCommandID, "Simulate", "Open the Bottom Dock Toolpath Simulator for material or path playback."},
	{GenerateAllCommandID, "Generate All", "Generate a multi-operation program across drilling, profiling, and 3D finishing."},
	{SaveGCodeCommandID, "Post G-Code", "Export the posted NC program to a file."},

	{FinishCAMCommandID, "Finish CAM", "Exit the CAM Manufacturing environment and restore the modeling workspace."},

	// Panel, modal, tree, and simulator sub-actions (PlacementPanelAction — never shown on ribbon).
	{CreateJobCommandID, "Create Job", "Create a CAM job from the New Job modal selections."},
	{CancelNewJobCommandID, "Cancel New Job", "Dismiss the New Job modal without creating a job."},
	{ModelSelectCommandID, "Edit Model", "Switch the CAM Inspector to Model Selection."},
	{ModelSelectApplyCommandID, "Apply Model Selection", "Write selected solid bodies to the active CAM job."},
	{ModelSelectCancelCommandID, "Cancel Model Selection", "Return from Model Selection without modifying solids."},
	{ToolEditCommandID, "Edit Tool Controller", "Switch the CAM Inspector to the selected Tool Controller."},
	{ToolEditCloseCommandID, "Close Tool Editor", "Return from Tool Controller editing to the parent view."},
	{EditOperationCommandID, "Edit Operation", "Switch the CAM Inspector to the selected operation."},
	{ShowOperationsCommandID, "Show Operations", "Refresh the CAM Job tree and focus the CAM Inspector."},
	{ToggleOpCommandID, "Enable/Disable Operation", "Toggle whether the selected operation executes."},
	{MoveOpUpCommandID, "Move Operation Up", "Move the selected operation earlier in the workplan."},
	{MoveOpDownCommandID, "Move Operation Down", "Move the selected operation later in the workplan."},
	{DeleteOpCommandID, "Delete Operation", "Remove the selected operation from the job."},
	{DuplicateOpCommandID, "Duplicate Operation", "Insert a copy after the selected operation."},
	{AddCustomOpCommandID, "Add Custom Operation", "Insert a custom raw-G-code operation."},
	{AddEndmillCommandID, "Add End Mill", "Add an end mill to the tool library."},
	{AddDrillCommandID, "Add Drill", "Add a twist drill to the tool library."},
	{AddBallnoseCommandID, "Add Ball-nose", "Add a ball-nose cutter to the tool library."},
	{RemoveToolCommandID, "Remove Tool", "Remove the last added tool from the library."},
	{ExportToolsCommandID, "Export Tool Library", "Export the tool library JSON via the host file dialog."},
	{ImportToolsCommandID, "Import Tool Library", "Import a tool library JSON via the host file dialog."},
	{PreviewProfileCommandID, "Preview Profile", "Display a transient profile toolpath preview without posting."},
	{ClearPreviewCommandID, "Clear Preview", "Clear the transient toolpath preview overlay."},
	{SimPlayPauseCommandID, "Play/Pause", "Start or pause toolpath simulation playback."},
	{SimStepCommandID, "Step", "Advance toolpath simulation by one move."},
	{SimResetCommandID, "Reset", "Rewind toolpath simulation to the first move."},
	{SimCloseCommandID, "Close Simulator", "Stop simulation playback, clear overlays, and hide the bottom bar."},
}

// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"encoding/json"

	"oblikovati.org/api/wire"
)

type eventHeader struct {
	Type string `json:"type"`
}

// Notify receives raw JSON push events from the host and dispatches them. Outbound RPCs always
// run on a separate goroutine so the host session goroutine never deadlocks.
//
//	eng.Notify(rawEvent)
func (e *Engine) Notify(ev []byte) {
	var hdr eventHeader
	if json.Unmarshal(ev, &hdr) != nil {
		return
	}
	switch hdr.Type {
	case wire.EventCommandStarted:
		e.handleCommandStarted(ev)
	case wire.EventPanelValueChanged:
		e.handlePanelValueChanged(ev)
	case wire.EventPanelBreadcrumbClicked:
		e.handlePanelBreadcrumbClicked(ev)
	case wire.EventModalDialogClosed:
		e.handleModalDialogClosed(ev)
	case wire.EventFileDialogChosen:
		e.handleFileChosen(ev)
	case wire.EventBrowserNode:
		e.handleBrowserNodeEvent(ev)
	case wire.EventEnvironmentChanged:
		e.handleEnvironmentChanged(ev)
	}
}

func (e *Engine) handleCommandStarted(ev []byte) {
	var c wire.CommandStartedEvent
	if json.Unmarshal(ev, &c) == nil {
		e.dispatchCommand(c.Command)
	}
}

func (e *Engine) handlePanelValueChanged(ev []byte) {
	var p wire.PanelValueChangedEvent
	if json.Unmarshal(ev, &p) != nil {
		return
	}
	switch p.WindowId {
	case CAMPanelID:
		e.routeInspectorEdit(p.ControlId, p.Value)
	case NewJobDialogID:
		e.applyNewJobEdit(p.ControlId, p.Value)
	case ToolsBrowserID:
		e.applyToolLibraryModalEdit(p.ControlId, p.Value)
	case SimPanelID:
		e.applySimEdit(p.ControlId, p.Value)
	}
}

func (e *Engine) handlePanelBreadcrumbClicked(ev []byte) {
	var bc wire.PanelBreadcrumbClickedEvent
	if json.Unmarshal(ev, &bc) == nil && bc.WindowId == CAMPanelID {
		e.navigateBreadcrumb(bc.BreadcrumbId)
	}
}

func (e *Engine) handleModalDialogClosed(ev []byte) {
	var closed wire.ModalDialogClosedEvent
	if json.Unmarshal(ev, &closed) != nil {
		return
	}
	switch closed.ID {
	case NewJobDialogID:
		e.onNewJobModalClosed(closed.Accepted)
	case ToolsBrowserID:
		e.onToolLibraryModalClosed(closed.Accepted)
	}
}

func (e *Engine) handleBrowserNodeEvent(ev []byte) {
	var b wire.BrowserNodeEvent
	if json.Unmarshal(ev, &b) == nil && b.Pane == CAMBrowserPaneID {
		e.handleBrowserNode(b.Node, b.Gesture, b.MenuItem)
	}
}

func (e *Engine) handleEnvironmentChanged(ev []byte) {
	var env wire.EnvironmentChangedEvent
	if json.Unmarshal(ev, &env) == nil && env.ID == CAMEnvironmentID {
		e.launchRun(e.refreshWorkspaceSurfaces)
	}
}

func (e *Engine) refreshWorkspaceSurfaces() (*JobResult, error) {
	if _, err := e.ShowBrowserTree(); err != nil {
		return nil, err
	}
	if _, err := e.registerInspector(true); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: Manufacturing workspace active."}, nil
}

// launchRun executes one CAM action off the session goroutine, coalescing overlapping triggers.
func (e *Engine) launchRun(run func() (*JobResult, error)) {
	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		return
	}
	e.running = true
	e.mu.Unlock()
	go e.executeRun(run)
}

func (e *Engine) executeRun(run func() (*JobResult, error)) {
	defer func() {
		e.mu.Lock()
		e.running = false
		e.mu.Unlock()
	}()
	res, err := run()
	if err != nil {
		e.reportStatus("CAM job failed: " + err.Error())
		return
	}
	e.reportStatus(res.Summary)
}

func (e *Engine) dispatchCommand(commandID string) {
	if fn, ok := e.bodyCommandRunner(commandID); ok {
		body := e.body()
		e.launchRun(func() (*JobResult, error) { return fn(body) })
		return
	}
	if action, ok := e.actionCommandRunner(commandID); ok {
		e.launchRun(action)
	}
}

func (e *Engine) bodyCommandRunner(commandID string) (func(int) (*JobResult, error), bool) {
	if fn, ok := e.millingBodyRunners()[commandID]; ok {
		return fn, true
	}
	fn, ok := e.holeProbeSurfaceRunners()[commandID]
	return fn, ok
}

func (e *Engine) millingBodyRunners() map[string]func(int) (*JobResult, error) {
	return map[string]func(int) (*JobResult, error){
		GenerateProfileCommandID:    e.RunProfileJobOnHost,
		GeneratePocketCommandID:     e.RunPocketJobOnHost,
		GenerateAdaptiveCommandID:   e.RunAdaptiveJobOnHost,
		GenerateRestCommandID:       e.RunRestJobOnHost,
		GenerateTrochoidalCommandID: e.RunTrochoidalJobOnHost,
		GenerateSlotCommandID:       e.RunSlotJobOnHost,
		GenerateMillFaceCommandID:   e.RunMillFaceJobOnHost,
		GenerateEngraveCommandID:    e.RunEngraveJobOnHost,
		GenerateChamferCommandID:    e.RunChamferJobOnHost,
		GenerateVCarveCommandID:     e.RunVCarveJobOnHost,
	}
}

func (e *Engine) holeProbeSurfaceRunners() map[string]func(int) (*JobResult, error) {
	return map[string]func(int) (*JobResult, error){
		GenerateJobCommandID:         e.RunDrillingJobOnHost,
		GenerateHelixCommandID:       e.RunHelixJobOnHost,
		GenerateThreadMillCommandID:  e.RunThreadMillJobOnHost,
		GenerateCounterboreCommandID: e.RunCounterboreJobOnHost,
		GenerateTappingCommandID:     e.RunTappingJobOnHost,
		GenerateCountersinkCommandID: e.RunCountersinkJobOnHost,
		GenerateProbeCommandID:       e.RunProbeJobOnHost,
		GenerateBoreProbeCommandID:   e.RunBoreProbeJobOnHost,
		GenerateBossProbeCommandID:   e.RunBossProbeJobOnHost,
		GenerateToolProbeCommandID:   e.RunToolLengthProbeJobOnHost,
		GenerateSurfaceCommandID:     e.RunSurface3DJobOnHost,
		GenerateCrosshatchCommandID:  e.RunCrosshatchSurfaceJobOnHost,
		GenerateWaterlineCommandID:   e.RunWaterlineJobOnHost,
		GenerateAllCommandID:         e.RunAllJobsOnHost,
	}
}

func (e *Engine) actionCommandRunner(commandID string) (func() (*JobResult, error), bool) {
	if fn, ok := e.opAndDressupRunners()[commandID]; ok {
		return fn, true
	}
	fn, ok := e.uiAndToolRunners()[commandID]
	return fn, ok
}

func (e *Engine) opAndDressupRunners() map[string]func() (*JobResult, error) {
	return map[string]func() (*JobResult, error){
		EditOperationCommandID:   e.showOperationEditorAction,
		RegenerateCommandID:      e.regenerateAction,
		ToggleOpCommandID:        e.toggleOpAction,
		MoveOpUpCommandID:        e.moveOpUpAction,
		MoveOpDownCommandID:      e.moveOpDownAction,
		DeleteOpCommandID:        e.deleteOpAction,
		DuplicateOpCommandID:     e.duplicateOpAction,
		AddCustomOpCommandID:     e.addCustomOpAction,
		AddTabsCommandID:         e.addTabsAction,
		AddDogboneCommandID:      e.addDogboneAction,
		AddRampCommandID:         e.addRampAction,
		AddLeadInOutCommandID:    e.addLeadInOutAction,
		AddHelicalRampCommandID:  e.addHelicalRampAction,
		ClearDressupsCommandID:   e.clearDressupsAction,
		PreviewProfileCommandID:  func() (*JobResult, error) { return e.PreviewProfileOnHost(e.body()) },
		ClearPreviewCommandID:    e.clearPreviewAction,
	}
}

func (e *Engine) uiAndToolRunners() map[string]func() (*JobResult, error) {
	return map[string]func() (*JobResult, error){
		ShowPanelCommandID:         e.showPanelAction,
		ShowOperationsCommandID:    e.showOperationsAction,
		ShowBrowserTreeCommandID:   e.showBrowserTreeAction,
		ShowToolsCommandID:         e.showToolLibraryAction,
		AddEndmillCommandID:        func() (*JobResult, error) { return e.addToolAction("endmill") },
		AddDrillCommandID:          func() (*JobResult, error) { return e.addToolAction("drill") },
		AddBallnoseCommandID:       func() (*JobResult, error) { return e.addToolAction("ballend") },
		RemoveToolCommandID:        e.removeToolAction,
		ExportToolsCommandID:       e.exportToolsAction,
		ImportToolsCommandID:       e.importToolsAction,
		NewJobCommandID:            e.newJobDialogAction,
		CreateJobCommandID:         e.createJobAction,
		CancelNewJobCommandID:      e.cancelNewJobAction,
		ModelSelectCommandID:       e.showModelSelectAction,
		ModelSelectApplyCommandID:  e.applyModelSelectAction,
		ModelSelectCancelCommandID: e.cancelModelSelectAction,
		ToolEditCommandID:          e.showToolEditAction,
		ToolEditCloseCommandID:     e.closeToolEditAction,
		SaveJobCommandID:           e.saveJobAction,
		LoadJobCommandID:           e.loadJobAction,
		SaveGCodeCommandID:         e.saveGCodeAction,
		SimulateCommandID:          e.simulateAction,
		SimPlayPauseCommandID:      e.simPlayPauseAction,
		SimStepCommandID:           e.simStepAction,
		SimResetCommandID:          e.simResetAction,
		SimCloseCommandID:          e.closeSimAction,
		FinishCAMCommandID:         e.finishCAMAction,
	}
}

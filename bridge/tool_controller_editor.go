// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"strconv"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"
)

// ShowToolControllerEditor switches the unified Right Dock CAM Inspector to tool controller index.
//
//	_, err := eng.ShowToolControllerEditor(0)
func (e *Engine) ShowToolControllerEditor(index int) (wire.OKResult, error) {
	e.seedToolControllerEdit(index)
	e.mu.Lock()
	e.inspectorMode = InspectorModeToolController
	e.mu.Unlock()
	return e.registerInspector(true)
}

func (e *Engine) seedToolControllerEdit(index int) ToolController {
	tools := e.jobTools()
	if index < 0 || index >= len(tools) {
		index = 0
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.editingTool = index
	if e.toolEdits == nil {
		e.toolEdits = map[int]ToolController{}
	}
	if _, ok := e.toolEdits[index]; !ok {
		e.toolEdits[index] = tools[index]
	}
	return e.toolEdits[index]
}

func (e *Engine) toolControllerInspectorView() ([]wire.BreadcrumbItem, []wire.PanelControlSpec, *wire.PanelFooterSpec) {
	e.mu.Lock()
	idx, parentOp, job := e.editingTool, e.inspectorParentOp, e.lastJob
	e.mu.Unlock()
	tc := e.seedToolControllerEdit(idx)
	e.mu.Lock()
	idx = e.editingTool
	e.mu.Unlock()

	crumbs := buildToolBreadcrumbs(job, parentOp, idx, tc)
	controls := toolEditorControls(tc)
	footer := &wire.PanelFooterSpec{
		PrimaryLabel:       "Regenerate Job",
		PrimaryCommandID:   RegenerateCommandID,
		SecondaryLabel:     "Done",
		SecondaryCommandID: ToolEditCloseCommandID,
	}
	return crumbs, controls, footer
}

func buildToolBreadcrumbs(job *Job, parentOp, toolIdx int, tc ToolController) []wire.BreadcrumbItem {
	crumbs := []wire.BreadcrumbItem{{ID: "job", Label: "Job"}}
	if job != nil && parentOp >= 0 && parentOp < len(job.Operations) {
		opLabel := fmt.Sprintf("%d: %s", parentOp+1, job.Operations[parentOp].Label())
		crumbs = append(crumbs, wire.BreadcrumbItem{ID: fmt.Sprintf("op:%d", parentOp), Label: opLabel})
	}
	toolText := fmt.Sprintf("T%d %s", tc.ToolNumber, toolLabel(toolIdx, tc))
	return append(crumbs, wire.BreadcrumbItem{ID: fmt.Sprintf("tool:%d", toolIdx), Label: toolText})
}

func toolEditorControls(tc ToolController) []wire.PanelControlSpec {
	return []wire.PanelControlSpec{
		accordionControl("acc_tc_id", "Tool Controller", false,
			client.PanelTextBox("tc_label", "Label", tc.Label),
			client.PanelTextBox("tc_number", "Tool number", strconv.Itoa(tc.ToolNumber)),
			valueEditorUnit("tc_spindle", "Spindle speed", num(tc.SpindleSpeed), "rpm"),
			client.PanelDropdown("tc_dir", "Spindle direction", []string{"Forward", "Reverse", "None"}, spindleDirOrForward(tc.SpindleDir)),
		),
		accordionControl("acc_tc_feeds", "Feeds & Rapids", false,
			valueEditorUnit("tc_hfeed", "Horizontal feed", num(tc.HorizFeed), "mm/min"),
			valueEditorUnit("tc_vfeed", "Vertical feed", num(tc.VertFeed), "mm/min"),
			valueEditorUnit("tc_hrapid", "Horizontal rapid", num(tc.HorizRapid), "mm/min"),
			valueEditorUnit("tc_vrapid", "Vertical rapid", num(tc.VertRapid), "mm/min"),
			valueEditorUnit("tc_spinup", "Spin-up dwell", num(tc.SpinUpSecs), "s"),
		),
	}
}

func spindleDirOrForward(dir string) string {
	if dir == "Reverse" || dir == "None" {
		return dir
	}
	return "Forward"
}

func (e *Engine) applyToolControllerEdit(controlID, value string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	tc, ok := e.toolEdits[e.editingTool]
	if !ok {
		return
	}
	setToolControllerField(&tc, controlID, value)
	e.toolEdits[e.editingTool] = tc
	e.markJobDirtyLocked()
}

func setToolControllerField(tc *ToolController, controlID, value string) {
	switch controlID {
	case "tc_label":
		tc.Label = value
	case "tc_number":
		tc.ToolNumber = int(panelNum(value, float64(tc.ToolNumber)))
	case "tc_spindle":
		tc.SpindleSpeed = panelNum(value, tc.SpindleSpeed)
	case "tc_dir":
		if value == "Forward" || value == "Reverse" || value == "None" {
			tc.SpindleDir = value
		}
	default:
		setToolFeedField(tc, controlID, value)
	}
}

func setToolFeedField(tc *ToolController, controlID, value string) {
	switch controlID {
	case "tc_hfeed":
		tc.HorizFeed = panelNum(value, tc.HorizFeed)
	case "tc_vfeed":
		tc.VertFeed = panelNum(value, tc.VertFeed)
	case "tc_hrapid":
		tc.HorizRapid = panelNum(value, tc.HorizRapid)
	case "tc_vrapid":
		tc.VertRapid = panelNum(value, tc.VertRapid)
	case "tc_spinup":
		tc.SpinUpSecs = panelNum(value, tc.SpinUpSecs)
	}
}

func (e *Engine) showToolEditAction() (*JobResult, error) {
	e.mu.Lock()
	idx := e.editingTool
	if e.inspectorMode == InspectorModeOperation && e.lastJob != nil &&
		e.editingOp >= 0 && e.editingOp < len(e.lastJob.Operations) {
		e.inspectorParentOp = e.editingOp
		idx = e.lastJob.Operations[e.editingOp].ToolControllerIndex()
		e.editingTool = idx
	}
	e.mu.Unlock()
	if _, err := e.ShowToolControllerEditor(idx); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: tool controller open in inspector."}, nil
}

func (e *Engine) closeToolEditAction() (*JobResult, error) {
	e.mu.Lock()
	parentOp := e.inspectorParentOp
	e.inspectorParentOp = -1
	if parentOp >= 0 {
		e.editingOp = parentOp
		e.inspectorMode = InspectorModeOperation
	} else {
		e.inspectorMode = InspectorModeJob
	}
	e.mu.Unlock()
	if _, err := e.registerInspector(true); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: returned from tool controller editor."}, nil
}

func (e *Engine) setEditingTool(idx int) {
	e.mu.Lock()
	e.editingTool = idx
	e.mu.Unlock()
}

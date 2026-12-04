// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"sort"

	"oblikovati.org/api/wire"
)

// ShowModelSelectDialog switches the unified Right Dock CAM Inspector to Model Selection.
//
//	_, err := eng.ShowModelSelectDialog()
func (e *Engine) ShowModelSelectDialog() (wire.OKResult, error) {
	e.resetModelSelection()
	e.selectInspectorMode(InspectorModeModel)
	return e.registerInspector(true)
}

func (e *Engine) modelInspectorView() ([]wire.BreadcrumbItem, []wire.PanelControlSpec, *wire.PanelFooterSpec, error) {
	list, err := e.api.Body().List()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("list bodies: %w", err)
	}
	selected := e.snapshotModelSelection()
	crumbs := []wire.BreadcrumbItem{
		{ID: "job", Label: "Job"},
		{ID: "model", Label: "Model Selection"},
	}
	controls := []wire.PanelControlSpec{
		accordionControl("acc_model", "Model Solids", false, modelCheckList("ms", list.Bodies, selected)...),
	}
	footer := &wire.PanelFooterSpec{
		PrimaryLabel:       "Apply Model",
		PrimaryCommandID:   ModelSelectApplyCommandID,
		SecondaryLabel:     "Cancel",
		SecondaryCommandID: ModelSelectCancelCommandID,
	}
	return crumbs, controls, footer, nil
}

func (e *Engine) resetModelSelection() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.msModel = map[int]bool{}
	if e.lastJob != nil {
		for _, idx := range e.lastJob.ModelBodies {
			e.msModel[idx] = true
		}
	}
}

func (e *Engine) snapshotModelSelection() map[int]bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.msModel == nil {
		e.msModel = map[int]bool{}
		if e.lastJob != nil {
			for _, idx := range e.lastJob.ModelBodies {
				e.msModel[idx] = true
			}
		}
	}
	out := make(map[int]bool, len(e.msModel))
	for k, v := range e.msModel {
		out[k] = v
	}
	return out
}

func (e *Engine) applyModelSelectEdit(controlID, value string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.msModel == nil {
		e.msModel = map[int]bool{}
	}
	var idx int
	if _, err := fmt.Sscanf(controlID, "ms_model_%d", &idx); err == nil {
		e.msModel[idx] = value == "true"
	}
}

func (e *Engine) showModelSelectAction() (*JobResult, error) {
	if _, err := e.ShowModelSelectDialog(); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: Model Selection open in inspector."}, nil
}

func (e *Engine) applyModelSelectAction() (*JobResult, error) {
	e.mu.Lock()
	bodies := checkedBodies(e.msModel)
	if e.lastJob != nil {
		e.lastJob.ModelBodies = bodies
		e.jobDirty = true
	}
	e.inspectorMode = InspectorModeJob
	e.inspectorParentOp = -1
	e.mu.Unlock()

	if _, err := e.registerInspector(true); err != nil {
		return nil, err
	}
	if _, err := e.ShowBrowserTree(); err != nil {
		return nil, err
	}
	return &JobResult{Summary: fmt.Sprintf("CAM: model = %d solid(s).", len(bodies))}, nil
}

func (e *Engine) cancelModelSelectAction() (*JobResult, error) {
	e.selectInspectorMode(InspectorModeJob)
	if _, err := e.registerInspector(true); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: model selection cancelled."}, nil
}

func checkedBodies(selection map[int]bool) []int {
	var out []int
	for idx, on := range selection {
		if on {
			out = append(out, idx)
		}
	}
	sort.Ints(out)
	return out
}

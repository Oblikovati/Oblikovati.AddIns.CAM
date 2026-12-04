// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// NewJobDialogID is the stable centered modal dialog id for New CAM Job setup.
const NewJobDialogID = "com.oblikovati.cam.newjob"

func jobTemplateOptions() []string {
	return []string{"(none)", "Default (mm)", "Default (inch)"}
}

func unitSchemaOptions() []string {
	return []string{"mm/min (recommended)", "in/min", "mm/s (unsafe)", "in/s (unsafe)"}
}

// ShowNewJobDialog opens the centered host-rendered New CAM Job modal dialog (Dialogs().ShowModal).
//
//	_, err := eng.ShowNewJobDialog()
func (e *Engine) ShowNewJobDialog() (wire.OKResult, error) {
	list, err := e.api.Body().List()
	if err != nil {
		return wire.OKResult{}, fmt.Errorf("list bodies: %w", err)
	}
	e.mu.Lock()
	tpl, units, selected := e.njDefaultsLocked()
	e.mu.Unlock()
	return e.api.Dialogs().ShowModal(wire.ModalDialogSpec{
		ID:          NewJobDialogID,
		Title:       "New CAM Job",
		OKLabel:     "Create Job",
		CancelLabel: "Cancel",
		WidthPx:     460,
		Controls:    newJobControls(list.Bodies, tpl, units, selected),
	})
}

func (e *Engine) njDefaultsLocked() (template, units string, selected map[int]bool) {
	if e.njTemplate == "" {
		e.njTemplate = jobTemplateOptions()[0]
	}
	if e.njUnits == "" {
		e.njUnits = unitSchemaOptions()[0]
	}
	if e.njModel == nil {
		e.njModel = map[int]bool{}
	}
	selected = make(map[int]bool, len(e.njModel))
	for k, v := range e.njModel {
		selected[k] = v
	}
	return e.njTemplate, e.njUnits, selected
}

func newJobControls(bodies []wire.BodyInfo, template, units string, selected map[int]bool) []wire.PanelControlSpec {
	return []wire.PanelControlSpec{
		{
			Kind: types.PanelGroup, ID: "nj_tpl", Title: "Template",
			Children: []wire.PanelControlSpec{
				client.PanelDropdown("nj_template", "Template", jobTemplateOptions(), template),
			},
		},
		{
			Kind: types.PanelGroup, ID: "nj_mdl", Title: "Model",
			Children: modelCheckList("nj", bodies, selected),
		},
		{
			Kind: types.PanelGroup, ID: "nj_unt", Title: "Document Units",
			Children: []wire.PanelControlSpec{
				client.PanelDropdown("nj_units", "Units", unitSchemaOptions(), units),
			},
		},
	}
}

func modelCheckList(idPrefix string, bodies []wire.BodyInfo, selected map[int]bool) []wire.PanelControlSpec {
	var controls []wire.PanelControlSpec
	for _, b := range bodies {
		if b.Solid {
			id := fmt.Sprintf("%s_model_%d", idPrefix, b.Index)
			controls = append(controls, client.PanelCheckBox(id, bodyCheckLabel(b), selected[b.Index]))
		}
	}
	if len(controls) == 0 {
		controls = append(controls, client.PanelLabel(idPrefix+"_nomodel", "(no solids in this document)"))
	}
	return controls
}

func bodyCheckLabel(b wire.BodyInfo) string {
	if strings.TrimSpace(b.Name) != "" {
		return b.Name
	}
	return fmt.Sprintf("Body %d", b.Index)
}

func (e *Engine) applyNewJobEdit(controlID, value string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.njModel == nil {
		e.njModel = map[int]bool{}
	}
	switch {
	case controlID == "nj_template":
		e.njTemplate = value
	case controlID == "nj_units":
		e.njUnits = value
	case strings.HasPrefix(controlID, "nj_model_"):
		var idx int
		if _, err := fmt.Sscanf(controlID, "nj_model_%d", &idx); err == nil {
			e.njModel[idx] = value == "true"
		}
	}
}

func (e *Engine) newJobDialogAction() (*JobResult, error) {
	if _, err := e.ShowNewJobDialog(); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: New Job modal open."}, nil
}

func (e *Engine) onNewJobModalClosed(accepted bool) {
	if !accepted {
		e.launchRun(func() (*JobResult, error) {
			return &JobResult{Summary: "CAM: New Job cancelled."}, nil
		})
		return
	}
	e.launchRun(e.buildJobFromModalSelection)
}

func (e *Engine) createJobAction() (*JobResult, error) {
	res, err := e.buildJobFromModalSelection()
	if err != nil {
		return nil, err
	}
	_, _ = e.api.Dialogs().CloseModal(NewJobDialogID)
	return res, nil
}

func (e *Engine) buildJobFromModalSelection() (*JobResult, error) {
	e.mu.Lock()
	bodies := e.selectedModelLocked()
	e.mu.Unlock()

	job := NewJob()
	job.ModelBodies = bodies
	job.Tools = e.jobTools()

	e.mu.Lock()
	e.lastJob = job
	e.targetBody = bodies[0]
	e.inspectorMode = InspectorModeJob
	e.inspectorParentOp = -1
	e.jobDirty = false
	e.mu.Unlock()

	if _, err := e.ShowBrowserTree(); err != nil {
		return nil, err
	}
	_, _ = e.registerInspector(true)
	return &JobResult{Summary: fmt.Sprintf("CAM: created job over %d model solid(s).", len(bodies))}, nil
}

func (e *Engine) selectedModelLocked() []int {
	bodies := checkedBodies(e.njModel)
	if len(bodies) == 0 {
		return []int{e.targetBody}
	}
	return bodies
}

func (e *Engine) cancelNewJobAction() (*JobResult, error) {
	if _, err := e.api.Dialogs().CloseModal(NewJobDialogID); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: New Job cancelled."}, nil
}

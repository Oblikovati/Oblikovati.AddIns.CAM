// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"strconv"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/wire"
)

func (e *Engine) showOperationEditorAction() (*JobResult, error) {
	e.mu.Lock()
	e.inspectorMode = InspectorModeOperation
	e.inspectorParentOp = -1
	e.mu.Unlock()
	if _, err := e.registerInspector(true); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: operation open in inspector."}, nil
}

// ShowOperationEditor switches the unified Right Dock CAM Inspector to operation idx on job
// and makes the inspector visible.
//
//	_, err := eng.ShowOperationEditor(job, 0)
func (e *Engine) ShowOperationEditor(job *Job, idx int) (wire.OKResult, error) {
	e.mu.Lock()
	if job != nil {
		e.lastJob = job
	} else if idx == 0 {
		e.lastJob = nil
	}
	if e.editingOp != idx {
		e.editingOp = idx
	}
	e.inspectorMode = InspectorModeOperation
	e.inspectorParentOp = -1
	e.mu.Unlock()
	return e.registerInspector(true)
}

func (e *Engine) operationInspectorView() ([]wire.BreadcrumbItem, []wire.PanelControlSpec, *wire.PanelFooterSpec) {
	e.mu.Lock()
	defer e.mu.Unlock()
	footer := operationInspectorFooter()
	job := e.lastJob
	if job == nil || len(job.Operations) == 0 {
		crumbs := []wire.BreadcrumbItem{{ID: "job", Label: "Job"}}
		empty := []wire.PanelControlSpec{client.PanelLabel("empty", "No job yet — generate one first.")}
		return crumbs, empty, footer
	}
	idx := clampOpIndex(e.editingOp, len(job.Operations))
	op := job.Operations[idx]
	crumbs := []wire.BreadcrumbItem{
		{ID: "job", Label: "Job"},
		{ID: fmt.Sprintf("op:%d", idx), Label: fmt.Sprintf("%d: %s", idx+1, op.Label())},
	}
	controls := operationHeaderControls(job, idx, op)
	controls = append(controls, opEditorBody(op)...)
	controls = append(controls, opEditorActions()...)
	return crumbs, controls, footer
}

func operationInspectorFooter() *wire.PanelFooterSpec {
	return &wire.PanelFooterSpec{
		PrimaryLabel:       "Regenerate Job",
		PrimaryCommandID:   RegenerateCommandID,
		SecondaryLabel:     "Preview",
		SecondaryCommandID: PreviewProfileCommandID,
	}
}

func operationHeaderControls(job *Job, idx int, op Operation) []wire.PanelControlSpec {
	labels := opChoices(job)
	return []wire.PanelControlSpec{
		client.PanelDropdown("edit_op", "Operation", labels, labels[idx]),
		client.PanelLabel("state", "Active: "+boolWord(op.Active())+dressupSummary(op)),
		client.PanelButton("op_edittool", "Edit Tool Controller…", ToolEditCommandID),
	}
}

func clampOpIndex(idx, count int) int {
	if idx < 0 || idx >= count {
		return 0
	}
	return idx
}

func paramControl(p OpParam) wire.PanelControlSpec {
	if p.Kind == "choice" {
		return client.PanelDropdown(p.ID, p.Label, p.Choices, p.Value)
	}
	if p.Kind == "number" && p.Unit != "" {
		return valueEditorUnit(p.ID, p.Label, p.Value, p.Unit)
	}
	return client.PanelTextBox(p.ID, p.Label, p.Value)
}

func dressupSummary(op Operation) string {
	if h, ok := op.(dressupHolder); ok && h.DressupCount() > 0 {
		return fmt.Sprintf("  ·  %d dressup(s)", h.DressupCount())
	}
	return ""
}

func opChoices(job *Job) []string {
	out := make([]string, len(job.Operations))
	for i, op := range job.Operations {
		out[i] = fmt.Sprintf("%d: %s", i+1, op.Label())
	}
	return out
}

func (e *Engine) handleOpEditorEdit(controlID, value string) {
	if controlID == "edit_op" {
		e.mu.Lock()
		e.editingOp = parseOpChoice(value)
		e.mu.Unlock()
		go func() {
			_, _ = e.registerInspector(true)
			_, _ = e.ShowBrowserTree()
		}()
		return
	}
	e.mu.Lock()
	job, idx := e.lastJob, e.editingOp
	if job != nil && idx >= 0 && idx < len(job.Operations) {
		applyOpOrDressupEdit(job.Operations[idx], controlID, value)
		e.jobDirty = true
	}
	e.mu.Unlock()
}

func applyOpOrDressupEdit(op Operation, controlID, value string) {
	if di, param, isDressup := parseDressupControl(controlID); isDressup {
		if h, ok := op.(dressupHolder); ok {
			h.SetDressupParam(di, param, value)
		}
		return
	}
	if ed, ok := op.(Editable); ok {
		ed.SetParameter(controlID, value)
	}
}

func parseDressupControl(controlID string) (idx int, param string, ok bool) {
	if !strings.HasPrefix(controlID, "dr") {
		return 0, "", false
	}
	rest := controlID[2:]
	cut := strings.IndexByte(rest, '_')
	if cut <= 0 {
		return 0, "", false
	}
	n, err := strconv.Atoi(rest[:cut])
	if err != nil {
		return 0, "", false
	}
	return n, rest[cut+1:], true
}

func parseOpChoice(value string) int {
	if i := strings.IndexByte(value, ':'); i > 0 {
		if n, err := strconv.Atoi(strings.TrimSpace(value[:i])); err == nil {
			return n - 1
		}
	}
	return 0
}

func (e *Engine) regenerateAction() (*JobResult, error) {
	e.syncJobTools()
	e.mu.Lock()
	job := e.lastJob
	e.mu.Unlock()
	if job == nil {
		return nil, fmt.Errorf("no job to regenerate — generate one first")
	}
	res, err := e.postPreviewResult(job, "regenerated with the edited parameters")
	if err != nil {
		return nil, err
	}
	_, _ = e.ShowBrowserTree()
	return res, nil
}

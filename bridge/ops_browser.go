// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"

	"oblikovati.org/api/wire"
)

// showOperationsAction refreshes the Left CAM Job BrowserPane and opens the Right CAM Inspector.
func (e *Engine) showOperationsAction() (*JobResult, error) {
	e.mu.Lock()
	job := e.lastJob
	e.mu.Unlock()
	if _, err := e.ShowOperationsBrowser(job); err != nil {
		return nil, err
	}
	n := 0
	if job != nil {
		n = len(job.Operations)
	}
	return &JobResult{Summary: fmt.Sprintf("CAM: Job tree refreshed (%d operation(s)).", n)}, nil
}

// ShowOperationsBrowser refreshes the hierarchical Left CAM Job BrowserPane without spawning
// a redundant dockable window.
//
//	_, err := eng.ShowOperationsBrowser(job)
func (e *Engine) ShowOperationsBrowser(job *Job) (wire.OKResult, error) {
	if job != nil {
		e.mu.Lock()
		e.lastJob = job
		e.mu.Unlock()
	}
	return e.ShowBrowserTree()
}

func operationRow(index int, op Operation) string {
	state := "✓"
	if !op.Active() {
		state = "—"
	}
	return fmt.Sprintf("%d. %s %q %s", index+1, operationKind(op), op.Label(), state)
}

var operationKindByType = map[string]string{
	"*bridge.DrillingOp":        "Drilling",
	"*bridge.ProfileOp":         "Profile",
	"*bridge.PocketOp":          "Pocket",
	"*bridge.AdaptiveOp":        "Adaptive",
	"*bridge.RestOp":            "Rest",
	"*bridge.TrochoidalOp":      "Trochoidal",
	"*bridge.MillFaceOp":        "Face",
	"*bridge.EngraveOp":         "Engrave",
	"*bridge.ChamferOp":         "Chamfer",
	"*bridge.VCarveOp":          "V-Carve",
	"*bridge.SlotOp":            "Slot",
	"*bridge.ProbeOp":           "Probe",
	"*bridge.ToolLengthProbeOp": "Tool Probe",
	"*bridge.HelixOp":           "Helix",
	"*bridge.ThreadMillOp":      "Thread",
	"*bridge.CounterboreOp":     "Counterbore",
	"*bridge.TappingOp":         "Tapping",
	"*bridge.CustomOp":          "Custom",
	"*bridge.CountersinkOp":     "Countersink",
	"*bridge.SurfaceOp":         "Surface",
	"*bridge.WaterlineOp":       "Waterline",
}

func operationKind(op Operation) string {
	if kind, ok := operationKindByType[fmt.Sprintf("%T", op)]; ok {
		return kind
	}
	return "Operation"
}

func (e *Engine) saveJobAction() (*JobResult, error) {
	e.mu.Lock()
	job := e.lastJob
	e.mu.Unlock()
	if job == nil {
		return nil, fmt.Errorf("no job to save — generate one first")
	}
	if err := e.SaveJob(job); err != nil {
		return nil, err
	}
	if err := e.SaveToolLibrary(); err != nil {
		return nil, err
	}
	return &JobResult{Summary: fmt.Sprintf("CAM: job saved (%d operation(s)).", len(job.Operations))}, nil
}

func (e *Engine) loadJobAction() (*JobResult, error) {
	if err := e.LoadToolLibrary(); err != nil {
		return nil, err
	}
	job, err := e.LoadJob()
	if err != nil {
		return nil, err
	}
	if job == nil {
		return &JobResult{Summary: "CAM: no saved job in this document."}, nil
	}
	return e.activateLoadedJob(job)
}

func (e *Engine) activateLoadedJob(job *Job) (*JobResult, error) {
	e.mu.Lock()
	e.lastJob = job
	e.jobDirty = false
	e.mu.Unlock()
	if _, err := e.ShowOperationsBrowser(job); err != nil {
		return nil, err
	}
	_, _ = e.registerInspector(true)
	return &JobResult{Summary: fmt.Sprintf("CAM: job loaded (%d operation(s)).", len(job.Operations))}, nil
}

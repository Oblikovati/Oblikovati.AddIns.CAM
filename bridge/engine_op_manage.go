// SPDX-License-Identifier: GPL-2.0-only

package bridge

import "fmt"

func (e *Engine) toggleOpAction() (*JobResult, error) {
	return e.mutateSelectedOp(func(job *Job, idx int) string {
		op := job.Operations[idx]
		op.SetActive(!op.Active())
		return fmt.Sprintf("CAM: %q %s.", op.Label(), enabledWord(op.Active()))
	})
}

func (e *Engine) moveOpUpAction() (*JobResult, error) {
	return e.mutateSelectedOp(func(job *Job, idx int) string {
		if idx == 0 {
			return "CAM: operation is already first."
		}
		job.Operations[idx-1], job.Operations[idx] = job.Operations[idx], job.Operations[idx-1]
		e.editingOp = idx - 1
		return fmt.Sprintf("CAM: moved %q earlier.", job.Operations[idx-1].Label())
	})
}

func (e *Engine) moveOpDownAction() (*JobResult, error) {
	return e.mutateSelectedOp(func(job *Job, idx int) string {
		if idx >= len(job.Operations)-1 {
			return "CAM: operation is already last."
		}
		job.Operations[idx+1], job.Operations[idx] = job.Operations[idx], job.Operations[idx+1]
		e.editingOp = idx + 1
		return fmt.Sprintf("CAM: moved %q later.", job.Operations[idx+1].Label())
	})
}

func (e *Engine) duplicateOpAction() (*JobResult, error) {
	return e.mutateSelectedOp(func(job *Job, idx int) string {
		clone := job.Operations[idx].Clone()
		job.Operations = insertOpAfter(job.Operations, idx, clone)
		e.editingOp = idx + 1
		return fmt.Sprintf("CAM: duplicated %q (%d operation(s)).", clone.Label(), len(job.Operations))
	})
}

const defaultCustomGCode = "(custom G-code — edit me)\nM0"

func (e *Engine) addCustomOpAction() (*JobResult, error) {
	return e.mutateSelectedOp(func(job *Job, idx int) string {
		base := OpBase{OpLabel: "Custom", IsActive: true, ToolController: job.Operations[idx].ToolControllerIndex()}
		custom := &CustomOp{OpBase: base, GCode: defaultCustomGCode}
		job.Operations = insertOpAfter(job.Operations, idx, custom)
		e.editingOp = idx + 1
		return fmt.Sprintf("CAM: added a custom operation (%d operation(s)).", len(job.Operations))
	})
}

func insertOpAfter(ops []Operation, idx int, item Operation) []Operation {
	next := make([]Operation, 0, len(ops)+1)
	next = append(next, ops[:idx+1]...)
	next = append(next, item)
	return append(next, ops[idx+1:]...)
}

func (e *Engine) deleteOpAction() (*JobResult, error) {
	return e.mutateSelectedOp(func(job *Job, idx int) string {
		label := job.Operations[idx].Label()
		job.Operations = append(job.Operations[:idx], job.Operations[idx+1:]...)
		if e.editingOp >= len(job.Operations) {
			e.editingOp = max(0, len(job.Operations)-1)
		}
		return fmt.Sprintf("CAM: deleted %q (%d operation(s) left).", label, len(job.Operations))
	})
}

func (e *Engine) mutateSelectedOp(mutate func(job *Job, idx int) string) (*JobResult, error) {
	job, editIdx, summary, err := e.applyOpMutationLocked(mutate)
	if err != nil {
		return nil, err
	}
	if _, err := e.ShowOperationEditor(job, editIdx); err != nil {
		return nil, err
	}
	if _, err := e.ShowOperationsBrowser(job); err != nil {
		return nil, err
	}
	return &JobResult{Summary: summary}, nil
}

func (e *Engine) applyOpMutationLocked(mutate func(job *Job, idx int) string) (*Job, int, string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	job := e.lastJob
	if job == nil || len(job.Operations) == 0 {
		return nil, 0, "", fmt.Errorf("no operation to edit — generate a job first")
	}
	idx := clampOpIndex(e.editingOp, len(job.Operations))
	e.editingOp = idx
	summary := mutate(job, idx)
	e.jobDirty = true
	return job, e.editingOp, summary, nil
}

func enabledWord(active bool) string {
	if active {
		return "enabled"
	}
	return "disabled"
}

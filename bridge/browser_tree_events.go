// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"strings"

	"oblikovati.org/api/wire"
)

// ShowBrowserTree declares or refreshes the Left CAM Job BrowserPane from the active job state.
//
//	_, err := eng.ShowBrowserTree()
func (e *Engine) ShowBrowserTree() (wire.OKResult, error) {
	names := e.bodyNames()
	e.mu.Lock()
	st := jobTreeState{
		dirty:        e.jobDirty,
		stockVisible: e.stockVisible,
		mode:         e.inspectorMode,
		editingOp:    e.editingOp,
		editingTool:  e.editingTool,
	}
	nodes := buildJobTreeNodesWithState(e.lastJob, names, st)
	e.mu.Unlock()
	return e.api.Browser().SetPane(wire.BrowserPaneSpec{
		ID:    CAMBrowserPaneID,
		Title: "CAM Job",
		Nodes: nodes,
	})
}

func (e *Engine) showBrowserTreeAction() (*JobResult, error) {
	if _, err := e.ShowBrowserTree(); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: Job tree open."}, nil
}

func (e *Engine) bodyNames() []string {
	list, err := e.api.Body().List()
	if err != nil || len(list.Bodies) == 0 {
		return nil
	}
	maxIdx := 0
	for _, b := range list.Bodies {
		if b.Index > maxIdx {
			maxIdx = b.Index
		}
	}
	names := make([]string, maxIdx+1)
	for _, b := range list.Bodies {
		names[b.Index] = b.Name
	}
	return names
}

func (e *Engine) handleBrowserNode(node, gesture, menuItem string) {
	switch gesture {
	case "select":
		e.browserSelectNode(node)
	case "double":
		e.browserDoubleClick(node)
	case "visibility", "toggleVisible":
		e.browserToggleVisible(node)
	case "menu":
		e.browserMenu(node, menuItem)
	}
}

func (e *Engine) browserSelectNode(node string) {
	if idx, ok := opIndexOf(node); ok {
		e.selectInspectorOp(idx)
		e.runAndRefreshTree(e.showOperationEditorAction)
		return
	}
	switch {
	case node == "job" || node == "stock":
		e.selectInspectorMode(InspectorModeJob)
		e.runAndRefreshTree(e.showJobEditAction)
	case node == "model" || strings.HasPrefix(node, "model:"):
		e.selectInspectorMode(InspectorModeModel)
		e.runAndRefreshTree(e.showModelSelectAction)
	case isToolNode(node):
		e.selectInspectorTool(toolIndexOf(node))
		e.runAndRefreshTree(e.showToolEditAction)
	}
}

func (e *Engine) browserDoubleClick(node string) {
	if node == "tools" {
		e.launchRun(e.showToolLibraryAction)
		return
	}
	e.browserSelectNode(node)
}

func (e *Engine) browserToggleVisible(node string) {
	if node == "stock" {
		e.launchRun(e.toggleStockVisibleAction)
		return
	}
	if idx, ok := opIndexOf(node); ok {
		e.setEditingOp(idx)
		e.runAndRefreshTree(e.toggleOpAction)
	}
}

func (e *Engine) toggleStockVisibleAction() (*JobResult, error) {
	e.mu.Lock()
	e.stockVisible = !e.stockVisible
	vis, job := e.stockVisible, e.lastJob
	e.mu.Unlock()
	if job != nil {
		e.syncStockWireframeVisibility(job.Stock, vis)
	}
	_, _ = e.ShowBrowserTree()
	return &JobResult{Summary: fmt.Sprintf("CAM: stock overlay %s.", enabledWord(vis))}, nil
}

func (e *Engine) browserMenu(node, item string) {
	if idx, ok := opIndexOf(node); ok {
		e.opMenuAction(idx, item)
		return
	}
	switch {
	case node == "job":
		e.jobMenuAction(item)
	case node == "model" && item == "edit":
		e.runAndRefreshTree(e.showModelSelectAction)
	case node == "stock" && item == "edit":
		e.runAndRefreshTree(e.showJobEditAction)
	case isToolNode(node):
		e.toolMenuAction(node, item)
	}
}

func (e *Engine) toolMenuAction(node, item string) {
	switch item {
	case "edit":
		e.selectInspectorTool(toolIndexOf(node))
		e.runAndRefreshTree(e.showToolEditAction)
	case "remove":
		e.runAndRefreshTree(e.removeToolAction)
	}
}

func (e *Engine) opMenuAction(idx int, item string) {
	e.selectInspectorOp(idx)
	actions := map[string]func() (*JobResult, error){
		"edit": e.showOperationEditorAction, "toggle": e.toggleOpAction,
		"up": e.moveOpUpAction, "down": e.moveOpDownAction,
		"dup": e.duplicateOpAction, "del": e.deleteOpAction,
	}
	if action, ok := actions[item]; ok {
		e.runAndRefreshTree(action)
	}
}

func (e *Engine) jobMenuAction(item string) {
	switch item {
	case "edit":
		e.runAndRefreshTree(e.showJobEditAction)
	case "regen":
		e.runAndRefreshTree(e.regenerateAction)
	case "post":
		e.launchRun(e.saveGCodeAction)
	case "simulate":
		e.launchRun(e.simulateAction)
	}
}

func (e *Engine) runAndRefreshTree(action func() (*JobResult, error)) {
	e.launchRun(func() (*JobResult, error) {
		res, err := action()
		_, _ = e.ShowBrowserTree()
		return res, err
	})
}

func (e *Engine) selectInspectorMode(mode InspectorMode) {
	e.mu.Lock()
	e.inspectorMode = mode
	e.inspectorParentOp = -1
	e.mu.Unlock()
}

func (e *Engine) selectInspectorOp(idx int) {
	e.mu.Lock()
	e.editingOp = idx
	e.inspectorMode = InspectorModeOperation
	e.inspectorParentOp = -1
	e.mu.Unlock()
}

func (e *Engine) selectInspectorTool(idx int) {
	e.mu.Lock()
	e.editingTool = idx
	e.inspectorMode = InspectorModeToolController
	e.inspectorParentOp = -1
	e.mu.Unlock()
}

func (e *Engine) setEditingOp(idx int) {
	e.mu.Lock()
	e.editingOp = idx
	e.mu.Unlock()
}

func opIndexOf(node string) (int, bool) {
	if !strings.HasPrefix(node, "op:") {
		return 0, false
	}
	parts := strings.Split(node, ":")
	var idx int
	if len(parts) >= 2 {
		if _, err := fmt.Sscanf(parts[1], "%d", &idx); err == nil {
			return idx, true
		}
	}
	return 0, false
}

func toolIndexOf(node string) int {
	var idx int
	if _, err := fmt.Sscanf(node, "tool:%d", &idx); err == nil {
		return idx
	}
	return 0
}

func isToolNode(node string) bool {
	if !strings.HasPrefix(node, "tool:") {
		return false
	}
	var idx int
	_, err := fmt.Sscanf(node, "tool:%d", &idx)
	return err == nil
}

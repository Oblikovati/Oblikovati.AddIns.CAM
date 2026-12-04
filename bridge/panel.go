// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"strconv"
	"strings"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

const (
	// CAMPanelID is the single Right Dock CAM Inspector window identifier.
	CAMPanelID = "com.oblikovati.cam.panel"

	// InspectorTitle is the caption of the unified Right Dock CAM Inspector.
	InspectorTitle = "CAM Inspector"

	// InspectorPreferredWidth is the host-clamped logical width (px) of the Right Dock CAM Inspector.
	InspectorPreferredWidth = 310
)

// ShowPanel switches the unified Right Dock CAM Inspector to Job Settings and makes it visible.
//
//	_, err := eng.ShowPanel()
func (e *Engine) ShowPanel() (wire.OKResult, error) {
	e.selectInspectorMode(InspectorModeJob)
	return e.registerInspector(true)
}

func (e *Engine) showPanelAction() (*JobResult, error) {
	if _, err := e.ShowPanel(); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: inspector open."}, nil
}

// registerInspector builds and submits the single Right Dock CAM Inspector for the active context.
func (e *Engine) registerInspector(visible bool) (wire.OKResult, error) {
	spec, err := e.buildInspectorSpec(visible)
	if err != nil {
		return wire.OKResult{}, err
	}
	return e.api.DockableWindows().Set(spec)
}

func (e *Engine) buildInspectorSpec(visible bool) (wire.DockableWindowSpec, error) {
	e.mu.Lock()
	mode := e.inspectorMode
	e.mu.Unlock()
	if mode == "" {
		mode = InspectorModeJob
	}
	crumbs, controls, footer, err := e.inspectorContentForMode(mode)
	if err != nil {
		return wire.DockableWindowSpec{}, err
	}
	return wire.DockableWindowSpec{
		ID:          CAMPanelID,
		Title:       InspectorTitle,
		IconSVG:     iconSVG("cmd-cam-tree-16"),
		Dock:        types.DockRight,
		Visible:     visible,
		Placement:   inspectorPlacement(),
		Breadcrumbs: crumbs,
		Controls:    controls,
		Footer:      footer,
	}, nil
}

func inspectorPlacement() *wire.DockPlacementSpec {
	return &wire.DockPlacementSpec{
		Slot:           types.DockRight,
		PreferredWidth: InspectorPreferredWidth,
		Startup:        types.StartupWithEnvironment,
		EnvironmentID:  CAMEnvironmentID,
	}
}

func (e *Engine) inspectorContentForMode(mode InspectorMode) ([]wire.BreadcrumbItem, []wire.PanelControlSpec, *wire.PanelFooterSpec, error) {
	switch mode {
	case InspectorModeOperation:
		crumbs, controls, footer := e.operationInspectorView()
		return crumbs, controls, footer, nil
	case InspectorModeModel:
		return e.modelInspectorView()
	case InspectorModeToolController:
		crumbs, controls, footer := e.toolControllerInspectorView()
		return crumbs, controls, footer, nil
	default:
		crumbs, controls, footer := e.jobInspectorView()
		return crumbs, controls, footer, nil
	}
}

// navigateBreadcrumb switches the unified CAM Inspector context when an ancestor breadcrumb is clicked.
func (e *Engine) navigateBreadcrumb(breadcrumbID string) {
	if idx, ok := opIndexOf(breadcrumbID); ok {
		e.selectInspectorOp(idx)
		e.runAndRefreshTree(e.refreshInspectorAction)
		return
	}
	switch {
	case breadcrumbID == "job":
		e.selectInspectorMode(InspectorModeJob)
		e.runAndRefreshTree(e.refreshInspectorAction)
	case breadcrumbID == "model":
		e.selectInspectorMode(InspectorModeModel)
		e.runAndRefreshTree(e.showModelSelectAction)
	case isToolNode(breadcrumbID):
		e.setEditingTool(toolIndexOf(breadcrumbID))
		e.mu.Lock()
		e.inspectorMode = InspectorModeToolController
		e.mu.Unlock()
		e.runAndRefreshTree(e.showToolEditAction)
	}
}

func (e *Engine) refreshInspectorAction() (*JobResult, error) {
	if _, err := e.registerInspector(true); err != nil {
		return nil, err
	}
	return &JobResult{Summary: fmt.Sprintf("CAM: inspector → %s.", e.currentInspectorMode())}, nil
}

func (e *Engine) currentInspectorMode() InspectorMode {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.inspectorMode == "" {
		return InspectorModeJob
	}
	return e.inspectorMode
}

// routeInspectorEdit routes a PanelValueChangedEvent from CAMPanelID to the active context handler.
func (e *Engine) routeInspectorEdit(controlID, value string) {
	switch {
	case strings.HasPrefix(controlID, "ms_model_"):
		e.applyModelSelectEdit(controlID, value)
	case strings.HasPrefix(controlID, "tc_"):
		e.applyToolControllerEdit(controlID, value)
	case e.currentInspectorMode() == InspectorModeOperation:
		e.handleOpEditorEdit(controlID, value)
	default:
		e.applyPanelEdit(controlID, value)
		if controlID == "stock_method" {
			e.launchRun(e.refreshInspectorAction)
		}
	}
}

func valueEditorUnit(id, label, value, unit string) wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind:  types.PanelValueEditor,
		ID:    id,
		Text:  label,
		Value: value,
		Unit:  unit,
	}
}

func accordionControl(id, title string, collapsed bool, children ...wire.PanelControlSpec) wire.PanelControlSpec {
	return wire.PanelControlSpec{
		Kind:      types.PanelAccordion,
		ID:        id,
		Title:     title,
		Collapsed: collapsed,
		Children:  children,
	}
}

func num(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

func panelNum(value string, fallback float64) float64 {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return fallback
	}
	v, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return fallback
	}
	return v
}

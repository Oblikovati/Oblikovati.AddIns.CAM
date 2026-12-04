// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

// CAMBrowserPaneID is the stable Left BrowserPane id for the hierarchical CAM Job tree.
const CAMBrowserPaneID = "com.oblikovati.cam.tree"

const (
	// nodeIconModel is a Pure SVG 1.1 Dual-Theme 16x16 isometric solid glyph for Model nodes.
	nodeIconModel = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" width="16" height="16" role="img" aria-label="Model Solid"><title>Model Solid</title><desc>Target solid body.</desc><g id="layer-body"><polygon class="f-icon-body-top s-icon-body-stroke" points="8,2 14,5 8,8 2,5" fill="#D2D7E2" stroke="#181B22" stroke-width="0.95" stroke-linejoin="round"/><polygon class="f-icon-body-front s-icon-body-stroke" points="2,5 8,8 8,14 2,11" fill="#9EA6B8" stroke="#181B22" stroke-width="0.95" stroke-linejoin="round"/><polygon class="f-icon-body-side s-icon-body-stroke" points="14,5 8,8 8,14 14,11" fill="#677084" stroke="#181B22" stroke-width="0.95" stroke-linejoin="round"/></g></svg>`

	// nodeIconStock is a Pure SVG 1.1 Dual-Theme 16x16 dashed Amber billet glyph for Stock nodes.
	nodeIconStock = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" width="16" height="16" role="img" aria-label="Stock Billet"><title>Stock Billet</title><desc>Workpiece raw stock bounding volume.</desc><g id="layer-body"><polygon class="s-accent-work" points="8,1.8 14.2,4.9 14.2,11.1 8,14.2 1.8,11.1 1.8,4.9" fill="none" stroke="#F59E0B" stroke-width="1.15" stroke-dasharray="2.2 1.4" stroke-linejoin="round"/></g><g id="layer-accent"><polygon class="f-icon-body-front s-icon-body-stroke" points="8,4.6 11.8,6.5 8,8.4 4.2,6.5" fill="#9EA6B8" stroke="#181B22" stroke-width="0.85" stroke-linejoin="round"/></g></svg>`
)

type jobTreeState struct {
	dirty        bool
	stockVisible bool
	mode         InspectorMode
	editingOp    int
	editingTool  int
}

func boolPtr(v bool) *bool { return &v }

// buildJobTreeNodes builds the hierarchical CAM Job tree with default clean/visible state.
func buildJobTreeNodes(job *Job, bodyNames []string) []wire.BrowserNodeSpec {
	return buildJobTreeNodesWithState(job, bodyNames, jobTreeState{stockVisible: true, mode: InspectorModeJob})
}

func buildJobTreeNodesWithState(job *Job, bodyNames []string, st jobTreeState) []wire.BrowserNodeSpec {
	if job == nil {
		return []wire.BrowserNodeSpec{{ID: "nojob", Label: "(no job — use New Job)", IconSVG: iconSVG("cmd-cam-newjob-32")}}
	}
	status, badge := jobNodeStatus(st.dirty)
	return []wire.BrowserNodeSpec{{
		ID:        "job",
		Label:     "Job",
		IconSVG:   iconSVG("cmd-cam-newjob-32"),
		Status:    status,
		BadgeText: badge,
		Selected:  st.mode == InspectorModeJob,
		Expanded:  true,
		Menu:      jobMenuItems(),
		Children: []wire.BrowserNodeSpec{
			modelNode(job, bodyNames, st),
			stockNode(st),
			toolsNode(job, st),
			opsNode(job, st),
		},
	}}
}

func jobNodeStatus(dirty bool) (types.BrowserNodeStatus, string) {
	if dirty {
		return types.BrowserStatusStale, "Dirty"
	}
	return types.BrowserStatusValid, ""
}

func modelNode(job *Job, bodyNames []string, st jobTreeState) wire.BrowserNodeSpec {
	kids := make([]wire.BrowserNodeSpec, 0, len(job.ModelBodies))
	for _, idx := range job.ModelBodies {
		kids = append(kids, wire.BrowserNodeSpec{
			ID: fmt.Sprintf("model:%d", idx), Label: bodyName(bodyNames, idx), IconSVG: nodeIconModel,
		})
	}
	return wire.BrowserNodeSpec{
		ID: "model", Label: "Model", IconSVG: nodeIconModel,
		Selected: st.mode == InspectorModeModel, Expanded: true, Menu: modelMenuItems(), Children: kids,
	}
}

func stockNode(st jobTreeState) wire.BrowserNodeSpec {
	return wire.BrowserNodeSpec{
		ID: "stock", Label: "Stock", IconSVG: nodeIconStock,
		Visible: boolPtr(st.stockVisible), Menu: stockMenuItems(),
	}
}

func toolsNode(job *Job, st jobTreeState) wire.BrowserNodeSpec {
	kids := make([]wire.BrowserNodeSpec, 0, len(job.Tools))
	for i, tc := range job.Tools {
		kids = append(kids, wire.BrowserNodeSpec{
			ID:       fmt.Sprintf("tool:%d", i),
			Label:    toolLabel(i, tc),
			IconSVG:  iconSVG("cmd-cam-tools-16"),
			Selected: st.mode == InspectorModeToolController && st.editingTool == i,
			Menu:     toolMenuItems(),
		})
	}
	return wire.BrowserNodeSpec{
		ID: "tools", Label: "Tools", IconSVG: iconSVG("cmd-cam-tools-16"), Expanded: true, Children: kids,
	}
}

func opsNode(job *Job, st jobTreeState) wire.BrowserNodeSpec {
	kids := make([]wire.BrowserNodeSpec, 0, len(job.Operations))
	for i, op := range job.Operations {
		kids = append(kids, opNode(i, op, st))
	}
	return wire.BrowserNodeSpec{
		ID: "ops", Label: "Operations", IconSVG: iconSVG("cmd-cam-regen-16"), Expanded: true, Children: kids,
	}
}

func opNode(i int, op Operation, st jobTreeState) wire.BrowserNodeSpec {
	label := fmt.Sprintf("%s — %s", operationKind(op), op.Label())
	if !op.Active() {
		label += " (off)"
	}
	status, badge := opNodeStatus(op.Active(), st.dirty)
	dressups := dressupNodes(i, op)
	return wire.BrowserNodeSpec{
		ID:        fmt.Sprintf("op:%d", i),
		Label:     label,
		IconSVG:   opNodeIcon(op),
		Status:    status,
		BadgeText: badge,
		Visible:   boolPtr(op.Active()),
		Selected:  st.mode == InspectorModeOperation && st.editingOp == i,
		Expanded:  len(dressups) > 0,
		Menu:      opMenuItems(),
		Children:  dressups,
	}
}

func opNodeStatus(active, dirty bool) (types.BrowserNodeStatus, string) {
	if !active {
		return types.BrowserStatusSuppressed, ""
	}
	if dirty {
		return types.BrowserStatusStale, "Dirty"
	}
	return types.BrowserStatusValid, ""
}

func dressupNodes(opIndex int, op Operation) []wire.BrowserNodeSpec {
	holder, ok := op.(dressupHolder)
	if !ok || holder.DressupCount() == 0 {
		return nil
	}
	list := holder.DressupList()
	nodes := make([]wire.BrowserNodeSpec, 0, len(list))
	for dIdx, d := range list {
		nodes = append(nodes, wire.BrowserNodeSpec{
			ID:      fmt.Sprintf("op:%d:dressup:%d", opIndex, dIdx),
			Label:   d.Name(),
			IconSVG: dressupNodeIcon(d.Name()),
			Status:  types.BrowserStatusValid,
		})
	}
	return nodes
}

func dressupNodeIcon(name string) string {
	switch name {
	case "Tags":
		return iconSVG("cmd-cam-tabs-16")
	case "Dogbone":
		return iconSVG("cmd-cam-dogbone-16")
	default:
		return iconSVG("cmd-cam-leadin-16")
	}
}

func bodyName(names []string, idx int) string {
	if idx >= 0 && idx < len(names) && names[idx] != "" {
		return names[idx]
	}
	return fmt.Sprintf("Body %d", idx)
}

func toolLabel(i int, tc ToolController) string {
	if tc.Label != "" {
		return tc.Label
	}
	return fmt.Sprintf("Tool %d", i+1)
}

func opNodeIcon(op Operation) string {
	if key, ok := opKindIconKey[operationKind(op)]; ok {
		if svg := iconSVG(key); svg != "" {
			return svg
		}
	}
	return iconSVG("cmd-cam-regen-16")
}

var opKindIconKey = map[string]string{
	"Drilling":    "cmd-cam-drill-32",
	"Profile":     "cmd-cam-profile-32",
	"Pocket":      "cmd-cam-pocket-32",
	"Adaptive":    "cmd-cam-adaptive-32",
	"Rest":        "cmd-cam-rest-16",
	"Trochoidal":  "cmd-cam-trochoid-16",
	"Face":        "cmd-cam-face-32",
	"Engrave":     "cmd-cam-chamfer-16",
	"Chamfer":     "cmd-cam-chamfer-16",
	"V-Carve":     "cmd-cam-chamfer-16",
	"Slot":        "cmd-cam-slot-32",
	"Probe":       "cmd-cam-probe-32",
	"Tool Probe":  "cmd-cam-probe-32",
	"Helix":       "cmd-cam-helix-32",
	"Thread":      "cmd-cam-tap-16",
	"Counterbore": "cmd-cam-cbore-16",
	"Tapping":     "cmd-cam-tap-16",
	"Custom":      "cmd-cam-regen-16",
	"Countersink": "cmd-cam-cbore-16",
	"Surface":     "cmd-cam-surface-32",
	"Waterline":   "cmd-cam-waterline-32",
}

func jobMenuItems() []wire.BrowserMenuItem {
	return []wire.BrowserMenuItem{
		{ID: "edit", Label: "Edit Job…"},
		{ID: "regen", Label: "Regenerate"},
		{ID: "post", Label: "Post Process (Save G-code)…"},
		{ID: "simulate", Label: "Simulate…"},
	}
}

func opMenuItems() []wire.BrowserMenuItem {
	return []wire.BrowserMenuItem{
		{ID: "edit", Label: "Edit…"},
		{ID: "toggle", Label: "Enable/Disable"},
		{ID: "up", Label: "Move Up"},
		{ID: "down", Label: "Move Down"},
		{ID: "dup", Label: "Duplicate"},
		{ID: "del", Label: "Delete"},
	}
}

func toolMenuItems() []wire.BrowserMenuItem {
	return []wire.BrowserMenuItem{{ID: "edit", Label: "Edit…"}, {ID: "remove", Label: "Remove"}}
}

func stockMenuItems() []wire.BrowserMenuItem {
	return []wire.BrowserMenuItem{{ID: "edit", Label: "Edit Stock…"}}
}

func modelMenuItems() []wire.BrowserMenuItem {
	return []wire.BrowserMenuItem{{ID: "edit", Label: "Edit Model…"}}
}

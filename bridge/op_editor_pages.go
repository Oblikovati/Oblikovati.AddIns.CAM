// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"strings"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
)

var depthParamIDs = map[string]bool{
	"startDepth": true, "finalDepth": true, "clearance": true,
	"coolant": true, "feedScale": true, "pauseAfter": true,
}

// opEditorBody groups an operation's editable parameters into collapsible PanelAccordions:
// primary/sub-section accordions first, then "Depths & Heights", then per-dress-up accordions.
func opEditorBody(op Operation) []wire.PanelControlSpec {
	ed, ok := op.(Editable)
	if !ok {
		return []wire.PanelControlSpec{client.PanelLabel("noedit", "This operation has no editable parameters.")}
	}
	groups := newOpSectionGroups(operationKind(op))
	var depthFields []wire.PanelControlSpec
	for _, p := range ed.Parameters() {
		if depthParamIDs[p.ID] {
			depthFields = append(depthFields, paramControl(p))
			continue
		}
		groups.add(p.Section, paramControl(p))
	}
	out := groups.accordions()
	if len(depthFields) > 0 {
		out = append(out, accordionControl("op_depths", "Depths & Heights", false, depthFields...))
	}
	return append(out, dressupSections(op)...)
}

func dressupSections(op Operation) []wire.PanelControlSpec {
	holder, ok := op.(dressupHolder)
	if !ok {
		return nil
	}
	var sections []wire.PanelControlSpec
	for i, d := range holder.DressupList() {
		if sec, ok := singleDressupAccordion(i, d); ok {
			sections = append(sections, sec)
		}
	}
	return sections
}

func singleDressupAccordion(index int, d Dressup) (wire.PanelControlSpec, bool) {
	ed, ok := d.(DressupEditable)
	if !ok {
		return wire.PanelControlSpec{}, false
	}
	fields := make([]wire.PanelControlSpec, 0, len(ed.Parameters()))
	for _, p := range ed.Parameters() {
		control := paramControl(p)
		control.ID = fmt.Sprintf("dr%d_%s", index, p.ID)
		fields = append(fields, control)
	}
	id := fmt.Sprintf("op_dr%d", index)
	return accordionControl(id, ed.Name()+" dress-up", false, fields...), true
}

type opSectionGroups struct {
	primary string
	order   []string
	byTitle map[string][]wire.PanelControlSpec
}

func newOpSectionGroups(primary string) *opSectionGroups {
	return &opSectionGroups{primary: primary, byTitle: map[string][]wire.PanelControlSpec{}}
}

func (g *opSectionGroups) add(section string, control wire.PanelControlSpec) {
	title := section
	if title == "" {
		title = g.primary
	}
	if _, seen := g.byTitle[title]; !seen {
		g.order = append(g.order, title)
	}
	g.byTitle[title] = append(g.byTitle[title], control)
}

func (g *opSectionGroups) accordions() []wire.PanelControlSpec {
	out := make([]wire.PanelControlSpec, 0, len(g.order))
	for _, title := range g.order {
		out = append(out, accordionControl("op_"+sectionID(title), title, false, g.byTitle[title]...))
	}
	return out
}

func sectionID(title string) string {
	return strings.ToLower(strings.ReplaceAll(title, " ", "_"))
}

func opEditorActions() []wire.PanelControlSpec {
	thirds := []types.GridTrack{client.TrackFr(1), client.TrackFr(1), client.TrackFr(1)}
	actions := accordionControl("op_act", "Actions", true,
		client.PanelGrid("op_act_g", thirds, 4, 4,
			client.PanelButton("toggle", "Enable/Disable", ToggleOpCommandID),
			client.PanelButton("up", "Move Up", MoveOpUpCommandID),
			client.PanelButton("down", "Move Down", MoveOpDownCommandID),
			client.PanelButton("dup", "Duplicate", DuplicateOpCommandID),
			client.PanelButton("addcustom", "Add Custom", AddCustomOpCommandID),
			client.PanelButton("del", "Delete", DeleteOpCommandID)))
	dressups := accordionControl("op_dr", "Dress-ups", true,
		client.PanelGrid("op_dr_g", thirds, 4, 4,
			client.PanelButton("tabs", "Tabs", AddTabsCommandID),
			client.PanelButton("dogbone", "Dogbone", AddDogboneCommandID),
			client.PanelButton("ramp", "Ramp", AddRampCommandID),
			client.PanelButton("leadinout", "Lead In/Out", AddLeadInOutCommandID),
			client.PanelButton("helicalramp", "Helical Ramp", AddHelicalRampCommandID),
			client.PanelButton("cleardr", "Clear", ClearDressupsCommandID)))
	return []wire.PanelControlSpec{actions, dressups}
}

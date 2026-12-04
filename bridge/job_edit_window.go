// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"strconv"

	"oblikovati.org/api/client"
	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/cam/bridge/feeds"
)

// ShowJobEditWindow switches the unified Right Dock CAM Inspector to Job Settings and makes it visible.
//
//	_, err := eng.ShowJobEditWindow()
func (e *Engine) ShowJobEditWindow() (wire.OKResult, error) {
	e.selectInspectorMode(InspectorModeJob)
	return e.registerInspector(true)
}

func (e *Engine) showJobEditAction() (*JobResult, error) {
	if _, err := e.ShowJobEditWindow(); err != nil {
		return nil, err
	}
	return &JobResult{Summary: "CAM: Job Settings open in inspector."}, nil
}

type jobEditValues struct {
	post, material, outputFile, postArguments, orderBy, stockMethod                            string
	feed, spindle, toolDia, stepDown, stepOver, cutDepth, stockXY, stockTop, clearance, retract float64
	spinUp, boxL, boxW, boxH, cylR, cylH                                                       float64
	body, flutes, workOffset, stockExisting                                                    int
	splitOutput                                                                                bool
	wcs                                                                                        map[int]bool
}

func (e *Engine) jobEditValues() jobEditValues {
	e.mu.Lock()
	defer e.mu.Unlock()
	return jobEditValues{
		post: e.postName, material: e.material, feed: e.plungFeed, spindle: e.spindleSpeed,
		toolDia: e.cut.ToolDiameter, stepDown: e.cut.StepDown, stepOver: e.cut.StepOver,
		cutDepth: e.cut.CutDepth, stockXY: e.cut.StockXYMargin, stockTop: e.cut.StockTopMargin,
		clearance: e.cut.ClearanceAbove, retract: e.cut.RetractAbove, spinUp: e.spinUpSecs,
		body: e.targetBody, flutes: e.flutes, workOffset: e.workOffset,
		outputFile: e.outputFile, postArguments: e.postArguments, orderBy: e.orderBy,
		splitOutput: e.splitOutput, wcs: selectedWCS(e.wcs, e.workOffset),
		stockMethod: stockMethodOrExtend(e.stockMethod),
		boxL:        e.stockBoxL, boxW: e.stockBoxW, boxH: e.stockBoxH,
		cylR: e.stockCylR, cylH: e.stockCylH, stockExisting: e.stockExisting,
	}
}

func selectedWCS(wcs map[int]bool, workOffset int) map[int]bool {
	out := map[int]bool{}
	anyChecked := false
	for k, v := range wcs {
		if v {
			out[k] = true
			anyChecked = true
		}
	}
	if !anyChecked {
		out[workOffsetOrOne(workOffset)] = true
	}
	return out
}

func (e *Engine) jobInspectorView() ([]wire.BreadcrumbItem, []wire.PanelControlSpec, *wire.PanelFooterSpec) {
	v := e.jobEditValues()
	crumbs := []wire.BreadcrumbItem{{ID: "job", Label: "Job"}}
	controls := []wire.PanelControlSpec{
		jobSetupAccordion(v),
		jobToolsAccordion(v),
		jobOutputAccordion(v),
		e.jobWorkplanAccordion(),
	}
	footer := &wire.PanelFooterSpec{
		PrimaryLabel:       "Regenerate Job",
		PrimaryCommandID:   RegenerateCommandID,
		SecondaryLabel:     "Post G-Code",
		SecondaryCommandID: SaveGCodeCommandID,
	}
	return crumbs, controls, footer
}

func jobSetupAccordion(v jobEditValues) wire.PanelControlSpec {
	children := []wire.PanelControlSpec{
		client.PanelDropdown("stock_method", "Stock Method", stockMethodOptions(), v.stockMethod),
	}
	children = append(children, stockMethodFields(v)...)
	children = append(children,
		valueEditorUnit("step_down", "Step-down", num(v.stepDown), "mm"),
		valueEditorUnit("cut_depth", "Cut depth (0=thru)", num(v.cutDepth), "mm"),
		valueEditorUnit("clearance", "Clearance above", num(v.clearance), "mm"),
		valueEditorUnit("retract", "Retract above", num(v.retract), "mm"),
		client.PanelTextBox("body", "Body index", strconv.Itoa(v.body)),
		client.PanelButton("je_editmodel", "Edit Model…", ModelSelectCommandID),
	)
	return accordionControl("acc_setup", "Setup & Stock", false, children...)
}

func stockMethodFields(v jobEditValues) []wire.PanelControlSpec {
	switch v.stockMethod {
	case StockBox:
		return []wire.PanelControlSpec{
			valueEditorUnit("stock_box_l", "Stock Length", num(v.boxL), "mm"),
			valueEditorUnit("stock_box_w", "Stock Width", num(v.boxW), "mm"),
			valueEditorUnit("stock_box_h", "Stock Height", num(v.boxH), "mm"),
		}
	case StockCylinder:
		return []wire.PanelControlSpec{
			valueEditorUnit("stock_cyl_r", "Stock Radius", num(v.cylR), "mm"),
			valueEditorUnit("stock_cyl_h", "Stock Height", num(v.cylH), "mm"),
		}
	case StockExisting:
		return []wire.PanelControlSpec{
			client.PanelTextBox("stock_existing_body", "Existing solid index", strconv.Itoa(v.stockExisting)),
		}
	default:
		return []wire.PanelControlSpec{
			valueEditorUnit("stock_xy", "Margin XY", num(v.stockXY), "mm"),
			valueEditorUnit("stock_top", "Margin top", num(v.stockTop), "mm"),
		}
	}
}

func jobToolsAccordion(v jobEditValues) wire.PanelControlSpec {
	return accordionControl("acc_tools", "Tools & Feeds", false,
		client.PanelDropdown("material", "Material", feeds.Materials(), v.material),
		valueEditorUnit("tool_dia", "Tool Diameter", num(v.toolDia), "mm"),
		client.PanelTextBox("flutes", "Flutes", strconv.Itoa(v.flutes)),
		wire.PanelControlSpec{
			Kind: types.PanelReadout, ID: "spindle_rpm", Text: "Spindle Speed",
			Value: num(v.spindle), Unit: "rpm",
		},
		valueEditorUnit("plunge_feed", "Plunge Feed", num(v.feed), "mm/min"),
		valueEditorUnit("spin_up", "Spindle Spin-up", num(v.spinUp), "s"),
		client.PanelTextBox("step_over", "Step-over (×⌀)", num(v.stepOver)),
		client.PanelButton("je_edittool", "Edit Tool Controller…", ToolEditCommandID),
	)
}

func jobOutputAccordion(v jobEditValues) wire.PanelControlSpec {
	return accordionControl("acc_output", "Output & Work Coordinate Systems", true,
		client.PanelTextBox("out_file", "Output file", v.outputFile),
		client.PanelDropdown("post", "Post processor", postOptions(), v.post),
		client.PanelTextBox("post_args", "Arguments", v.postArguments),
		client.PanelTextBox("work_offset", "Work offset (1=G54)", strconv.Itoa(workOffsetOrOne(v.workOffset))),
		wcsChecklist(v),
		client.PanelDropdown("order_by", "Order by", orderByOptions(), orderByOrFixture(v.orderBy)),
		client.PanelCheckBox("split_output", "Split output", v.splitOutput),
	)
}

func wcsChecklist(v jobEditValues) wire.PanelControlSpec {
	thirds := []types.GridTrack{client.TrackFr(1), client.TrackFr(1), client.TrackFr(1)}
	var boxes []wire.PanelControlSpec
	for n := 1; n <= 6; n++ {
		boxes = append(boxes, client.PanelCheckBox(fmt.Sprintf("wcs_%d", n), fmt.Sprintf("G5%d", 3+n), v.wcs[n]))
	}
	return client.PanelGrid("je_wcs_g", thirds, 4, 4, boxes...)
}

func (e *Engine) jobWorkplanAccordion() wire.PanelControlSpec {
	e.mu.Lock()
	job := e.lastJob
	e.mu.Unlock()
	rows := operationListRows(job)
	rows = append(rows, client.PanelButton("je_editop", "Edit Selected Operation…", EditOperationCommandID))
	return accordionControl("acc_workplan", "Workplan Summary", true, rows...)
}

func operationListRows(job *Job) []wire.PanelControlSpec {
	if job == nil || len(job.Operations) == 0 {
		return []wire.PanelControlSpec{client.PanelLabel("je_noops", "No operations yet.")}
	}
	rows := make([]wire.PanelControlSpec, 0, len(job.Operations))
	for i, op := range job.Operations {
		rows = append(rows, client.PanelLabel(fmt.Sprintf("je_op%d", i), operationRow(i, op)))
	}
	return rows
}

func orderByOptions() []string { return []string{"Fixture", "Tool", "Operation"} }

func orderByOrFixture(v string) string {
	if v == "Tool" || v == "Operation" {
		return v
	}
	return "Fixture"
}

func postOptions() []string {
	return []string{"linuxcnc", "grbl", "fanuc", "marlin", "haas", "heidenhain"}
}

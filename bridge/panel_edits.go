// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"strconv"
	"strings"

	"oblikovati.org/cam/bridge/feeds"
)

func (e *Engine) applyMaterialFeedsLocked() {
	rec, err := feeds.Recommend(e.material, e.cut.ToolDiameter, e.flutes)
	if err != nil {
		return
	}
	e.spindleSpeed = float64(rec.RPM)
	e.plungFeed = rec.FeedRate / 3
}

// applyPanelEdit updates Job Setup, Stock, Cutting, or WCS Output parameters from an inspector edit.
func (e *Engine) applyPanelEdit(controlID, value string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.applyToolAndCutEditLocked(controlID, value) {
		e.markJobDirtyLocked()
		return
	}
	if e.applyStockEditLocked(controlID, value) {
		e.markJobDirtyLocked()
		return
	}
	if e.applyOutputEditLocked(controlID, value) {
		e.markJobDirtyLocked()
		return
	}
	e.applyWCSEditLocked(controlID, value)
}

func (e *Engine) markJobDirtyLocked() {
	if e.lastJob != nil {
		e.jobDirty = true
	}
}

func (e *Engine) applyToolAndCutEditLocked(controlID, value string) bool {
	if e.applySpindleMaterialEditLocked(controlID, value) {
		return true
	}
	return e.applyDepthEnvelopeEditLocked(controlID, value)
}

func (e *Engine) applySpindleMaterialEditLocked(controlID, value string) bool {
	switch controlID {
	case "plunge_feed":
		e.plungFeed = panelNum(value, e.plungFeed)
	case "material":
		if _, ok := feeds.Lookup(value); ok {
			e.material = strings.ToLower(strings.TrimSpace(value))
			e.applyMaterialFeedsLocked()
		}
	case "tool_dia":
		if d := panelNum(value, e.cut.ToolDiameter); d > 0 {
			e.cut.ToolDiameter = d
			e.applyMaterialFeedsLocked()
		}
	case "flutes":
		if f := int(panelNum(value, float64(e.flutes))); f > 0 {
			e.flutes = f
			e.applyMaterialFeedsLocked()
		}
	case "spin_up":
		if s := panelNum(value, e.spinUpSecs); s >= 0 {
			e.spinUpSecs = s
		}
	default:
		return false
	}
	return true
}

func (e *Engine) applyDepthEnvelopeEditLocked(controlID, value string) bool {
	switch controlID {
	case "body":
		if b := int(panelNum(value, float64(e.targetBody))); b >= 0 {
			e.targetBody = b
		}
	case "step_down":
		e.cut.StepDown = panelNum(value, e.cut.StepDown)
	case "step_over":
		if s := panelNum(value, e.cut.StepOver); s > 0 {
			e.cut.StepOver = s
		}
	case "cut_depth":
		e.cut.CutDepth = panelNum(value, e.cut.CutDepth)
	case "clearance":
		e.cut.ClearanceAbove = panelNum(value, e.cut.ClearanceAbove)
	case "retract":
		e.cut.RetractAbove = panelNum(value, e.cut.RetractAbove)
	default:
		return false
	}
	return true
}

func (e *Engine) applyStockEditLocked(controlID, value string) bool {
	switch controlID {
	case "stock_method":
		e.stockMethod = stockMethodOrExtend(value)
	case "stock_xy":
		e.cut.StockXYMargin = panelNum(value, e.cut.StockXYMargin)
	case "stock_top":
		e.cut.StockTopMargin = panelNum(value, e.cut.StockTopMargin)
	case "stock_box_l":
		e.stockBoxL = panelNum(value, e.stockBoxL)
	case "stock_box_w":
		e.stockBoxW = panelNum(value, e.stockBoxW)
	case "stock_box_h":
		e.stockBoxH = panelNum(value, e.stockBoxH)
	default:
		return e.applyCylOrExistingStockLocked(controlID, value)
	}
	return true
}

func (e *Engine) applyCylOrExistingStockLocked(controlID, value string) bool {
	switch controlID {
	case "stock_cyl_r":
		e.stockCylR = panelNum(value, e.stockCylR)
	case "stock_cyl_h":
		e.stockCylH = panelNum(value, e.stockCylH)
	case "stock_existing_body":
		if b := int(panelNum(value, float64(e.stockExisting))); b >= 0 {
			e.stockExisting = b
		}
	default:
		return false
	}
	return true
}

func (e *Engine) applyOutputEditLocked(controlID, value string) bool {
	switch controlID {
	case "post":
		if v := strings.TrimSpace(value); isSupportedPost(v) {
			e.postName = v
		}
	case "work_offset":
		if w := int(panelNum(value, float64(workOffsetOrOne(e.workOffset)))); w >= 1 && w <= 6 {
			e.workOffset = w
		}
	case "out_file":
		e.outputFile = strings.TrimSpace(value)
	case "post_args":
		e.postArguments = value
	case "order_by":
		if value == "Fixture" || value == "Tool" || value == "Operation" {
			e.orderBy = value
		}
	case "split_output":
		e.splitOutput = value == "true"
	default:
		return false
	}
	return true
}

func (e *Engine) applyWCSEditLocked(controlID, value string) {
	if !strings.HasPrefix(controlID, "wcs_") {
		return
	}
	n, err := strconv.Atoi(strings.TrimPrefix(controlID, "wcs_"))
	if err != nil || n < 1 || n > 6 {
		return
	}
	if e.wcs == nil {
		e.wcs = map[int]bool{}
	}
	e.wcs[n] = value == "true"
	e.workOffset = lowestWCS(e.wcs)
	e.markJobDirtyLocked()
}

func lowestWCS(wcs map[int]bool) int {
	for n := 1; n <= 6; n++ {
		if wcs[n] {
			return n
		}
	}
	return 1
}

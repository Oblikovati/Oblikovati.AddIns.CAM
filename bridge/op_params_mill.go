// SPDX-License-Identifier: GPL-2.0-only

package bridge

import "oblikovati.org/cam/bridge/gen"

// Parameters lists the editable profile parameters with explicit mm units.
//
//	params := op.Parameters()
func (op *ProfileOp) Parameters() []OpParam {
	var params []OpParam
	params = append(params, sec("Profile",
		choiceParam("side", "Side", op.Side, gen.SideOutside, gen.SideInside, gen.SideOn),
		unitParam("offsetExtra", "Extra stock", "mm", op.OffsetExtra),
		boolParam("climb", "Climb", op.Climb))...)
	params = append(params, sec("Roughing",
		unitParam("stepDown", "Step-down", "mm", op.StepDown),
		numberParam("roughingPasses", "Roughing passes", float64(op.RoughingPasses)),
		unitParam("roughStep", "Roughing step", "mm", op.RoughStep))...)
	return append(params, depthParams(op.OpBase)...)
}

// SetParameter applies one profile parameter edit.
//
//	ok := op.SetParameter("stepDown", "1.5")
func (op *ProfileOp) SetParameter(id, value string) bool {
	switch id {
	case "side":
		op.Side = value
	case "offsetExtra":
		op.OffsetExtra = panelNum(value, op.OffsetExtra)
	case "stepDown":
		op.StepDown = panelNum(value, op.StepDown)
	case "roughingPasses":
		op.RoughingPasses = int(panelNum(value, float64(op.RoughingPasses)))
	case "roughStep":
		op.RoughStep = panelNum(value, op.RoughStep)
	case "climb":
		op.Climb = parseBool(value)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable pocket parameters with explicit mm units.
//
//	params := op.Parameters()
func (op *PocketOp) Parameters() []OpParam {
	var params []OpParam
	params = append(params, sec("Pocket",
		numberParam("stepOver", "Step-over (×⌀)", op.StepOver),
		unitParam("stepDown", "Step-down", "mm", op.StepDown),
		unitParam("finishAllowance", "Finish allowance", "mm", op.FinishAllowance),
		boolParam("climb", "Climb", op.Climb))...)
	params = append(params, sec("Pattern",
		choiceParam("pattern", "Pattern", pocketPatternOf(op.Pattern), gen.PocketOffset, gen.PocketZigzag),
		boolParam("oneWay", "One-direction (zigzag)", op.OneWay),
		unitParam("retractThreshold", "Keep-down threshold", "mm", op.RetractThreshold))...)
	return append(params, depthParams(op.OpBase)...)
}

func pocketPatternOf(pattern string) string {
	if pattern == "" {
		return gen.PocketOffset
	}
	return pattern
}

// SetParameter applies one pocket parameter edit.
//
//	ok := op.SetParameter("stepOver", "0.4")
func (op *PocketOp) SetParameter(id, value string) bool {
	switch id {
	case "stepOver":
		op.StepOver = panelNum(value, op.StepOver)
	case "stepDown":
		op.StepDown = panelNum(value, op.StepDown)
	case "finishAllowance":
		op.FinishAllowance = panelNum(value, op.FinishAllowance)
	case "climb":
		op.Climb = parseBool(value)
	default:
		return op.setPocketPatternOrDepth(id, value)
	}
	return true
}

func (op *PocketOp) setPocketPatternOrDepth(id, value string) bool {
	switch id {
	case "pattern":
		op.Pattern = value
	case "oneWay":
		op.OneWay = parseBool(value)
	case "retractThreshold":
		op.RetractThreshold = panelNum(value, op.RetractThreshold)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable adaptive clearing parameters with explicit mm units.
//
//	params := op.Parameters()
func (op *AdaptiveOp) Parameters() []OpParam {
	var params []OpParam
	params = append(params, sec("Adaptive",
		numberParam("stepOver", "Engagement (×⌀)", op.StepOver),
		boolParam("climb", "Climb", op.Climb))...)
	params = append(params, sec("Stock",
		unitParam("stepDown", "Step-down", "mm", op.StepDown),
		unitParam("finishAllowance", "Finish allowance", "mm", op.FinishAllowance))...)
	return append(params, depthParams(op.OpBase)...)
}

// SetParameter applies one adaptive clearing parameter edit.
//
//	ok := op.SetParameter("stepOver", "0.15")
func (op *AdaptiveOp) SetParameter(id, value string) bool {
	switch id {
	case "stepOver":
		op.StepOver = panelNum(value, op.StepOver)
	case "stepDown":
		op.StepDown = panelNum(value, op.StepDown)
	case "finishAllowance":
		op.FinishAllowance = panelNum(value, op.FinishAllowance)
	case "climb":
		op.Climb = parseBool(value)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable rest-machining parameters with explicit mm units.
//
//	params := op.Parameters()
func (op *RestOp) Parameters() []OpParam {
	var params []OpParam
	params = append(params, sec("Rest",
		unitParam("prevTool", "Previous tool ⌀", "mm", op.PrevToolDiameter))...)
	params = append(params, sec("Clearing",
		numberParam("stepOver", "Step-over (×⌀)", op.StepOver),
		unitParam("stepDown", "Step-down", "mm", op.StepDown),
		boolParam("climb", "Climb", op.Climb))...)
	return append(params, depthParams(op.OpBase)...)
}

// SetParameter applies one rest-machining parameter edit.
//
//	ok := op.SetParameter("prevTool", "12")
func (op *RestOp) SetParameter(id, value string) bool {
	switch id {
	case "prevTool":
		op.PrevToolDiameter = panelNum(value, op.PrevToolDiameter)
	case "stepOver":
		op.StepOver = panelNum(value, op.StepOver)
	case "stepDown":
		op.StepDown = panelNum(value, op.StepDown)
	case "climb":
		op.Climb = parseBool(value)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable slot parameters with explicit mm units.
//
//	params := op.Parameters()
func (op *SlotOp) Parameters() []OpParam {
	var params []OpParam
	params = append(params, sec("Slot",
		unitParam("width", "Width", "mm", op.Width))...)
	params = append(params, sec("Clearing",
		numberParam("stepOver", "Step-over (×⌀)", op.StepOver),
		unitParam("stepDown", "Step-down", "mm", op.StepDown),
		boolParam("climb", "Climb", op.Climb))...)
	return append(params, depthParams(op.OpBase)...)
}

// SetParameter applies one slot parameter edit.
//
//	ok := op.SetParameter("width", "10")
func (op *SlotOp) SetParameter(id, value string) bool {
	switch id {
	case "width":
		op.Width = panelNum(value, op.Width)
	case "stepOver":
		op.StepOver = panelNum(value, op.StepOver)
	case "stepDown":
		op.StepDown = panelNum(value, op.StepDown)
	case "climb":
		op.Climb = parseBool(value)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable trochoidal parameters with explicit mm units.
//
//	params := op.Parameters()
func (op *TrochoidalOp) Parameters() []OpParam {
	var params []OpParam
	params = append(params, sec("Trochoidal",
		unitParam("loopRadius", "Loop radius", "mm", op.LoopRadius),
		unitParam("advance", "Advance", "mm", op.Advance))...)
	params = append(params, sec("Path",
		choiceParam("side", "Side", op.Side, gen.SideOutside, gen.SideInside, gen.SideOn),
		unitParam("stepDown", "Step-down", "mm", op.StepDown))...)
	return append(params, depthParams(op.OpBase)...)
}

// SetParameter applies one trochoidal parameter edit.
//
//	ok := op.SetParameter("loopRadius", "8")
func (op *TrochoidalOp) SetParameter(id, value string) bool {
	switch id {
	case "loopRadius":
		op.LoopRadius = panelNum(value, op.LoopRadius)
	case "advance":
		op.Advance = panelNum(value, op.Advance)
	case "side":
		op.Side = value
	case "stepDown":
		op.StepDown = panelNum(value, op.StepDown)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable facing parameters with explicit mm and deg units.
//
//	params := op.Parameters()
func (op *MillFaceOp) Parameters() []OpParam {
	var params []OpParam
	params = append(params, sec("Facing",
		numberParam("stepOver", "Step-over (×⌀)", op.StepOver),
		unitParam("stepDown", "Step-down", "mm", op.StepDown))...)
	params = append(params, sec("Pattern",
		choiceParam("pattern", "Pattern", facingPatternOf(op),
			gen.FacePatternZigzag, gen.FacePatternDirectional, gen.FacePatternBidirectional, gen.FacePatternSpiral),
		unitParam("angle", "Raster angle", "deg", op.Angle))...)
	return append(params, depthParams(op.OpBase)...)
}

func facingPatternOf(op *MillFaceOp) string {
	if op.Pattern != "" {
		return op.Pattern
	}
	if op.Spiral {
		return gen.FacePatternSpiral
	}
	return gen.FacePatternZigzag
}

// SetParameter applies one facing parameter edit.
//
//	ok := op.SetParameter("angle", "45")
func (op *MillFaceOp) SetParameter(id, value string) bool {
	switch id {
	case "stepOver":
		op.StepOver = panelNum(value, op.StepOver)
	case "stepDown":
		op.StepDown = panelNum(value, op.StepDown)
	case "pattern":
		op.Pattern = value
		op.Spiral = false
	case "angle":
		op.Angle = panelNum(value, op.Angle)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable engraving parameters.
//
//	params := op.Parameters()
func (op *EngraveOp) Parameters() []OpParam {
	return append([]OpParam{boolParam("climb", "Climb", op.Climb)}, depthParams(op.OpBase)...)
}

// SetParameter applies one engraving parameter edit.
//
//	ok := op.SetParameter("climb", "no")
func (op *EngraveOp) SetParameter(id, value string) bool {
	if id == "climb" {
		op.Climb = parseBool(value)
		return true
	}
	return setDepthParam(&op.OpBase, id, value)
}

// Parameters lists the editable chamfer parameters with explicit mm and deg units.
//
//	params := op.Parameters()
func (op *ChamferOp) Parameters() []OpParam {
	var params []OpParam
	params = append(params, sec("Chamfer",
		unitParam("width", "Width", "mm", op.Width),
		unitParam("toolAngle", "Tool angle", "deg", op.ToolAngle))...)
	params = append(params, sec("Path",
		choiceParam("side", "Side", op.Side, gen.SideOutside, gen.SideInside, gen.SideOn),
		numberParam("passes", "Flank passes", float64(op.Passes)),
		boolParam("climb", "Climb", op.Climb))...)
	return append(params, depthParams(op.OpBase)...)
}

// SetParameter applies one chamfer parameter edit.
//
//	ok := op.SetParameter("width", "1.5")
func (op *ChamferOp) SetParameter(id, value string) bool {
	switch id {
	case "width":
		op.Width = panelNum(value, op.Width)
	case "toolAngle":
		op.ToolAngle = panelNum(value, op.ToolAngle)
	case "side":
		op.Side = value
	case "passes":
		op.Passes = int(panelNum(value, float64(op.Passes)))
	case "climb":
		op.Climb = parseBool(value)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable V-carve parameters with explicit mm and deg units.
//
//	params := op.Parameters()
func (op *VCarveOp) Parameters() []OpParam {
	var params []OpParam
	params = append(params, sec("V-Carve",
		unitParam("toolAngle", "Tool angle", "deg", op.ToolAngle),
		unitParam("tipDiameter", "Tip diameter", "mm", op.TipDiameter))...)
	params = append(params, sec("Path",
		unitParam("stepDown", "Step-down", "mm", op.StepDown))...)
	return append(params, depthParams(op.OpBase)...)
}

// SetParameter applies one V-carve parameter edit.
//
//	ok := op.SetParameter("toolAngle", "60")
func (op *VCarveOp) SetParameter(id, value string) bool {
	switch id {
	case "toolAngle":
		op.ToolAngle = panelNum(value, op.ToolAngle)
	case "tipDiameter":
		op.TipDiameter = panelNum(value, op.TipDiameter)
	case "stepDown":
		op.StepDown = panelNum(value, op.StepDown)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable 3D-surface parameters with explicit mm units.
//
//	params := op.Parameters()
func (op *SurfaceOp) Parameters() []OpParam {
	var params []OpParam
	params = append(params, sec("Surface",
		unitParam("stepOver", "Pass spacing", "mm", op.StepOver),
		boolParam("zigzag", "Zigzag", op.Zigzag))...)
	params = append(params, sec("Sampling",
		unitParam("sampling", "Sampling", "mm", op.Sampling))...)
	return append(params, depthParams(op.OpBase)...)
}

// SetParameter applies one 3D-surface parameter edit.
//
//	ok := op.SetParameter("stepOver", "1.2")
func (op *SurfaceOp) SetParameter(id, value string) bool {
	switch id {
	case "stepOver":
		op.StepOver = panelNum(value, op.StepOver)
	case "sampling":
		op.Sampling = panelNum(value, op.Sampling)
	case "zigzag":
		op.Zigzag = parseBool(value)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable waterline parameters with explicit mm units.
//
//	params := op.Parameters()
func (op *WaterlineOp) Parameters() []OpParam {
	return append([]OpParam{
		unitParam("stepOver", "Grid", "mm", op.StepOver),
		unitParam("stepDown", "Level step", "mm", op.StepDown),
	}, depthParams(op.OpBase)...)
}

// SetParameter applies one waterline parameter edit.
//
//	ok := op.SetParameter("stepDown", "2")
func (op *WaterlineOp) SetParameter(id, value string) bool {
	switch id {
	case "stepOver":
		op.StepOver = panelNum(value, op.StepOver)
	case "stepDown":
		op.StepDown = panelNum(value, op.StepDown)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable custom-operation parameters.
//
//	params := op.Parameters()
func (op *CustomOp) Parameters() []OpParam {
	return append([]OpParam{
		{ID: "gcode", Label: "G-code", Value: op.GCode, Kind: "text"},
	}, depthParams(op.OpBase)...)
}

// SetParameter applies one custom-operation parameter edit.
//
//	ok := op.SetParameter("gcode", "M0")
func (op *CustomOp) SetParameter(id, value string) bool {
	if id == "gcode" {
		op.GCode = value
		return true
	}
	return setDepthParam(&op.OpBase, id, value)
}

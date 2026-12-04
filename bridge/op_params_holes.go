// SPDX-License-Identifier: GPL-2.0-only

package bridge

import "oblikovati.org/cam/bridge/gen"

// Parameters lists the editable drilling parameters with explicit mm and s units.
//
//	params := op.Parameters()
func (op *DrillingOp) Parameters() []OpParam {
	var params []OpParam
	params = append(params, sec("Drilling",
		unitParam("drillDepth", "Drill depth (0=thru)", "mm", op.Depth),
		numberParam("repeat", "Repeat", float64(op.Repeat)))...)
	params = append(params, sec("Peck",
		unitParam("peckDepth", "Peck depth", "mm", op.PeckDepth),
		boolParam("chipBreak", "Chip-break", op.ChipBreak))...)
	params = append(params, sec("Dwell",
		unitParam("dwellTime", "Dwell", "s", op.DwellTime))...)
	params = append(params, sec("Retract",
		boolParam("feedRetract", "Feed retract", op.FeedRetract),
		boolParam("retractToR", "Retract to R (G99)", op.RetractToR))...)
	return append(params, depthParams(op.OpBase)...)
}

// SetParameter applies one drilling parameter edit.
//
//	ok := op.SetParameter("peckDepth", "2.5")
func (op *DrillingOp) SetParameter(id, value string) bool {
	switch id {
	case "drillDepth":
		op.Depth = panelNum(value, op.Depth)
	case "peckDepth":
		op.PeckDepth = panelNum(value, op.PeckDepth)
	case "dwellTime":
		op.DwellTime = panelNum(value, op.DwellTime)
	case "repeat":
		op.Repeat = int(panelNum(value, float64(op.Repeat)))
	default:
		return op.setDrillFlagOrDepth(id, value)
	}
	return true
}

func (op *DrillingOp) setDrillFlagOrDepth(id, value string) bool {
	switch id {
	case "chipBreak":
		op.ChipBreak = parseBool(value)
	case "feedRetract":
		op.FeedRetract = parseBool(value)
	case "retractToR":
		op.RetractToR = parseBool(value)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable helix parameters with explicit mm units.
//
//	params := op.Parameters()
func (op *HelixOp) Parameters() []OpParam {
	var params []OpParam
	params = append(params, sec("Bore",
		unitParam("holeRadius", "Hole radius", "mm", op.HoleRadius))...)
	params = append(params, sec("Helix",
		unitParam("pitch", "Pitch", "mm", op.Pitch),
		choiceParam("direction", "Direction", op.Direction, gen.HelixCW, gen.HelixCCW))...)
	return append(params, depthParams(op.OpBase)...)
}

// SetParameter applies one helix parameter edit.
//
//	ok := op.SetParameter("holeRadius", "9")
func (op *HelixOp) SetParameter(id, value string) bool {
	switch id {
	case "holeRadius":
		op.HoleRadius = panelNum(value, op.HoleRadius)
	case "pitch":
		op.Pitch = panelNum(value, op.Pitch)
	case "direction":
		op.Direction = value
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable thread-milling parameters with explicit mm units.
//
//	params := op.Parameters()
func (op *ThreadMillOp) Parameters() []OpParam {
	return append([]OpParam{
		unitParam("majorDia", "Major ⌀", "mm", op.MajorDiameter),
		unitParam("pitch", "Pitch", "mm", op.Pitch),
		boolParam("internal", "Internal", op.Internal),
		boolParam("climb", "Climb", op.Climb),
	}, depthParams(op.OpBase)...)
}

// SetParameter applies one thread-milling parameter edit.
//
//	ok := op.SetParameter("majorDia", "12")
func (op *ThreadMillOp) SetParameter(id, value string) bool {
	switch id {
	case "majorDia":
		op.MajorDiameter = panelNum(value, op.MajorDiameter)
	case "pitch":
		op.Pitch = panelNum(value, op.Pitch)
	case "internal":
		op.Internal = parseBool(value)
	case "climb":
		op.Climb = parseBool(value)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable counterbore parameters with explicit mm units.
//
//	params := op.Parameters()
func (op *CounterboreOp) Parameters() []OpParam {
	var params []OpParam
	params = append(params, sec("Counterbore",
		unitParam("diameter", "Recess ⌀", "mm", op.Diameter),
		unitParam("depth", "Recess depth", "mm", op.Depth))...)
	params = append(params, sec("Helical Bore",
		unitParam("pitch", "Pitch", "mm", op.Pitch))...)
	return append(params, depthParams(op.OpBase)...)
}

// SetParameter applies one counterbore parameter edit.
//
//	ok := op.SetParameter("diameter", "14")
func (op *CounterboreOp) SetParameter(id, value string) bool {
	switch id {
	case "diameter":
		op.Diameter = panelNum(value, op.Diameter)
	case "depth":
		op.Depth = panelNum(value, op.Depth)
	case "pitch":
		op.Pitch = panelNum(value, op.Pitch)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable tapping parameters with explicit mm and s units.
//
//	params := op.Parameters()
func (op *TappingOp) Parameters() []OpParam {
	var params []OpParam
	params = append(params, sec("Tapping",
		unitParam("pitch", "Thread pitch", "mm", op.Pitch),
		boolParam("lefthand", "Left-hand thread", op.LeftHand))...)
	params = append(params, sec("Dwell",
		unitParam("dwell", "Bottom dwell", "s", op.DwellTime))...)
	return append(params, depthParams(op.OpBase)...)
}

// SetParameter applies one tapping parameter edit.
//
//	ok := op.SetParameter("pitch", "1.25")
func (op *TappingOp) SetParameter(id, value string) bool {
	switch id {
	case "pitch":
		op.Pitch = panelNum(value, op.Pitch)
	case "lefthand":
		op.LeftHand = parseBool(value)
	case "dwell":
		op.DwellTime = panelNum(value, op.DwellTime)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable countersink parameters with explicit mm and deg units.
//
//	params := op.Parameters()
func (op *CountersinkOp) Parameters() []OpParam {
	return append([]OpParam{
		unitParam("diameter", "Rim ⌀", "mm", op.Diameter),
		unitParam("toolAngle", "Tool angle", "deg", op.ToolAngle),
	}, depthParams(op.OpBase)...)
}

// SetParameter applies one countersink parameter edit.
//
//	ok := op.SetParameter("toolAngle", "82")
func (op *CountersinkOp) SetParameter(id, value string) bool {
	switch id {
	case "diameter":
		op.Diameter = panelNum(value, op.Diameter)
	case "toolAngle":
		op.ToolAngle = panelNum(value, op.ToolAngle)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable probe parameters with explicit mm/min units.
//
//	params := op.Parameters()
func (op *ProbeOp) Parameters() []OpParam {
	return append([]OpParam{
		unitParam("probeFeed", "Probe feed", "mm/min", op.ProbeFeed),
		numberParam("workOffset", "Work offset (1=G54…6=G59)", float64(op.WorkOffset)),
	}, depthParams(op.OpBase)...)
}

// SetParameter applies one probe parameter edit.
//
//	ok := op.SetParameter("probeFeed", "150")
func (op *ProbeOp) SetParameter(id, value string) bool {
	switch id {
	case "probeFeed":
		op.ProbeFeed = panelNum(value, op.ProbeFeed)
	case "workOffset":
		op.WorkOffset = int(panelNum(value, float64(op.WorkOffset)))
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

// Parameters lists the editable tool-length probe parameters with explicit mm and mm/min units.
//
//	params := op.Parameters()
func (op *ToolLengthProbeOp) Parameters() []OpParam {
	var params []OpParam
	params = append(params, sec("Tool Setter",
		unitParam("setterX", "Setter X", "mm", op.SetterX),
		unitParam("setterY", "Setter Y", "mm", op.SetterY),
		unitParam("setterTop", "Setter top Z", "mm", op.SetterTop))...)
	params = append(params, sec("Probe",
		numberParam("toolNumber", "Tool number", float64(op.ToolNumber)),
		unitParam("probeFeed", "Probe feed", "mm/min", op.ProbeFeed))...)
	return append(params, depthParams(op.OpBase)...)
}

// SetParameter applies one tool-length probe parameter edit.
//
//	ok := op.SetParameter("setterTop", "30")
func (op *ToolLengthProbeOp) SetParameter(id, value string) bool {
	switch id {
	case "setterX":
		op.SetterX = panelNum(value, op.SetterX)
	case "setterY":
		op.SetterY = panelNum(value, op.SetterY)
	case "setterTop":
		op.SetterTop = panelNum(value, op.SetterTop)
	case "toolNumber":
		op.ToolNumber = int(panelNum(value, float64(op.ToolNumber)))
	case "probeFeed":
		op.ProbeFeed = panelNum(value, op.ProbeFeed)
	default:
		return setDepthParam(&op.OpBase, id, value)
	}
	return true
}

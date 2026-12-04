// SPDX-License-Identifier: GPL-2.0-only

package bridge

import "strconv"

// OpParam describes one editable operation or dress-up parameter in the CAM Inspector.
// Numeric parameters with Unit set render as PanelValueEditor controls with explicit units.
type OpParam struct {
	ID      string
	Label   string
	Value   string
	Kind    string
	Unit    string
	Choices []string
	Section string
}

func sec(section string, params ...OpParam) []OpParam {
	for i := range params {
		params[i].Section = section
	}
	return params
}

// Editable is implemented by operations whose parameters can be inspected and modified.
type Editable interface {
	Operation
	Parameters() []OpParam
	SetParameter(id, value string) bool
}

func numberParam(id, label string, value float64) OpParam {
	return OpParam{ID: id, Label: label, Value: formatParamNumber(value), Kind: "number"}
}

func unitParam(id, label, unit string, value float64) OpParam {
	return OpParam{ID: id, Label: label, Value: formatParamNumber(value), Kind: "number", Unit: unit}
}

func choiceParam(id, label, value string, choices ...string) OpParam {
	return OpParam{ID: id, Label: label, Value: value, Kind: "choice", Choices: choices}
}

func boolParam(id, label string, value bool) OpParam {
	return choiceParam(id, label, boolWord(value), "yes", "no")
}

func formatParamNumber(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

func boolWord(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func parseBool(value string) bool { return value == "yes" }

func depthParams(b OpBase) []OpParam {
	return []OpParam{
		{ID: "label", Label: "Name", Value: b.OpLabel, Kind: "text"},
		unitParam("startDepth", "Start depth", "mm", b.StartDepth),
		unitParam("finalDepth", "Final depth", "mm", b.FinalDepth),
		unitParam("clearance", "Clearance", "mm", b.ClearanceHeight),
		choiceParam("coolant", "Coolant", b.CoolantMode(), CoolantNone, CoolantFlood, CoolantMist),
		numberParam("feedScale", "Feed override (×, 0=full)", b.FeedScale),
		boolParam("pauseAfter", "Pause after (M1)", b.PauseAfter),
	}
}

func setDepthParam(b *OpBase, id, value string) bool {
	switch id {
	case "label":
		if value != "" {
			b.OpLabel = value
		}
	case "startDepth":
		b.StartDepth = panelNum(value, b.StartDepth)
	case "finalDepth":
		b.FinalDepth = panelNum(value, b.FinalDepth)
	case "clearance":
		b.ClearanceHeight = panelNum(value, b.ClearanceHeight)
	case "coolant":
		b.Coolant = value
	case "pauseAfter":
		b.PauseAfter = parseBool(value)
	case "feedScale":
		b.FeedScale = panelNum(value, b.FeedScale)
	default:
		return false
	}
	return true
}

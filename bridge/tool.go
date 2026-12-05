// SPDX-License-Identifier: GPL-2.0-only

package bridge

// ToolBit is the cutting tool's geometry: its diameter, a shape tag, and cutting-edge
// height. The milestone-1 drilling slice only needs the diameter and a type tag; the
// parametric shape comes later.
// Lengths are millimetres — the G-code/tooling convention.
// HolderSegment is one stepped cylinder/cone tier of a tool holder measured upward from the tool
// gauge line (#159).
type HolderSegment struct {
	LowerDiameter float64 `json:"lowerDiameter"` // mm at bottom of segment
	UpperDiameter float64 `json:"upperDiameter"` // mm at top of segment
	Height        float64 `json:"height"`        // mm axial length of segment
}

// ToolHolder models a stepped tool-holder envelope for 3+2 and 5-axis collision checks (#159).
type ToolHolder struct {
	Name     string          `json:"name,omitempty"`
	Segments []HolderSegment `json:"segments,omitempty"`
}

// RadiusAtHeight returns the holder's outer radius (mm) at axial distance zAboveStickout above the
// start of the holder, or 0 if zAboveStickout is outside the holder span (#159).
func (h *ToolHolder) RadiusAtHeight(zAboveStickout float64) float64 {
	if h == nil || zAboveStickout < 0 {
		return 0
	}
	z := 0.0
	for _, s := range h.Segments {
		if s.Height <= 0 {
			continue
		}
		if zAboveStickout <= z+s.Height {
			t := (zAboveStickout - z) / s.Height
			d := s.LowerDiameter + (s.UpperDiameter-s.LowerDiameter)*t
			return d / 2
		}
		z += s.Height
	}
	return 0
}

type ToolBit struct {
	Name              string      // human label, e.g. "6mm Drill"
	ShapeType         string      // "drill" | "endmill" | "ballend" | "bullnose" | "vbit" | …
	Diameter          float64     // cutting diameter (mm)
	CuttingEdgeHeight float64     // flute / usable cutting length (mm)
	Flutes            int         // number of cutting edges (drives the feeds & speeds feed)
	TipAngle          float64     `json:"tipAngle,omitempty"`      // included tip angle (deg) for drills / V-bits (#159)
	FlatRadius        float64     `json:"flatRadius,omitempty"`    // flat tip radius (mm) for chamfer / V-bits (#159)
	CornerRadius      float64     `json:"cornerRadius,omitempty"`  // corner radius (mm) for bull-nose mills (#159)
	ShankDiameter     float64     `json:"shankDiameter,omitempty"` // shank diameter (mm) (#159)
	OverallLength     float64     `json:"overallLength,omitempty"` // total tool stickout (mm) (#159)
	Material          string      `json:"material,omitempty"`      // "HSS" | "Carbide" (#159)
	Holder            *ToolHolder `json:"holder,omitempty"`        // optional tool-holder envelope (#159)
}

// EnvelopeRadiusAt returns the full tool+holder assembly radius (mm) at height z above the cutter
// tip, supporting 3+2 and simultaneous 5-axis holder collision checks (#159).
func (tb ToolBit) EnvelopeRadiusAt(z float64) float64 {
	if z < 0 {
		return 0
	}
	stickout := tb.OverallLength
	if stickout <= 0 {
		stickout = tb.CuttingEdgeHeight
		if stickout <= 0 {
			stickout = 30
		}
	}
	if z > stickout && tb.Holder != nil {
		return tb.Holder.RadiusAtHeight(z - stickout)
	}
	if tb.CuttingEdgeHeight > 0 && z > tb.CuttingEdgeHeight && tb.ShankDiameter > 0 {
		return tb.ShankDiameter / 2
	}
	return tb.Diameter / 2
}

// ToolController binds a ToolBit to its machining parameters — the spindle and feed/rapid
// rates an operation reads when it emits moves (ToolNumber, SpindleSpeed/Dir,
// VertFeed/HorizFeed, VertRapid/HorizRapid). Feeds are
// mm/min; the spindle speed is rpm.
type ToolController struct {
	Label        string
	ToolNumber   int
	SpindleSpeed float64 // rpm
	SpindleDir   string  // "Forward" | "Reverse" | "None"
	VertFeed     float64 // plunge feed (mm/min)
	HorizFeed    float64 // cutting feed in the XY plane (mm/min)
	VertRapid    float64 // rapid plunge (mm/min); 0 = machine default (G0)
	HorizRapid   float64 // rapid traverse (mm/min); 0 = machine default (G0)
	SpinUpSecs   float64 // dwell after spindle start so it reaches speed before cutting (s); 0 = none
	Tool         ToolBit
}

// spindleM3M4 returns the spindle-start M code for the controller's direction: M3 forward,
// M4 reverse, empty when the spindle is left off. (M3/M4 per RS-274.)
func (tc ToolController) spindleM3M4() string {
	switch tc.SpindleDir {
	case "Reverse":
		return "M4"
	case "Forward":
		return "M3"
	default:
		return ""
	}
}

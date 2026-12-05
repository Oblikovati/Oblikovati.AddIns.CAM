// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"fmt"
	"math"

	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/geom2d"
)

// SlotParams configure slot / groove milling: cut a channel of a given Width centred on the
// boundary path. A slot exactly the tool's width is a single pass on the path; a wider slot is
// cleared with extra passes offset symmetrically to either side, spaced by the step-over. Unlike
// a pocket (which clears inward from a boundary), the slot is centred on the path — for O-ring
// grooves, channels, and lettering troughs.
type SlotParams struct {
	ToolRadius float64 // mm
	Width      float64 // mm — full slot width (>= tool diameter)
	StepOver   float64 // fraction of tool diameter between side passes (0..1); 0 → 0.75
	Climb      bool    // climb vs conventional
	Open       bool    // true to cut an open polyline slot without closing back to start (#148)
}

// defaultSlotStepOver is the side-pass spacing (fraction of tool diameter) when StepOver is unset.
const defaultSlotStepOver = 0.75

// GenerateSlot cuts a slot of Width centred on the boundary: centerline pass first, then
// symmetric side passes widening outward to ±(Width − toolDiameter)/2 with matching climb
// winding on inner vs outer walls (#148).
func GenerateSlot(boundary geom2d.Polygon, levels []float64, feeds Feeds, p SlotParams) ([]gcode.Command, error) {
	if p.ToolRadius <= 0 {
		return nil, fmt.Errorf("slot needs a positive tool radius, got %g", p.ToolRadius)
	}
	if p.StepOver > 1.0 {
		return nil, fmt.Errorf("slot step-over must be <= 1.0, got %g", p.StepOver)
	}
	minPts := 3
	if p.Open {
		minPts = 2
	}
	if len(boundary) < minPts {
		return nil, fmt.Errorf("slot boundary needs at least %d points, got %d", minPts, len(boundary))
	}
	if p.Width < 2*p.ToolRadius {
		return nil, fmt.Errorf("slot width %g is narrower than the tool diameter %g", p.Width, 2*p.ToolRadius)
	}
	offsets := slotOffsets(p.Width/2-p.ToolRadius, p.stepDistance())
	if p.Open {
		var cmds []gcode.Command
		for _, z := range levels {
			cmds = append(cmds, walkOpenPath(boundary, z, feeds)...)
		}
		return cmds, nil
	}
	passes := slotRings(boundary, offsets)
	if len(passes) == 0 {
		return nil, fmt.Errorf("slot: width %g too wide for the feature (every side pass collapses)", p.Width)
	}
	var cmds []gcode.Command
	for _, z := range levels {
		for _, pass := range passes {
			side := SideInside
			if pass.offset < -1e-9 {
				side = SideOutside // inner wall of a closed groove has material on the inside
			}
			cmds = append(cmds, walkLoop(orientForSide(pass.ring, p.Climb, side), z, feeds)...)
		}
	}
	return cmds, nil
}

// stepDistance is the spacing between side passes in millimetres (step-over fraction × tool
// diameter), defaulting to defaultSlotStepOver of the diameter.
func (p SlotParams) stepDistance() float64 {
	frac := p.StepOver
	if frac <= 0 {
		frac = defaultSlotStepOver
	}
	return frac * 2 * p.ToolRadius
}

// slotOffsets returns pass offsets ordered centerline-first (0), then widening symmetrically
// (-d, +d, ..., -halfClear, +halfClear) so walls are widened after slotting the center (#148).
func slotOffsets(halfClear, spacing float64) []float64 {
	if halfClear <= 1e-9 || spacing <= 0 {
		return []float64{0}
	}
	steps := int(math.Ceil(halfClear / spacing))
	offsets := make([]float64, 0, 2*steps+1)
	offsets = append(offsets, 0)
	for k := 1; k <= steps; k++ {
		d := halfClear * float64(k) / float64(steps)
		offsets = append(offsets, -d, d)
	}
	return offsets
}

type slotPass struct {
	offset float64
	ring   geom2d.Polygon
}

// slotRings offsets the boundary by each pass offset, dropping any that collapse.
func slotRings(boundary geom2d.Polygon, offsets []float64) []slotPass {
	var passes []slotPass
	for _, o := range offsets {
		if math.Abs(o) < 1e-9 {
			passes = append(passes, slotPass{offset: 0, ring: boundary.EnsureCCW()})
			continue
		}
		if ring, ok := geom2d.Offset(boundary, o); ok {
			passes = append(passes, slotPass{offset: o, ring: ring})
		}
	}
	return passes
}

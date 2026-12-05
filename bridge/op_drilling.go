// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"math"

	"oblikovati.org/api/wire"
	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/gen"
)

// DrillTarget is one hole to drill: the hole-axis XY and the top (start) and bottom (end)
// Z, all in millimetres. The Z axis is assumed vertical (milestone-1 drilling handles
// Z-aligned holes; tilted holes need a work-plane transform, a later milestone).
type DrillTarget struct {
	X, Y     float64
	Top      float64
	Bottom   float64
	Diameter float64 // mm; 0 when unknown (#150)
}

// DrillingOp drills a set of circular holes with a canned cycle: the holes are resolved from
// the part's cylindrical
// faces, ordered into a short travel tour, and each emitted as a G81/G82/G83/G85 cycle via the
// drill generator. The
// peck/dwell/feed-retract knobs map straight onto gen.DrillParams.
type DrillingOp struct {
	OpBase
	DwellTime   float64 // G82 dwell (s); >0 selects dwell
	PeckDepth   float64 // G83/G73 peck increment (mm); >0 selects peck
	ChipBreak   bool    // G73 instead of G83
	FeedRetract bool    // G85 (boring/reaming)
	Repeat      int     // L repeat count (<=1 omits L)
	Depth       float64 // blind-hole depth below each hole top (mm); 0 → drill through to the hole bottom
	TipAngle    float64 // drill tip included angle (degrees, e.g. 118); >0 adds tip-length compensation (#150)
	ExtraOffset float64 // extra downward depth offset (mm) (#150)
	RetractToR  bool    // true → G99 (retract to the R plane between holes, fast); false → G98 (retract to clearance, clears clamps)
	Holes       []DrillTarget
}

// Features reports the property groups drilling uses (a tool, depths, heights, and the
// cylindrical-face geometry it is driven by — but no multi-pass step-down: a canned cycle
// drills full depth in one command).
func (op *DrillingOp) Features() FeatureFlag {
	return FeatureTool | FeatureDepths | FeatureHeights | FeatureBaseGeometry
}

// Execute generates the drilling toolpath: rapid to the clearance plane, then for each
// hole rapid over its XY and emit the canned cycle (carrying the plunge feed from the tool
// controller), then cancel the cycle with G80. The standard label/clearance framing is
// applied by OpBase.frame. Returns an error if the tool controller is missing or any
// hole's geometry is illegal (e.g. bottom above top).
func (op *DrillingOp) Execute(job *Job) (gcode.Path, error) {
	tc, err := op.resolveTool(job)
	if err != nil {
		return gcode.Path{}, err
	}
	if len(op.Holes) == 0 {
		return gcode.Path{}, fmt.Errorf("drilling operation %q has no holes to drill", op.OpLabel)
	}

	holes := orderedHoles(op.Holes)
	repeat := op.Repeat
	if repeat < 1 {
		repeat = 1
	}

	cutting := []gcode.Command{
		gcode.NewCommand("G0", map[string]float64{"Z": op.ClearanceHeight}),
		gcode.NewCommand(retractMode(op.RetractToR), nil), // canned-cycle retract mode (modal)
	}
	for _, h := range holes {
		if h.Diameter > 0 && tc.Tool.Diameter > h.Diameter+1e-6 {
			return gcode.Path{}, fmt.Errorf("drilling operation %q: tool ⌀%g exceeds hole ⌀%g at (%g,%g)",
				op.OpLabel, tc.Tool.Diameter, h.Diameter, h.X, h.Y)
		}
		top, bottom := resolveHoleDepths(h, op.OpBase, op.Depth)
		retract := resolveHoleRetract(top, op.OpBase)
		params := gen.DrillParams{
			DwellTime:     op.DwellTime,
			PeckDepth:     op.PeckDepth,
			Repeat:        repeat,
			RetractHeight: &retract,
			ChipBreak:     op.ChipBreak,
			FeedRetract:   op.FeedRetract,
			TipAngleDeg:   op.TipAngle,
			ToolDiameter:  tc.Tool.Diameter,
			ExtraOffset:   op.ExtraOffset,
		}
		cmds, err := gen.GenerateDrill(
			gcode.Vector3{X: h.X, Y: h.Y, Z: top},
			gcode.Vector3{X: h.X, Y: h.Y, Z: bottom},
			params,
		)
		if err != nil {
			return gcode.Path{}, fmt.Errorf("drilling operation %q, hole at (%g,%g): %w", op.OpLabel, h.X, h.Y, err)
		}
		// The canned cycle plunges at the tool controller's vertical feed (scaled by any override).
		cmds[0].Params["F"] = tc.VertFeed * op.feedFactor()
		// Emit the canned cycle directly so modal G81/G82/G83/G73/G85 stays active across holes (#150).
		cutting = append(cutting, cmds...)
	}
	cutting = append(cutting, gcode.NewCommand("G80", nil)) // cancel canned cycle

	return op.frame(cutting), nil
}

// resolveHoleDepths returns a hole's (top, bottom) Z, falling back to OpBase StartDepth/FinalDepth
// when the hole carries no Z span and applying an explicit blind depth override (#150).
func resolveHoleDepths(h DrillTarget, base OpBase, blindDepth float64) (top, bottom float64) {
	top, bottom = h.Top, h.Bottom
	if top == 0 && bottom == 0 && base.StartDepth > base.FinalDepth {
		top, bottom = base.StartDepth, base.FinalDepth
	}
	if blindDepth > 0 {
		bottom = top - blindDepth
	}
	return top, bottom
}

// resolveHoleRetract picks a safe R-plane above top: RetractHeight if above top, else SafeHeight
// if above top, else top + drillRetractAbove (never R=0 inside stock) (#150).
func resolveHoleRetract(top float64, base OpBase) float64 {
	if base.RetractHeight > top {
		return base.RetractHeight
	}
	if base.SafeHeight > top {
		return base.SafeHeight
	}
	return top + drillRetractAbove
}

// retractMode returns the canned-cycle retract G-code: G99 (return to the R plane between holes)
// when retractToR is set, else G98 (return to the initial clearance plane, which clears clamps).
func retractMode(retractToR bool) string {
	if retractToR {
		return "G99"
	}
	return "G98"
}

// orderedHoles returns the holes in a short, deterministic drilling order: a nearest-neighbour
// tour that starts at the lowest hole (min Y, then min X) and repeatedly hops to the closest
// remaining one, cutting the rapid travel between holes versus a plain row-by-row sort. Starting
// from a fixed anchor and breaking distance ties by (Y, X) keeps the tour stable across runs.
// Replaces the earlier Y-then-X sort.
func orderedHoles(holes []DrillTarget) []DrillTarget {
	remaining := append([]DrillTarget(nil), holes...)
	if len(remaining) < 2 {
		return remaining
	}
	tour := make([]DrillTarget, 0, len(remaining))
	tour = append(tour, takeAt(&remaining, anchorHole(remaining)))
	for len(remaining) > 0 {
		tour = append(tour, takeAt(&remaining, nearestHole(tour[len(tour)-1], remaining)))
	}
	return tour
}

// anchorHole returns the index of the tour's start: the lowest hole by Y, then by X.
func anchorHole(holes []DrillTarget) int {
	best := 0
	for i, h := range holes {
		if h.Y < holes[best].Y || (h.Y == holes[best].Y && h.X < holes[best].X) {
			best = i
		}
	}
	return best
}

// nearestHole returns the index of the hole in holes closest to from, breaking equal distances by
// the lower (Y, X) so the tour is deterministic.
func nearestHole(from DrillTarget, holes []DrillTarget) int {
	best, bestD := 0, holeDist2(from, holes[0])
	for i := 1; i < len(holes); i++ {
		d := holeDist2(from, holes[i])
		if d < bestD || (d == bestD && (holes[i].Y < holes[best].Y || (holes[i].Y == holes[best].Y && holes[i].X < holes[best].X))) {
			best, bestD = i, d
		}
	}
	return best
}

// holeDist2 is the squared XY distance between two holes (squared avoids a needless sqrt).
func holeDist2(a, b DrillTarget) float64 {
	dx, dy := a.X-b.X, a.Y-b.Y
	return dx*dx + dy*dy
}

// takeAt removes and returns the hole at index i from *holes (order of the rest is not preserved,
// which is fine — the tour re-picks by distance each step).
func takeAt(holes *[]DrillTarget, i int) DrillTarget {
	s := *holes
	h := s[i]
	s[i] = s[len(s)-1]
	*holes = s[:len(s)-1]
	return h
}

// holeDedupTol is the XY distance (mm) within which two cylindrical faces are treated as
// the same hole (a counterbore/through-hole presents several coaxial cylinder faces).
const holeDedupTol = 1e-3

// FaceEvalFn evaluates a face's parameter range (when inputs is nil) or points+normals at UV pairs.
type FaceEvalFn func(faceKey string, inputs []float64) (wire.FaceEvaluateResult, error)

// DetectDrillTargets derives drill targets from a body's topology without face evaluation (legacy
// fallback used when the host cannot evaluate cylindrical surfaces). Prefer DetectDrillTargetsWithEval.
func DetectDrillTargets(refs wire.ReferenceKeysResult, rbox wire.BodyRangeBoxResult, bodyIndex int) ([]DrillTarget, error) {
	return DetectDrillTargetsWithEval(refs, rbox, bodyIndex, nil)
}

// DetectDrillTargetsWithEval derives vertical internal-hole drill targets from a body's cylindrical
// faces. When evalFn is provided, each cylinder is sampled via body.faceEvaluate to verify vertical
// axis alignment (|axis.Z| >= 0.999), concavity (rejecting external bosses, shafts, and fillets),
// exact axis XY centre, diameter, and per-face Z depth bounds (preserving blind holes) (#150).
func DetectDrillTargetsWithEval(refs wire.ReferenceKeysResult, rbox wire.BodyRangeBoxResult, bodyIndex int, evalFn FaceEvalFn) ([]DrillTarget, error) {
	if bodyIndex < 0 || bodyIndex >= len(refs.Bodies) {
		return nil, fmt.Errorf("body index %d out of range (%d bodies)", bodyIndex, len(refs.Bodies))
	}
	if len(rbox.Min) < 3 || len(rbox.Max) < 3 {
		return nil, fmt.Errorf("range box has no axis-aligned extent (min=%v max=%v)", rbox.Min, rbox.Max)
	}
	bodyTop := rbox.Max[2] * cmToMM
	bodyBottom := rbox.Min[2] * cmToMM

	var targets []DrillTarget
	for _, face := range refs.Bodies[bodyIndex].Faces {
		if face.Kind != "cylinder" || len(face.Point) < 3 {
			continue
		}
		t, keep := classifyCylinderFace(face, bodyTop, bodyBottom, evalFn)
		if !keep {
			continue
		}
		targets = mergeOrAppendHole(targets, t)
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("body %d has no vertical internal cylindrical holes to drill", bodyIndex)
	}
	return orderedHoles(targets), nil
}

// classifyCylinderFace evaluates a cylindrical face when evalFn is available, returning (target, true)
// only for vertical concave internal holes. Falls back to face.Point + body Z bounds when evalFn is nil
// or cannot evaluate the face (#150).
func classifyCylinderFace(face wire.TopologyRef, bodyTop, bodyBottom float64, evalFn FaceEvalFn) (DrillTarget, bool) {
	fallback := DrillTarget{X: face.Point[0] * cmToMM, Y: face.Point[1] * cmToMM, Top: bodyTop, Bottom: bodyBottom}
	if evalFn == nil || face.Key == "" {
		return fallback, true
	}
	rng, err := evalFn(face.Key, nil)
	if err != nil || len(rng.ParamRange) < 4 {
		return fallback, true
	}
	uMin, vMin, uMax, vMax := rng.ParamRange[0], rng.ParamRange[1], rng.ParamRange[2], rng.ParamRange[3]
	uMid := 0.5 * (uMin + uMax)
	uAlt := uMin + 0.25*(uMax-uMin)
	if math.Abs(uAlt-uMid) < 1e-6 {
		uAlt = uMin + 0.75*(uMax-uMin)
	}
	vMid := 0.5 * (vMin + vMax)
	res, err := evalFn(face.Key, []float64{uMid, vMin, uMid, vMax, uMid, vMid, uAlt, vMid})
	if err != nil || len(res.Points) < 12 || len(res.Normals) < 12 {
		return fallback, true
	}
	return extractConcaveVerticalHole(res.Points, res.Normals)
}

// extractConcaveVerticalHole checks the 4 evaluated (point, normal) samples at (uMid,vMin),
// (uMid,vMax), (uMid,vMid), (uAlt,vMid) for a vertical concave cylinder and returns its exact
// axis XY, Z bounds, and diameter in millimetres (#150).
func extractConcaveVerticalHole(pts, nrms []float64) (DrillTarget, bool) {
	// Axis along V from sample 0 (uMid,vMin) to sample 1 (uMid,vMax).
	ax, ay, az := pts[3]-pts[0], pts[4]-pts[1], pts[5]-pts[2]
	aLen := math.Sqrt(ax*ax + ay*ay + az*az)
	if aLen < 1e-9 || math.Abs(az/aLen) < 0.999 {
		return DrillTarget{}, false // horizontal or tilted cylinder
	}
	// Intersect outward normal rays in XY at sample 2 (uMid,vMid) and sample 3 (uAlt,vMid).
	p2x, p2y, n2x, n2y := pts[6], pts[7], nrms[6], nrms[7]
	p3x, p3y, n3x, n3y := pts[9], pts[10], nrms[9], nrms[10]
	det := n2y*n3x - n2x*n3y
	if math.Abs(det) < 1e-6 {
		return DrillTarget{}, false // degenerate normal pair
	}
	dx, dy := p3x-p2x, p3y-p2y
	t := (dx*(-n3y) - dy*(-n3x)) / det
	if t <= 0 {
		return DrillTarget{}, false // convex external boss, shaft, or fillet
	}
	z0, z1 := pts[2]*cmToMM, pts[5]*cmToMM
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	return DrillTarget{
		X:        (p2x + t*n2x) * cmToMM,
		Y:        (p2y + t*n2y) * cmToMM,
		Top:      z1,
		Bottom:   z0,
		Diameter: 2 * t * cmToMM,
	}, true
}

// mergeOrAppendHole merges coaxial cylinder faces (e.g. split half-cylinders of one hole) by
// unioning their Z span and preserving diameter (#150).
func mergeOrAppendHole(targets []DrillTarget, t DrillTarget) []DrillTarget {
	for i := range targets {
		if math.Hypot(targets[i].X-t.X, targets[i].Y-t.Y) <= holeDedupTol {
			if t.Top > targets[i].Top {
				targets[i].Top = t.Top
			}
			if t.Bottom < targets[i].Bottom {
				targets[i].Bottom = t.Bottom
			}
			if t.Diameter > targets[i].Diameter {
				targets[i].Diameter = t.Diameter
			}
			return targets
		}
	}
	return append(targets, t)
}

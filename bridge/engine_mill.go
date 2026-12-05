// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"sort"

	"oblikovati.org/api/types"
	"oblikovati.org/api/wire"
	"oblikovati.org/cam/bridge/geom2d"
)

// millStepDown is the default Z step per pass (mm) for milling operations, and millEndmillDia
// the default end-mill diameter (mm) until the panel/job overrides them.
const (
	millStepDown   = 3.0
	millEndmillDia = 6.0
)

// RunProfileJobOnHost contours the body's outline: extract the silhouette, build a profile
// job, post it, and overlay the toolpath. Returns the G-code and a summary.
func (e *Engine) RunProfileJobOnHost(bodyIndex int) (*JobResult, error) {
	job, boundary, err := e.buildProfileJob(bodyIndex)
	if err != nil {
		return nil, err
	}
	return e.finishMillJob(job, boundary, "profiled")
}

// RunPocketJobOnHost clears the body's outline region: extract the silhouette, build a pocket
// job, post it, and overlay the toolpath.
func (e *Engine) RunPocketJobOnHost(bodyIndex int) (*JobResult, error) {
	job, boundary, err := e.buildPocketJob(bodyIndex)
	if err != nil {
		return nil, err
	}
	return e.finishMillJob(job, boundary, "pocketed")
}

// RunAdaptiveJobOnHost clears the body's outline region with high-speed adaptive clearing:
// extract the silhouette, build an adaptive job, post it, and overlay the toolpath.
func (e *Engine) RunAdaptiveJobOnHost(bodyIndex int) (*JobResult, error) {
	job, boundary, err := e.buildAdaptiveJob(bodyIndex)
	if err != nil {
		return nil, err
	}
	return e.finishMillJob(job, boundary, "adaptively cleared")
}

// RunRestJobOnHost clears the wall stock a previous larger tool left on the body's outline:
// extract the silhouette, build a rest job, post it, and overlay the toolpath.
func (e *Engine) RunRestJobOnHost(bodyIndex int) (*JobResult, error) {
	job, boundary, err := e.buildRestJob(bodyIndex)
	if err != nil {
		return nil, err
	}
	return e.finishMillJob(job, boundary, "rest-cleared")
}

// RunTrochoidalJobOnHost mills the body's outline with overlapping trochoidal loops: extract the
// silhouette, build a trochoidal job, post it, and overlay the toolpath.
func (e *Engine) RunTrochoidalJobOnHost(bodyIndex int) (*JobResult, error) {
	job, boundary, err := e.buildTrochoidalJob(bodyIndex)
	if err != nil {
		return nil, err
	}
	return e.finishMillJob(job, boundary, "trochoidally milled")
}

// RunSlotJobOnHost cuts a channel centred on the body's outline: extract the silhouette, build a
// slot job, post it, and overlay the toolpath.
func (e *Engine) RunSlotJobOnHost(bodyIndex int) (*JobResult, error) {
	job, boundary, err := e.buildSlotJob(bodyIndex)
	if err != nil {
		return nil, err
	}
	return e.finishMillJob(job, boundary, "slotted")
}

// finishMillJob posts a milling job, overlays its boundary contour, and builds the summary.
func (e *Engine) finishMillJob(job *Job, boundary geom2d.Polygon, verb string) (*JobResult, error) {
	gcodeText, err := e.GenerateGCode(job)
	if err != nil {
		return nil, err
	}
	overlayID, _ := e.pushContourOverlay(boundary, job.Stock.TopZ())
	e.pushStockWireframe(job.Stock)
	_ = e.clearToolpathPreview()
	lines := countLines(gcodeText)
	e.mu.Lock()
	source, estimate, postName := e.sectionSource, e.lastEstimate, e.postName
	e.mu.Unlock()
	summary := fmt.Sprintf("CAM: %s the outline from the %s (%d boundary pts), %d G-code lines (%s).", verb, source, len(boundary), lines, postName)
	return &JobResult{
		GCode:            gcodeText,
		GCodeLines:       lines,
		OverlayID:        overlayID,
		EstimatedMinutes: estimate,
		Summary:          withEstimate(summary, estimate),
	}, nil
}

// buildProfileJob assembles a profile job that contours the body's outer silhouette (outside
// compensation) plus each inner hole/island (inside compensation), so the holes are machined
// too — one ProfileOp per contour. Returns the outer boundary for the overlay.
func (e *Engine) buildProfileJob(bodyIndex int) (*Job, geom2d.Polygon, error) {
	contours, stock, err := e.sectionContours(bodyIndex)
	if err != nil {
		return nil, nil, err
	}
	cut := e.cutting()
	job := e.newMillJob(bodyIndex, stock)
	job.Operations = []Operation{&ProfileOp{
		OpBase:   e.millEnvelope("Profile", stock),
		Side:     "outside",
		Climb:    true,
		StepDown: cut.StepDown,
		Boundary: contours[0],
	}}
	holeIdx, bossIdx := 0, 0
	for i := 1; i < len(contours); i++ {
		if contourNestingDepth(i, contours)%2 == 1 {
			holeIdx++
			job.Operations = append(job.Operations, &ProfileOp{
				OpBase:   e.millEnvelope(fmt.Sprintf("Profile hole %d", holeIdx), stock),
				Side:     "inside",
				Climb:    true,
				StepDown: cut.StepDown,
				Boundary: contours[i],
			})
		} else {
			bossIdx++
			job.Operations = append(job.Operations, &ProfileOp{
				OpBase:   e.millEnvelope(fmt.Sprintf("Profile %d", bossIdx+1), stock),
				Side:     "outside",
				Climb:    true,
				StepDown: cut.StepDown,
				Boundary: contours[i],
			})
		}
	}
	return job, contours[0], nil
}

// contourNestingDepth counts how many other contours strictly contain contours[idx][0], so odd
// depth = inner hole (SideInside) and even depth = outer boss (SideOutside) (#146).
func contourNestingDepth(idx int, contours []geom2d.Polygon) int {
	pt := contours[idx][0]
	depth := 0
	for j, other := range contours {
		if j != idx && other.Contains(pt) {
			depth++
		}
	}
	return depth
}

// buildPocketJob assembles an area-clearing pocket job over the body's silhouette region, routing
// the clearing around any inner holes/islands the section reveals.
func (e *Engine) buildPocketJob(bodyIndex int) (*Job, geom2d.Polygon, error) {
	contours, stock, err := e.sectionContours(bodyIndex)
	if err != nil {
		return nil, nil, err
	}
	cut := e.cutting()
	job := e.newMillJob(bodyIndex, stock)
	job.Operations = []Operation{&PocketOp{
		OpBase:   e.millEnvelope("Pocket", stock),
		StepOver: cut.StepOver,
		Climb:    true,
		StepDown: cut.StepDown,
		Boundary: contours[0],
		Islands:  contours[1:],
	}}
	return job, contours[0], nil
}

// buildAdaptiveJob assembles a high-speed adaptive clearing job over the body's silhouette region,
// routing the low-engagement passes around any inner holes/islands the section reveals.
func (e *Engine) buildAdaptiveJob(bodyIndex int) (*Job, geom2d.Polygon, error) {
	contours, stock, err := e.sectionContours(bodyIndex)
	if err != nil {
		return nil, nil, err
	}
	cut := e.cutting()
	job := e.newMillJob(bodyIndex, stock)
	job.Operations = []Operation{&AdaptiveOp{
		OpBase:   e.millEnvelope("Adaptive", stock),
		Climb:    true,
		StepDown: cut.StepDown,
		Boundary: contours[0],
		Islands:  contours[1:],
	}}
	return job, contours[0], nil
}

// restPrevToolFactor is how much larger the assumed previous roughing tool is than the current
// rest tool when the engine seeds a rest job (the user can change it in the operation editor).
const restPrevToolFactor = 2.0

// buildRestJob assembles a rest-machining job over the body's silhouette region, assuming a
// previous tool restPrevToolFactor× the current one cleared the interior. The wall bands around
// any inner holes/islands the section reveals are cleared too.
func (e *Engine) buildRestJob(bodyIndex int) (*Job, geom2d.Polygon, error) {
	contours, stock, err := e.sectionContours(bodyIndex)
	if err != nil {
		return nil, nil, err
	}
	cut := e.cutting()
	job := e.newMillJob(bodyIndex, stock)
	job.Operations = []Operation{&RestOp{
		OpBase:           e.millEnvelope("Rest", stock),
		PrevToolDiameter: cut.ToolDiameter * restPrevToolFactor,
		StepOver:         cut.StepOver,
		Climb:            true,
		StepDown:         cut.StepDown,
		Boundary:         contours[0],
		Islands:          contours[1:],
	}}
	return job, contours[0], nil
}

// trochoidalLoopFactor and trochoidalAdvanceFactor seed the trochoidal loop radius and advance
// from the tool diameter when the engine builds the job.
const (
	trochoidalLoopFactor    = 1.5 // loop radius = 1.5× the tool diameter
	trochoidalAdvanceFactor = 1.0 // centre advance = 1× the tool diameter
)

// buildTrochoidalJob assembles a trochoidal contour-milling job over the body's silhouette.
func (e *Engine) buildTrochoidalJob(bodyIndex int) (*Job, geom2d.Polygon, error) {
	boundary, stock, err := e.contourAndStock(bodyIndex)
	if err != nil {
		return nil, nil, err
	}
	cut := e.cutting()
	job := e.newMillJob(bodyIndex, stock)
	job.Operations = []Operation{&TrochoidalOp{
		OpBase:     e.millEnvelope("Trochoidal", stock),
		LoopRadius: cut.ToolDiameter * trochoidalLoopFactor,
		Advance:    cut.ToolDiameter * trochoidalAdvanceFactor,
		Side:       "outside",
		StepDown:   cut.StepDown,
		Boundary:   boundary,
	}}
	return job, boundary, nil
}

// slotWidthFactor seeds the slot width from the tool diameter when the engine builds the job.
const slotWidthFactor = 2.0 // slot width = 2× the tool diameter

// buildSlotJob assembles a slot-milling job centred on the body's silhouette.
func (e *Engine) buildSlotJob(bodyIndex int) (*Job, geom2d.Polygon, error) {
	boundary, stock, err := e.contourAndStock(bodyIndex)
	if err != nil {
		return nil, nil, err
	}
	cut := e.cutting()
	job := e.newMillJob(bodyIndex, stock)
	job.Operations = []Operation{&SlotOp{
		OpBase:   e.millEnvelope("Slot", stock),
		Width:    cut.ToolDiameter * slotWidthFactor,
		Climb:    true,
		StepDown: cut.StepDown,
		Boundary: boundary,
	}}
	return job, boundary, nil
}

// newMillJob builds a job with stock and the loaded tool controllers (the primary end mill plus
// the library tools). Milling operations run on the end mill at index 0; the 3D ops select the
// ball-nose, the way a job loads its tool controllers.
func (e *Engine) newMillJob(bodyIndex int, stock Stock) *Job {
	job := NewJob()
	job.Stock = stock
	job.ModelBodies = []int{bodyIndex}
	job.Tools = e.jobTools()
	return job
}

// millEnvelope builds the depth/height envelope for a milling op framed to the stock:
// clearance/safe planes above the top, cutting from the top down to the user's cut depth (or
// through to the stock bottom when the cut depth is zero).
func (e *Engine) millEnvelope(label string, stock Stock) OpBase {
	cut := e.cutting()
	return OpBase{
		OpLabel: label, IsActive: true, ToolController: 0,
		ClearanceHeight: cut.clearanceZ(stock.TopZ()),
		SafeHeight:      cut.retractZ(stock.TopZ()),
		RetractHeight:   cut.retractZ(stock.TopZ()),
		StartDepth:      stock.TopZ(),
		FinalDepth:      cut.finalDepth(stock.TopZ(), stock.BottomZ()),
	}
}

// contourAndStock reads the body's extent and sections it to obtain the outer silhouette
// contour (the largest section wire), returned in millimetres along with the stock.
func (e *Engine) contourAndStock(bodyIndex int) (geom2d.Polygon, Stock, error) {
	contours, stock, err := e.sectionContours(bodyIndex)
	if err != nil {
		return nil, Stock{}, err
	}
	return contours[0], stock, nil // contours are sorted largest-first → the outer boundary
}

// sectionContours sections the body and returns every closed contour (the outer silhouette and
// any inner holes/islands), sorted by enclosed area descending, in millimetres along with the
// stock. The section plane follows a selected planar face when one is picked, otherwise a
// horizontal plane at the body's mid-height — both give a clean outline for a prismatic part.
func (e *Engine) sectionContours(bodyIndex int) ([]geom2d.Polygon, Stock, error) {
	rbox, err := e.api.Body().RangeBox(wire.BodyRangeBoxArgs{BodyIndex: bodyIndex, Precise: true})
	if err != nil {
		return nil, Stock{}, fmt.Errorf("read range box of body %d: %w", bodyIndex, err)
	}
	if len(rbox.Min) < 3 || len(rbox.Max) < 3 {
		return nil, Stock{}, fmt.Errorf("body %d has no extent", bodyIndex)
	}
	stock := e.stockFor(rbox.Min, rbox.Max)
	plane, err := e.sectionPlaneFor(bodyIndex, rbox)
	if err != nil {
		return nil, Stock{}, err
	}
	e.mu.Lock()
	e.sectionSource = plane.source
	e.mu.Unlock()

	bi := bodyIndex
	section, err := e.api.TransientBRep().CreateIntersectionWithPlane(
		wire.BrepBodyRef{BodyIndex: &bi}, plane.origin, plane.normal)
	if err != nil {
		return nil, Stock{}, fmt.Errorf("section body %d at %s plane: %w", bodyIndex, plane.source, err)
	}
	contours := sortedContours(section.Wires)
	if len(contours) == 0 {
		return nil, Stock{}, fmt.Errorf("section of body %d produced no usable outline (got %d wires)", bodyIndex, len(section.Wires))
	}
	return contours, stock, nil
}

// sortedContours converts the section wires (flat xyz in cm) to XY polygons in millimetres,
// drops degenerate ones (<3 points), and returns them sorted by enclosed area descending, so
// the first is the outer boundary and the rest are inner holes/islands.
func sortedContours(wires []wire.WirePolyline) []geom2d.Polygon {
	var polys []geom2d.Polygon
	for _, w := range wires {
		if poly := wirePolyline(w); len(poly) >= 3 {
			polys = append(polys, poly)
		}
	}
	sort.Slice(polys, func(i, j int) bool { return polys[i].Area() > polys[j].Area() })
	return polys
}

// wirePolyline converts one sampled section wire (flat xyz triplets in cm) to an XY polygon
// in millimetres, dropping Z and the duplicated closing point.
func wirePolyline(w wire.WirePolyline) geom2d.Polygon {
	var poly geom2d.Polygon
	for i := 0; i+2 < len(w.Points); i += 3 {
		poly = append(poly, geom2d.Point2{X: w.Points[i] * cmToMM, Y: w.Points[i+1] * cmToMM})
	}
	if n := len(poly); n > 1 && poly[n-1] == poly[0] {
		poly = poly[:n-1]
	}
	return poly
}

// pushContourOverlay draws the boundary contour as a closed green loop at height z (mm) in
// the viewport, converting back to centimetres. Best-effort.
func (e *Engine) pushContourOverlay(boundary geom2d.Polygon, z float64) (string, error) {
	if len(boundary) < 2 {
		return "", nil
	}
	coords := make([]float64, 0, len(boundary)*3)
	for _, p := range boundary {
		coords = append(coords, p.X/cmToMM, p.Y/cmToMM, z/cmToMM)
	}
	indices := make([]int, 0, len(boundary)*2)
	for i := range boundary {
		indices = append(indices, i, (i+1)%len(boundary))
	}
	err := e.setRoleLines(
		ToolpathOverlayID, coords, indices,
		types.OverlayRoleToolpathFeed, feedFallbackColor(1), types.GraphicsLineContinuous, true,
	)
	if err != nil {
		return "", err
	}
	return ToolpathOverlayID, nil
}

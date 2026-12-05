// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"

	"oblikovati.org/api/types"
	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/gen"
	"oblikovati.org/cam/bridge/geom2d"
)

// Defaults for the milestone-3 demo run methods.
const (
	helixHoleRadius = 8.0  // mm — bored-hole radius for the helix demo
	helixPitch      = 1.5  // mm/turn
	threadMajorDia  = 10.0 // mm — nominal thread diameter for the thread-mill demo
	threadPitch     = 1.5  // mm — thread lead per turn
	cboreDiameter   = 12.0 // mm — counterbore recess diameter
	cboreDepth      = 4.0  // mm — counterbore recess depth
	cborePitch      = 1.0  // mm — counterbore helix pitch
	tapPitch        = 1.5  // mm — thread pitch for the tapping demo (e.g. M10×1.5)
	csinkDiameter   = 10.0 // mm — countersink rim diameter
	csinkAngle      = 90.0 // deg — countersink tool included angle
	faceDepth       = 1.0  // mm — facing depth off the stock top
	engraveDepth    = 0.5  // mm — engraving depth off the stock top
	chamferWidth    = 1.0  // mm — chamfer/deburr bevel width
	chamferAngle    = 90.0 // deg — chamfer V-tool included angle
)

// RapidOverlayID is the client-graphics id for the rapid-move (grey) overlay, drawn beside
// the cutting (green) overlay so rapids read distinctly.
const RapidOverlayID = "com.oblikovati.cam.rapids"

// RunHelixJobOnHost bores the part's holes with a helix (for holes wider than the tool).
func (e *Engine) RunHelixJobOnHost(bodyIndex int) (*JobResult, error) {
	holes, stock, err := e.detectHolesAndStock(bodyIndex)
	if err != nil {
		return nil, err
	}
	job := e.newMillJob(bodyIndex, stock)
	job.Operations = []Operation{&HelixOp{
		OpBase:     e.millEnvelope("Helix", stock),
		HoleRadius: helixHoleRadius, Pitch: helixPitch, Direction: gen.HelixCW,
		Holes: holes,
	}}
	return e.postPreviewResult(job, fmt.Sprintf("bored %d hole(s) by helix", len(holes)))
}

// RunThreadMillJobOnHost cuts a thread into each of the part's holes by helical interpolation.
func (e *Engine) RunThreadMillJobOnHost(bodyIndex int) (*JobResult, error) {
	holes, stock, err := e.detectHolesAndStock(bodyIndex)
	if err != nil {
		return nil, err
	}
	job := e.newMillJob(bodyIndex, stock)
	job.Operations = []Operation{&ThreadMillOp{
		OpBase:        e.millEnvelope("Thread", stock),
		MajorDiameter: threadMajorDia, Pitch: threadPitch, Internal: true, Climb: true,
		Holes: holes,
	}}
	return e.postPreviewResult(job, fmt.Sprintf("thread-milled %d hole(s)", len(holes)))
}

// probeApproachGap is how far (mm) outside a face the probe starts its approach, and
// probeOvertravel how far past the expected face the probe is allowed to travel before erroring.
const (
	probeApproachGap = 5.0
	probeOvertravel  = 5.0
)

// RunCounterboreJobOnHost spot-faces a flat-bottom recess at each of the part's hole tops.
func (e *Engine) RunCounterboreJobOnHost(bodyIndex int) (*JobResult, error) {
	holes, stock, err := e.detectHolesAndStock(bodyIndex)
	if err != nil {
		return nil, err
	}
	job := e.newMillJob(bodyIndex, stock)
	job.Operations = []Operation{&CounterboreOp{
		OpBase:   e.millEnvelope("Counterbore", stock),
		Diameter: cboreDiameter, Depth: cboreDepth, Pitch: cborePitch,
		Holes: holes,
	}}
	return e.postPreviewResult(job, fmt.Sprintf("counterbored %d hole(s)", len(holes)))
}

// RunTappingJobOnHost cuts internal threads in each of the part's holes with a synchronised tap
// cycle, feeding at the thread pitch per spindle revolution.
func (e *Engine) RunTappingJobOnHost(bodyIndex int) (*JobResult, error) {
	holes, stock, err := e.detectHolesAndStock(bodyIndex)
	if err != nil {
		return nil, err
	}
	job := e.newMillJob(bodyIndex, stock)
	job.Operations = []Operation{&TappingOp{
		OpBase: e.millEnvelope("Tapping", stock),
		Pitch:  tapPitch,
		Holes:  holes,
	}}
	return e.postPreviewResult(job, fmt.Sprintf("tapped %d hole(s)", len(holes)))
}

// RunCountersinkJobOnHost cuts a conical recess at each of the part's hole tops.
func (e *Engine) RunCountersinkJobOnHost(bodyIndex int) (*JobResult, error) {
	holes, stock, err := e.detectHolesAndStock(bodyIndex)
	if err != nil {
		return nil, err
	}
	job := e.newMillJob(bodyIndex, stock)
	job.Operations = []Operation{&CountersinkOp{
		OpBase:   e.millEnvelope("Countersink", stock),
		Diameter: csinkDiameter, ToolAngle: csinkAngle,
		Holes: holes,
	}}
	return e.postPreviewResult(job, fmt.Sprintf("countersank %d hole(s)", len(holes)))
}

// boreProbeReach is how far (mm) a bore probe travels outward from the hole centre before
// erroring if it never reaches a wall.
const boreProbeReach = 25.0

// newProbeJob builds a job equipped with a non-spinning touch probe controller so probing
// operations never emit M3/M4 spindle starts (#144).
func (e *Engine) newProbeJob(bodyIndex int, stock Stock) *Job {
	job := e.newMillJob(bodyIndex, stock)
	job.Tools = []ToolController{{
		ToolNumber: 99,
		Tool:       ToolBit{Name: "Touch Probe", ShapeType: "probe", Diameter: 2.0},
		SpindleDir: "None",
		VertFeed:   defaultProbeFeed,
		HorizFeed:  defaultProbeFeed,
	}}
	return job
}

// RunBoreProbeJobOnHost probes the inside walls of each cylindrical hole to find its centre.
func (e *Engine) RunBoreProbeJobOnHost(bodyIndex int) (*JobResult, error) {
	holes, stock, err := e.detectHolesAndStock(bodyIndex)
	if err != nil {
		return nil, err
	}
	if len(holes) == 0 {
		return nil, fmt.Errorf("bore probing found no holes to centre on body %d", bodyIndex)
	}
	job := e.newProbeJob(bodyIndex, stock)
	job.Operations = []Operation{&ProbeOp{
		OpBase: e.millEnvelope("Bore Probe", stock),
		Points: boreProbePoints(holes),
	}}
	return e.postPreviewResult(job, fmt.Sprintf("bore-probed %d hole(s)", len(holes)))
}

// boreProbePoints builds a four-touch centre cycle for each hole: from the hole centre at mid
// depth, probe outward to the wall toward +X, −X, +Y, and −Y (the wall trip points bisect to the
// true centre). The probe retracts to clearance and re-approaches the centre between touches.
func boreProbePoints(holes []DrillTarget) []gen.ProbePoint {
	var pts []gen.ProbePoint
	for _, h := range orderedHoles(holes) {
		midZ := (h.Top + h.Bottom) / 2
		centre := gcode.Vector3{X: h.X, Y: h.Y, Z: midZ}
		for _, d := range [][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			pts = append(pts, gen.ProbePoint{
				Approach: centre,
				Target:   gcode.Vector3{X: h.X + d[0]*boreProbeReach, Y: h.Y + d[1]*boreProbeReach, Z: midZ},
			})
		}
	}
	return pts
}

// Default tool-setter position (machine coordinates, mm) the engine seeds a tool-length probe
// with; the operator adjusts these to their machine in the operation editor.
const (
	toolSetterX   = -50.0
	toolSetterY   = -50.0
	toolSetterTop = 25.0
)

// RunToolLengthProbeJobOnHost measures the active tool against the tool-setter and sets its
// length offset with the spindle stopped (#144).
func (e *Engine) RunToolLengthProbeJobOnHost(bodyIndex int) (*JobResult, error) {
	stock, err := e.stockForBody(bodyIndex)
	if err != nil {
		return nil, err
	}
	job := e.newMillJob(bodyIndex, stock)
	if len(job.Tools) > 0 {
		job.Tools[0].SpindleDir = "None"
		job.Tools[0].SpindleSpeed = 0
	}
	job.Operations = []Operation{&ToolLengthProbeOp{
		OpBase:  e.millEnvelope("Tool Probe", stock),
		SetterX: toolSetterX, SetterY: toolSetterY, SetterTop: toolSetterTop, ToolNumber: 1,
	}}
	return e.postPreviewResult(job, "measured the tool length against the setter")
}

// RunBossProbeJobOnHost finds the part footprint's centre by probing its outline walls inward
// from four sides — the outward-in counterpart of bore probing.
func (e *Engine) RunBossProbeJobOnHost(bodyIndex int) (*JobResult, error) {
	boundary, stock, err := e.contourAndStock(bodyIndex)
	if err != nil {
		return nil, err
	}
	job := e.newProbeJob(bodyIndex, stock)
	job.Operations = []Operation{&ProbeOp{
		OpBase: e.millEnvelope("Boss Probe", stock),
		Points: bossProbePoints(boundary, stock),
	}}
	return e.postPreviewResult(job, "boss-probed the part outline")
}

// bossProbePoints builds a four-touch centre cycle on a raised feature: from just outside the
// outline's bounding box on each side, probe inward toward the centre until the wall trips (the
// four trip points bisect to the footprint centre). No axis is zeroed — the centre comes from
// averaging, like bore probing.
func bossProbePoints(boundary geom2d.Polygon, stock Stock) []gen.ProbePoint {
	minX, minY, maxX, maxY := boundaryBounds(boundary)
	cx, cy := (minX+maxX)/2, (minY+maxY)/2
	midZ := (stock.Min.Z + stock.Max.Z) / 2
	return []gen.ProbePoint{
		{Approach: gcode.Vector3{X: maxX + probeApproachGap, Y: cy, Z: midZ}, Target: gcode.Vector3{X: cx, Y: cy, Z: midZ}}, // +X wall, probe −X
		{Approach: gcode.Vector3{X: minX - probeApproachGap, Y: cy, Z: midZ}, Target: gcode.Vector3{X: cx, Y: cy, Z: midZ}}, // −X wall, probe +X
		{Approach: gcode.Vector3{X: cx, Y: maxY + probeApproachGap, Z: midZ}, Target: gcode.Vector3{X: cx, Y: cy, Z: midZ}}, // +Y wall, probe −Y
		{Approach: gcode.Vector3{X: cx, Y: minY - probeApproachGap, Z: midZ}, Target: gcode.Vector3{X: cx, Y: cy, Z: midZ}}, // −Y wall, probe +Y
	}
}

// boundaryBounds returns the axis-aligned bounding box of a polygon (mm).
func boundaryBounds(poly geom2d.Polygon) (minX, minY, maxX, maxY float64) {
	minX, minY = poly[0].X, poly[0].Y
	maxX, maxY = poly[0].X, poly[0].Y
	for _, p := range poly[1:] {
		minX, minY = minF(minX, p.X), minF(minY, p.Y)
		maxX, maxY = maxF(maxX, p.X), maxF(maxY, p.Y)
	}
	return minX, minY, maxX, maxY
}

// minF / maxF are float min/max helpers (kept local to avoid a math import here).
func minF(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// RunProbeJobOnHost probes the stock's top and two edges to find the work origin with a
// non-spinning touch probe (#144).
func (e *Engine) RunProbeJobOnHost(bodyIndex int) (*JobResult, error) {
	stock, err := e.stockForBody(bodyIndex)
	if err != nil {
		return nil, err
	}
	job := e.newProbeJob(bodyIndex, stock)
	job.Operations = []Operation{&ProbeOp{
		OpBase: e.millEnvelope("Probe", stock),
		Points: cornerProbePoints(stock),
	}}
	return e.postPreviewResult(job, "probed the stock top and two edges")
}

// cornerProbePoints builds a three-touch corner cycle on the stock's minimum corner: a Z
// touch-off on the top (which zeroes WCS Z to stock top), followed by -X and -Y edge probes
// using post-zero coordinates so subsequent touches never crash or probe air (#144).
func cornerProbePoints(stock Stock) []gen.ProbePoint {
	insetX := minF(probeApproachGap*2, (stock.Max.X-stock.Min.X)/2)
	insetY := minF(probeApproachGap*2, (stock.Max.Y-stock.Min.Y)/2)
	inX, inY := stock.Min.X+insetX, stock.Min.Y+insetY
	// After Touch 1 zeroes Z at stock.Max.Z, mid-height in the updated WCS is -(height / 2).
	postZeroMidZ := -(stock.Max.Z - stock.Min.Z) / 2
	return []gen.ProbePoint{
		{ // top surface: drop onto it, zero Z there
			Approach: gcode.Vector3{X: inX, Y: inY, Z: stock.Max.Z + probeApproachGap},
			Target:   gcode.Vector3{X: inX, Y: inY, Z: stock.Min.Z},
			SetAxis:  "Z",
		},
		{ // −X face: probe toward +X at post-zero midZ, zero X there
			Approach: gcode.Vector3{X: stock.Min.X - probeApproachGap, Y: inY, Z: postZeroMidZ},
			Target:   gcode.Vector3{X: stock.Min.X + probeOvertravel, Y: inY, Z: postZeroMidZ},
			SetAxis:  "X",
		},
		{ // −Y face: probe toward +Y using post-zero X = insetX and post-zero midZ
			Approach: gcode.Vector3{X: insetX, Y: stock.Min.Y - probeApproachGap, Z: postZeroMidZ},
			Target:   gcode.Vector3{X: insetX, Y: stock.Min.Y + probeOvertravel, Z: postZeroMidZ},
			SetAxis:  "Y",
		},
	}
}

// RunMillFaceJobOnHost faces the top of the stock over the part's outline.
func (e *Engine) RunMillFaceJobOnHost(bodyIndex int) (*JobResult, error) {
	boundary, stock, err := e.contourAndStock(bodyIndex)
	if err != nil {
		return nil, err
	}
	cut := e.cutting()
	job := e.newMillJob(bodyIndex, stock)
	env := e.millEnvelope("Face", stock)
	env.FinalDepth = stock.TopZ() - faceDepth
	job.Operations = []Operation{&MillFaceOp{OpBase: env, StepOver: cut.StepOver, StepDown: cut.StepDown, Boundary: boundary}}
	return e.postPreviewResult(job, "faced the top")
}

// RunEngraveJobOnHost engraves the part's outline on the tool centre.
func (e *Engine) RunEngraveJobOnHost(bodyIndex int) (*JobResult, error) {
	boundary, stock, err := e.contourAndStock(bodyIndex)
	if err != nil {
		return nil, err
	}
	job := e.newMillJob(bodyIndex, stock)
	env := e.millEnvelope("Engrave", stock)
	env.FinalDepth = stock.TopZ() - engraveDepth
	job.Operations = []Operation{&EngraveOp{OpBase: env, Climb: true, Boundary: boundary}}
	return e.postPreviewResult(job, "engraved the outline")
}

// RunChamferJobOnHost breaks (bevels) the part's top edge with a V-tool chamfer pass.
func (e *Engine) RunChamferJobOnHost(bodyIndex int) (*JobResult, error) {
	boundary, stock, err := e.contourAndStock(bodyIndex)
	if err != nil {
		return nil, err
	}
	job := e.newMillJob(bodyIndex, stock)
	env := e.millEnvelope("Chamfer", stock)
	env.StartDepth = stock.TopZ()
	job.Operations = []Operation{&ChamferOp{
		OpBase: env, Width: chamferWidth, ToolAngle: chamferAngle, Side: gen.SideOutside, Climb: true, Boundary: boundary,
	}}
	return e.postPreviewResult(job, "chamfered the top edge")
}

// vcarveAngle is the default V-bit included angle (degrees) for the V-carve demo.
const vcarveAngle = 90.0

// RunVCarveJobOnHost V-carves the part's outline region with a V-bit (#154).
func (e *Engine) RunVCarveJobOnHost(bodyIndex int) (*JobResult, error) {
	boundary, stock, err := e.contourAndStock(bodyIndex)
	if err != nil {
		return nil, err
	}
	job := e.newMillJob(bodyIndex, stock)
	vbitIdx := -1
	for i, tc := range job.Tools {
		if tc.Tool.ShapeType == "vbit" {
			vbitIdx = i
			break
		}
	}
	if vbitIdx < 0 {
		vbitIdx = len(job.Tools)
		job.Tools = append(job.Tools, ToolController{
			Label: fmt.Sprintf("T%d", vbitIdx+1), ToolNumber: vbitIdx + 1,
			HorizFeed: 400, VertFeed: 150, SpindleSpeed: 12000, SpindleDir: "Forward",
			Tool: ToolBit{Name: "12mm 90° V-Bit", ShapeType: "vbit", Diameter: 12, CuttingEdgeHeight: 6, Flutes: 2},
		})
	}
	env := e.millEnvelope("V-Carve", stock)
	env.ToolController = vbitIdx
	env.StartDepth = stock.TopZ()
	job.Operations = []Operation{&VCarveOp{OpBase: env, ToolAngle: vcarveAngle, Boundary: boundary}}
	return e.postPreviewResult(job, "v-carved the outline region")
}

// postPreviewResult runs the job, remembers it, pushes semantic toolpath + stock overlays,
// and posts the machine G-code.
func (e *Engine) postPreviewResult(job *Job, verb string) (*JobResult, error) {
	results, err := job.GenerateAll()
	if err != nil {
		return nil, err
	}
	results = e.applyKeepToolDown(job, results)
	estimate := EstimateMinutes(results)
	e.mu.Lock()
	job.PostProcessor = e.postName
	e.lastJob = job
	e.lastEstimate = estimate
	e.jobDirty = false
	postName := e.postName
	e.mu.Unlock()

	overlayID, _ := e.pushToolpathPreview(results)
	e.pushStockWireframe(job.Stock)
	_ = e.clearToolpathPreview()
	gcodeText, err := e.postProgram(postName, results)
	if err != nil {
		return nil, err
	}
	e.rememberGCode(gcodeText)
	lines := countLines(gcodeText)
	return &JobResult{
		GCode: gcodeText, GCodeLines: lines, OverlayID: overlayID, EstimatedMinutes: estimate,
		Summary: withEstimate(fmt.Sprintf("CAM: %s, %d G-code lines (%s).", verb, lines, postName), estimate),
	}, nil
}

// pushToolpathPreview draws the generated toolpath using semantic ColorRoles and fallback RGBs
// for Feed (#22C55E), Lead (#F59E0B), Retract (#38BDF8), and Rapid (#F43F5E) moves.
func (e *Engine) pushToolpathPreview(results []OperationResult) (string, error) {
	classified := mergeClassifiedResults(results)
	if len(classified.Feed.Indices) > 0 {
		err := e.setRoleLines(
			ToolpathOverlayID, classified.Feed.Coords, classified.Feed.Indices,
			types.OverlayRoleToolpathFeed, feedFallbackColor(1), types.GraphicsLineContinuous, true,
		)
		if err != nil {
			return "", err
		}
	}
	_ = e.setOrDeleteRoleLines(LeadOverlayID, classified.Lead, types.OverlayRoleToolpathLead, leadFallbackColor(1), types.GraphicsLineContinuous)
	_ = e.setOrDeleteRoleLines(RetractOverlayID, classified.Retract, types.OverlayRoleToolpathRetract, retractFallbackColor(1), types.GraphicsLineContinuous)
	_ = e.setOrDeleteRoleLines(RapidOverlayID, classified.Rapid, types.OverlayRoleToolpathRapid, rapidFallbackColor(1), types.GraphicsLineDashed)
	return ToolpathOverlayID, nil
}

// mergeLines concatenates two line lists, re-basing the second's indices onto the first.
func mergeLines(a, b PreviewLines) PreviewLines {
	base := len(a.Coords) / 3
	a.Coords = append(a.Coords, b.Coords...)
	for _, idx := range b.Indices {
		a.Indices = append(a.Indices, idx+base)
	}
	return a
}

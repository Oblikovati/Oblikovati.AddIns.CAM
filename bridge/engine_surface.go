// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"

	"oblikovati.org/api/wire"
	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/ocl"
)

// 3D surface-finishing defaults (millimetres).
const (
	surfStepOver     = 1.5  // distance between parallel passes
	surfSampling     = 0.8  // point spacing along a pass
	ballCutterLength = 20.0 // ball-nose cutter length handed to the drop-cutter
	surfaceFacetTol  = 0.01 // tessellation tolerance (cm) for the surface mesh
)

// RunSurface3DJobOnHost finishes the body's top surface with a ball-nose end mill: it meshes
// the part, drops the cutter along parallel scan lines (OpenCAMLib) so each pass rides the
// surface, then posts the finishing toolpath and overlays it.
func (e *Engine) RunSurface3DJobOnHost(bodyIndex int) (*JobResult, error) {
	tris, stock, err := e.meshAndStock(bodyIndex)
	if err != nil {
		return nil, err
	}
	job := e.newMillJob(bodyIndex, stock)
	op, err := e.surfaceOp(job, stock, tris, e.cutting())
	if err != nil {
		return nil, err
	}
	job.Operations = []Operation{op}
	return e.postPreviewResult(job, fmt.Sprintf("finished the surface (%d passes)", countRows(op.Rows)))
}

// RunCrosshatchSurfaceJobOnHost finishes the body's top surface with two perpendicular sets of
// drop-cutter passes (along X, then along Y) for a finer scallop than single-direction surfacing.
func (e *Engine) RunCrosshatchSurfaceJobOnHost(bodyIndex int) (*JobResult, error) {
	tris, stock, err := e.meshAndStock(bodyIndex)
	if err != nil {
		return nil, err
	}
	job := e.newMillJob(bodyIndex, stock)
	op, err := e.surfaceOp(job, stock, tris, e.cutting())
	if err != nil {
		return nil, err
	}
	cross, err := e.dropCutterRows(job, stock, tris, e.cutting(), scanLinesY)
	if err != nil {
		return nil, err
	}
	op.CrossRows = cross
	job.Operations = []Operation{op}
	return e.postPreviewResult(job, fmt.Sprintf("crosshatch-finished the surface (%d + %d passes)", countRows(op.Rows), countRows(op.CrossRows)))
}

// surfaceCLFilterTol is the LineCLFilter colinear reduction tolerance (mm) applied to 3D rows (#153).
const surfaceCLFilterTol = 0.005

// dropCutterRows drops the active tool's cutter over the mesh along the scan lines built by lineFn
// (scanLines for X passes, scanLinesY for the perpendicular crosshatch passes), using the tool's
// real CutterSpec and LineCLFilter (#153).
func (e *Engine) dropCutterRows(job *Job, stock Stock, tris []ocl.Triangle, cut cutSettings, lineFn func(Stock, float64) []ocl.ScanLine) ([][]gcode.Vector3, error) {
	toolIdx := indexForShape(job.Tools, "ballend")
	tb := job.Tools[toolIdx].Tool
	stepOver := passSpacing(cut, tb.Diameter, surfStepOver)
	lines := lineFn(stock, stepOver)
	rows, err := e.dropCutterWithTool(tris, tb, stock.BottomZ(), surfSampling, surfaceCLFilterTol, lines)
	if err != nil {
		return nil, fmt.Errorf("drop-cutter over %d triangles / %d passes: %w", len(tris), len(lines), err)
	}
	return toVectorRows(rows), nil
}

// meshAndStock reads the body's range box (for stock) and its tessellation (for the surface
// mesh), returning the triangles in millimetres.
func (e *Engine) meshAndStock(bodyIndex int) ([]ocl.Triangle, Stock, error) {
	rbox, err := e.api.Body().RangeBox(wire.BodyRangeBoxArgs{BodyIndex: bodyIndex, Precise: true})
	if err != nil {
		return nil, Stock{}, fmt.Errorf("read range box of body %d: %w", bodyIndex, err)
	}
	if len(rbox.Min) < 3 || len(rbox.Max) < 3 {
		return nil, Stock{}, fmt.Errorf("body %d has no extent", bodyIndex)
	}
	stock := e.stockFor(rbox.Min, rbox.Max)
	facets, err := e.api.Body().CalculateFacets(wire.CalculateFacetsArgs{BodyIndex: bodyIndex, Tolerance: surfaceFacetTol})
	if err != nil {
		return nil, Stock{}, fmt.Errorf("tessellate body %d: %w", bodyIndex, err)
	}
	tris := facetsToTriangles(facets)
	if len(tris) == 0 {
		return nil, Stock{}, fmt.Errorf("body %d produced no facets to surface", bodyIndex)
	}
	return tris, stock, nil
}

// facetsToTriangles converts a host facet set (vertices in cm) into drop-cutter triangles in
// millimetres, rejecting out-of-bounds vertex indices instead of mapping them to [0,0,0] (#153).
func facetsToTriangles(f wire.FacetSetResult) []ocl.Triangle {
	v := f.VertexCoordinates
	getPt := func(idx int) ([3]float64, bool) {
		b := idx * 3
		if idx < 0 || b+2 >= len(v) {
			return [3]float64{}, false
		}
		return [3]float64{v[b] * cmToMM, v[b+1] * cmToMM, v[b+2] * cmToMM}, true
	}
	counts := f.IndexCountPerFace
	if len(counts) == 0 { // no per-face counts → assume a flat triangle list
		counts = triCounts(len(f.VertexIndices) / 3)
	}
	var tris []ocl.Triangle
	pos := 0
	for _, c := range counts {
		if c >= 3 && pos+c <= len(f.VertexIndices) {
			face := make([][3]float64, 0, c)
			valid := true
			for k := 0; k < c; k++ {
				p, ok := getPt(f.VertexIndices[pos+k])
				if !ok {
					valid = false
					break
				}
				face = append(face, p)
			}
			if valid {
				tris = appendFaceTriangles(tris, face)
			}
		}
		pos += c
	}
	return tris
}

// appendFaceTriangles triangulates a 3+ vertex polygon face (direct for triangles, ear-clipping
// on the dominant axis plane for 4+ vertex faces so concave polygons are never inverted) (#153).
func appendFaceTriangles(tris []ocl.Triangle, face [][3]float64) []ocl.Triangle {
	if len(face) == 3 {
		if !degenerateTriangle(face[0], face[1], face[2]) {
			return append(tris, ocl.Triangle{A: face[0], B: face[1], C: face[2]})
		}
		return tris
	}
	// Newell normal picks the dominant projection plane for ear-clipping.
	var nx, ny, nz float64
	for i := range face {
		a, b := face[i], face[(i+1)%len(face)]
		nx += (a[1] - b[1]) * (a[2] + b[2])
		ny += (a[2] - b[2]) * (a[0] + b[0])
		nz += (a[0] - b[0]) * (a[1] + b[1])
	}
	ax, ay, az := absF(nx), absF(ny), absF(nz)
	proj := func(p [3]float64) [2]float64 {
		switch {
		case az >= ax && az >= ay:
			return [2]float64{p[0], p[1]}
		case ax >= ay:
			return [2]float64{p[1], p[2]}
		default:
			return [2]float64{p[2], p[0]}
		}
	}
	sign := 1.0
	if (az >= ax && az >= ay && nz < 0) || (ax >= ay && ax > az && nx < 0) || (ay > ax && ay > az && ny < 0) {
		sign = -1.0
	}
	idx := make([]int, len(face))
	for i := range idx {
		idx[i] = i
	}
	for len(idx) > 3 {
		clipped := false
		for step := 1; step <= len(idx); step++ {
			i := step % len(idx)
			prev := idx[(i+len(idx)-1)%len(idx)]
			curr := idx[i]
			next := idx[(i+1)%len(idx)]
			a, b, c := proj(face[prev]), proj(face[curr]), proj(face[next])
			if cross2D(a, b, c)*sign <= 0 {
				continue
			}
			if containsAny2D(idx, prev, curr, next, face, proj, a, b, c, sign) {
				continue
			}
			if !degenerateTriangle(face[prev], face[curr], face[next]) {
				tris = append(tris, ocl.Triangle{A: face[prev], B: face[curr], C: face[next]})
			}
			idx = append(idx[:i], idx[i+1:]...)
			clipped = true
			break
		}
		if !clipped { // fallback fan for degenerate non-simple faces
			for k := 1; k+1 < len(idx); k++ {
				if !degenerateTriangle(face[idx[0]], face[idx[k]], face[idx[k+1]]) {
					tris = append(tris, ocl.Triangle{A: face[idx[0]], B: face[idx[k]], C: face[idx[k+1]]})
				}
			}
			return tris
		}
	}
	if len(idx) == 3 && !degenerateTriangle(face[idx[0]], face[idx[1]], face[idx[2]]) {
		tris = append(tris, ocl.Triangle{A: face[idx[0]], B: face[idx[1]], C: face[idx[2]]})
	}
	return tris
}

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func cross2D(a, b, c [2]float64) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

func containsAny2D(idx []int, prev, curr, next int, face [][3]float64, proj func([3]float64) [2]float64, a, b, c [2]float64, sign float64) bool {
	for _, k := range idx {
		if k == prev || k == curr || k == next {
			continue
		}
		p := proj(face[k])
		if cross2D(a, b, p)*sign >= 0 && cross2D(b, c, p)*sign >= 0 && cross2D(c, a, p)*sign >= 0 {
			return true
		}
	}
	return false
}

// degenerateTriangle reports whether a facet has a zero-length edge or zero area. Uses a tight
// threshold (1e-12 edge², 1e-14 area²) so valid fine-fillet slivers are preserved (#153).
func degenerateTriangle(a, b, c [3]float64) bool {
	const edgeEps2 = 1e-12 // mm²
	const areaEps2 = 1e-14 // mm⁴
	ab, ac := sub3(b, a), sub3(c, a)
	cr := cross3(ab, ac)
	area2 := cr[0]*cr[0] + cr[1]*cr[1] + cr[2]*cr[2]
	return dist2(a, b) < edgeEps2 || dist2(b, c) < edgeEps2 || dist2(a, c) < edgeEps2 || area2 < areaEps2
}

// sub3 returns a − b.
func sub3(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

// cross3 returns a × b.
func cross3(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// dist2 returns the squared distance between a and b.
func dist2(a, b [3]float64) float64 {
	d := sub3(a, b)
	return d[0]*d[0] + d[1]*d[1] + d[2]*d[2]
}

// triCounts returns n threes — the per-face index counts for a flat triangle list.
func triCounts(n int) []int {
	counts := make([]int, n)
	for i := range counts {
		counts[i] = 3
	}
	return counts
}

// scanLines builds parallel Y-spanning scan lines across the stock's X extent, stepped by
// stepOver — the lines the drop-cutter rides down onto the surface.
func scanLines(stock Stock, stepOver float64) []ocl.ScanLine {
	if stepOver <= 0 {
		return nil
	}
	var lines []ocl.ScanLine
	for x := stock.Min.X; x <= stock.Max.X+1e-9; x += stepOver {
		lines = append(lines, ocl.ScanLine{X0: x, Y0: stock.Min.Y, X1: x, Y1: stock.Max.Y})
	}
	return lines
}

// scanLinesY builds parallel X-spanning scan lines across the stock's Y extent — the perpendicular
// counterpart of scanLines, used for the second (crosshatch) drop-cutter pass.
func scanLinesY(stock Stock, stepOver float64) []ocl.ScanLine {
	if stepOver <= 0 {
		return nil
	}
	var lines []ocl.ScanLine
	for y := stock.Min.Y; y <= stock.Max.Y+1e-9; y += stepOver {
		lines = append(lines, ocl.ScanLine{X0: stock.Min.X, Y0: y, X1: stock.Max.X, Y1: y})
	}
	return lines
}

// toVectorRows converts drop-cutter point rows into the generator's vector rows.
func toVectorRows(rows [][]ocl.Point3) [][]gcode.Vector3 {
	out := make([][]gcode.Vector3, len(rows))
	for i, row := range rows {
		vs := make([]gcode.Vector3, len(row))
		for j, p := range row {
			vs[j] = gcode.Vector3{X: p.X, Y: p.Y, Z: p.Z}
		}
		out[i] = vs
	}
	return out
}

// countRows counts the rows with enough points to cut (≥2).
func countRows(rows [][]gcode.Vector3) int {
	n := 0
	for _, r := range rows {
		if len(r) >= 2 {
			n++
		}
	}
	return n
}

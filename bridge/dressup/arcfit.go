// SPDX-License-Identifier: GPL-2.0-only

package dressup

import (
	"math"

	"oblikovati.org/cam/bridge/gcode"
)

// FitArcs replaces runs of >=3 co-circular planar G1 segments (at constant Z, within radial
// tolerance tol mm) with native G2/G3 arcs carrying exact I/J centre offsets (#160).
func FitArcs(path gcode.Path, tol float64) gcode.Path {
	if tol <= 0 {
		tol = 0.01
	}
	cmds := path.Commands
	out := make([]gcode.Command, 0, len(cmds))
	var px, py, pz float64
	posKnown := false
	for i := 0; i < len(cmds); {
		c := cmds[i]
		if posKnown && isPlanarLinearCut(c, pz) {
			if arcCmd, nextIdx, endX, endY, ok := tryFitArcRun(cmds, i, px, py, pz, tol); ok {
				out = append(out, arcCmd)
				px, py, i = endX, endY, nextIdx
				continue
			}
		}
		out = append(out, cloneCommand(c))
		nx, ny, nz, hasXY := endpoint(c, px, py, pz)
		px, py, pz = nx, ny, nz
		posKnown = posKnown || hasXY
		i++
	}
	return gcode.NewPath(out)
}

func isPlanarLinearCut(c gcode.Command, pz float64) bool {
	if c.Name != "G1" {
		return false
	}
	if z, ok := c.Params["Z"]; ok && math.Abs(z-pz) > 1e-6 {
		return false
	}
	_, hx := c.Params["X"]
	_, hy := c.Params["Y"]
	return hx || hy
}

// tryFitArcRun tries to fit a circular arc to >=3 consecutive planar G1 segments starting at i.
func tryFitArcRun(cmds []gcode.Command, i int, sx, sy, sz, tol float64) (gcode.Command, int, float64, float64, bool) {
	pts := [][2]float64{{sx, sy}}
	j := i
	cx, cy := sx, sy
	feed := cmds[i].Params["F"]
	for j < len(cmds) && isPlanarLinearCut(cmds[j], sz) {
		nx, ny, _, _ := endpoint(cmds[j], cx, cy, sz)
		if math.Hypot(nx-cx, ny-cy) < 1e-9 {
			break
		}
		pts = append(pts, [2]float64{nx, ny})
		cx, cy = nx, ny
		j++
	}
	if len(pts) < 4 { // need at least 3 segments (4 points) to distinguish an arc from a corner
		return gcode.Command{}, i, 0, 0, false
	}
	ox, oy, r, ok := circleFrom3Points(pts[0], pts[1], pts[2])
	if !ok || r < tol*2 || r > 1e4 {
		return gcode.Command{}, i, 0, 0, false
	}
	ccw := cross2(pts[0], pts[1], pts[2]) > 0
	// Greedily extend while points lie within tol of the circle and turn in the same direction
	// without exceeding 180° (keeps arcs unambiguous for every controller).
	endK := 3
	for k := 3; k < len(pts); k++ {
		if math.Abs(math.Hypot(pts[k][0]-ox, pts[k][1]-oy)-r) > tol {
			break
		}
		if (cross2(pts[k-2], pts[k-1], pts[k]) > 0) != ccw {
			break
		}
		if sweepBetween(ox, oy, pts[0], pts[k], ccw) > math.Pi {
			break
		}
		endK = k + 1
	}
	if endK < 4 {
		return gcode.Command{}, i, 0, 0, false
	}
	last := pts[endK-1]
	name := "G2"
	if ccw {
		name = "G3"
	}
	params := map[string]float64{"X": last[0], "Y": last[1], "I": ox - sx, "J": oy - sy}
	if feed > 0 {
		params["F"] = feed
	}
	return gcode.NewCommand(name, params), i + endK - 1, last[0], last[1], true
}

func circleFrom3Points(a, b, c [2]float64) (cx, cy, r float64, ok bool) {
	d := 2 * (a[0]*(b[1]-c[1]) + b[0]*(c[1]-a[1]) + c[0]*(a[1]-b[1]))
	if math.Abs(d) < 1e-9 {
		return 0, 0, 0, false
	}
	a2 := a[0]*a[0] + a[1]*a[1]
	b2 := b[0]*b[0] + b[1]*b[1]
	c2 := c[0]*c[0] + c[1]*c[1]
	cx = (a2*(b[1]-c[1]) + b2*(c[1]-a[1]) + c2*(a[1]-b[1])) / d
	cy = (a2*(c[0]-b[0]) + b2*(a[0]-c[0]) + c2*(b[0]-a[0])) / d
	return cx, cy, math.Hypot(a[0]-cx, a[1]-cy), true
}

func cross2(a, b, c [2]float64) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

func sweepBetween(ox, oy float64, a, b [2]float64, ccw bool) float64 {
	a0 := math.Atan2(a[1]-oy, a[0]-ox)
	a1 := math.Atan2(b[1]-oy, b[0]-ox)
	var s float64
	if ccw {
		s = a1 - a0
	} else {
		s = a0 - a1
	}
	for s < 0 {
		s += 2 * math.Pi
	}
	return s
}

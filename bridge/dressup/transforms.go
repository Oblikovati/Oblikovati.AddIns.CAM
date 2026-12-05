// SPDX-License-Identifier: GPL-2.0-only

package dressup

import "oblikovati.org/cam/bridge/gcode"

// ApplyArray repeats a toolpath across a (copiesX × copiesY) rectangular grid spaced by
// (stepX, stepY) millimetres (#160).
func ApplyArray(path gcode.Path, copiesX, copiesY int, stepX, stepY float64) gcode.Path {
	if copiesX < 1 {
		copiesX = 1
	}
	if copiesY < 1 {
		copiesY = 1
	}
	out := make([]gcode.Command, 0, len(path.Commands)*copiesX*copiesY)
	for iy := 0; iy < copiesY; iy++ {
		for ix := 0; ix < copiesX; ix++ {
			dx, dy := float64(ix)*stepX, float64(iy)*stepY
			for _, c := range path.Commands {
				cl := cloneCommand(c)
				if x, ok := cl.Params["X"]; ok {
					cl.Params["X"] = x + dx
				}
				if y, ok := cl.Params["Y"]; ok {
					cl.Params["Y"] = y + dy
				}
				out = append(out, cl)
			}
		}
	}
	return gcode.NewPath(out)
}

// ApplyMirror mirrors a toolpath across X=pivotX and/or Y=pivotY, flipping G2<->G3 and arc I/J
// offsets when mirroring an odd number of axes so arc winding stays geometrically exact (#160).
func ApplyMirror(path gcode.Path, mirrorX, mirrorY bool, pivotX, pivotY float64) gcode.Path {
	if !mirrorX && !mirrorY {
		return clonePath(path)
	}
	flipArc := mirrorX != mirrorY
	out := make([]gcode.Command, 0, len(path.Commands))
	for _, c := range path.Commands {
		cl := cloneCommand(c)
		if mirrorX {
			if x, ok := cl.Params["X"]; ok {
				cl.Params["X"] = 2*pivotX - x
			}
			if i, ok := cl.Params["I"]; ok {
				cl.Params["I"] = -i
			}
		}
		if mirrorY {
			if y, ok := cl.Params["Y"]; ok {
				cl.Params["Y"] = 2*pivotY - y
			}
			if j, ok := cl.Params["J"]; ok {
				cl.Params["J"] = -j
			}
		}
		if flipArc {
			switch cl.Name {
			case "G2":
				cl.Name = "G3"
			case "G3":
				cl.Name = "G2"
			}
		}
		out = append(out, cl)
	}
	return gcode.NewPath(out)
}

// ApplyZCorrect shifts cutting move Z coordinates using a surface height-map probe callback
// zOffsetAt(x, y) (e.g. for PCB engraving on warped stock) (#160).
func ApplyZCorrect(path gcode.Path, zOffsetAt func(x, y float64) float64) gcode.Path {
	if zOffsetAt == nil {
		return clonePath(path)
	}
	out := make([]gcode.Command, 0, len(path.Commands))
	var px, py, pz float64
	for _, c := range path.Commands {
		cl := cloneCommand(c)
		nx, ny, nz, _ := endpoint(c, px, py, pz)
		if cl.Name == "G1" || cl.Name == "G2" || cl.Name == "G3" {
			if _, hasZ := cl.Params["Z"]; hasZ {
				cl.Params["Z"] = nz + zOffsetAt(nx, ny)
			}
		}
		px, py, pz = nx, ny, nz
		out = append(out, cl)
	}
	return gcode.NewPath(out)
}

// ApplyBoundary keeps only cutting moves whose endpoints lie inside [minX,maxX] × [minY,maxY],
// inserting clearance retracts whenever a cut leaves and re-enters the boundary box (#160).
func ApplyBoundary(path gcode.Path, minX, minY, maxX, maxY, clearanceZ float64) gcode.Path {
	inBox := func(x, y float64) bool {
		return x >= minX-1e-6 && x <= maxX+1e-6 && y >= minY-1e-6 && y <= maxY+1e-6
	}
	out := make([]gcode.Command, 0, len(path.Commands))
	var px, py, pz float64
	skipped := false
	for _, c := range path.Commands {
		nx, ny, nz, hasXY := endpoint(c, px, py, pz)
		isCut := c.Name == "G1" || c.Name == "G2" || c.Name == "G3"
		if isCut && hasXY && !inBox(nx, ny) {
			if !skipped {
				out = append(out, gcode.NewCommand("G0", map[string]float64{"Z": clearanceZ}))
				skipped = true
			}
			px, py, pz = nx, ny, nz
			continue
		}
		if skipped && isCut && hasXY {
			out = append(out,
				gcode.NewCommand("G0", map[string]float64{"X": px, "Y": py}),
				gcode.NewCommand("G1", map[string]float64{"Z": pz}),
			)
			skipped = false
		}
		out = append(out, cloneCommand(c))
		px, py, pz = nx, ny, nz
	}
	return gcode.NewPath(out)
}

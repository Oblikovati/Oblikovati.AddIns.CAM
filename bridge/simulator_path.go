// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"strings"

	"oblikovati.org/cam/bridge/gcode"
)

// Toolpath extraction for the simulator: the tool's motion path is recovered from the posted
// G-code by walking the rapid/feed motion commands and tracking the (sticky) tool position. Arcs
// are taken to their endpoint — enough for a path preview/playback (not material removal).

// toolpathFromGCode returns the tool's motion polyline (mm) from a posted program: one point per
// G0/G1/G2/G3 move, with each axis sticky across commands that omit it. Canned drilling/tapping
// cycles are expanded to their plunge motion first, so drilled holes appear in the path.
func toolpathFromGCode(gcodeText string) []gcode.Vector3 {
	points, _ := motionWithKinds(gcodeText)
	return points
}

// motionWithKinds returns the motion polyline (mm) and, aligned to it, whether each point was
// reached by a cutting move (feed) rather than a rapid — interpolating G2/G3 arcs/helices and
// respecting modal motion, G20/G21 units, and G90/G91 positioning (#158).
func motionWithKinds(gcodeText string) ([]gcode.Vector3, []bool) {
	cmds := make([]gcode.Command, 0)
	for _, line := range strings.Split(gcodeText, "\n") {
		cmds = append(cmds, gcode.ParseCommand(line))
	}
	var points []gcode.Vector3
	var feed []bool
	var cur gcode.Vector3
	modalMotion := ""
	unitScale := 1.0 // 1.0 for G21 mm, 25.4 for G20 inches
	incremental := false
	for _, cmd := range gcode.ExpandCannedCycles(gcode.NewPath(cmds)).Commands {
		switch cmd.Name {
		case "G20":
			unitScale = 25.4
			continue
		case "G21":
			unitScale = 1.0
			continue
		case "G90":
			incremental = false
			continue
		case "G91":
			incremental = true
			continue
		}
		eff := cmd
		if isMotionCommand(cmd.Name) {
			modalMotion = cmd.Name
		} else if cmd.Name == "" && modalMotion != "" && hasAnyAxis(cmd) {
			eff.Name = modalMotion
		}
		next := applyAxesScaled(cur, eff, unitScale, incremental)
		if isMotionCommand(eff.Name) {
			isFeed := isFeedMove(eff.Name)
			if len(points) > 0 && (eff.Name == "G2" || eff.Name == "G3" || eff.Name == "G02" || eff.Name == "G03") {
				scaledCmd := scaleArcOffsets(eff, unitScale)
				for _, pt := range interpolateArcPoints(cur, next, scaledCmd, 0.5) {
					points = append(points, pt)
					feed = append(feed, isFeed)
				}
			} else {
				points = append(points, next)
				feed = append(feed, isFeed)
			}
		}
		cur = next
	}
	return points, feed
}

func hasAnyAxis(c gcode.Command) bool {
	_, hx := c.Params["X"]
	_, hy := c.Params["Y"]
	_, hz := c.Params["Z"]
	return hx || hy || hz
}

func applyAxesScaled(cur gcode.Vector3, cmd gcode.Command, scale float64, inc bool) gcode.Vector3 {
	if x, ok := cmd.Params["X"]; ok {
		if inc {
			cur.X += x * scale
		} else {
			cur.X = x * scale
		}
	}
	if y, ok := cmd.Params["Y"]; ok {
		if inc {
			cur.Y += y * scale
		} else {
			cur.Y = y * scale
		}
	}
	if z, ok := cmd.Params["Z"]; ok {
		if inc {
			cur.Z += z * scale
		} else {
			cur.Z = z * scale
		}
	}
	return cur
}

func scaleArcOffsets(cmd gcode.Command, scale float64) gcode.Command {
	if scale == 1.0 {
		return cmd
	}
	p := make(map[string]float64, len(cmd.Params))
	for k, v := range cmd.Params {
		if k == "I" || k == "J" || k == "K" {
			p[k] = v * scale
		} else {
			p[k] = v
		}
	}
	return gcode.NewCommand(cmd.Name, p)
}

// isMotionCommand reports whether a G-code name is a rapid or feed move (incl. leading-zero forms).
func isMotionCommand(name string) bool {
	switch name {
	case "G0", "G1", "G2", "G3", "G00", "G01", "G02", "G03":
		return true
	}
	return false
}

// isFeedMove reports whether a motion command cuts (feed) rather than rapids (G0).
func isFeedMove(name string) bool {
	return isMotionCommand(name) && name != "G0" && name != "G00"
}

// segmentLines builds an indexed line list (coords in the host's centimetres) of the polyline
// segments selected by want — segment i joins points[i] and points[i+1]. Each kept segment carries
// its own pair of vertices, so segments of different colours can be drawn from separate calls.
func segmentLines(points []gcode.Vector3, want func(i int) bool) ([]float64, []int) {
	var coords []float64
	var indices []int
	for i := 0; i+1 < len(points); i++ {
		if !want(i) {
			continue
		}
		base := len(coords) / 3
		coords = appendPointCm(appendPointCm(coords, points[i]), points[i+1])
		indices = append(indices, base, base+1)
	}
	return coords, indices
}

// appendPointCm appends a millimetre point to a coordinate stream in the host's centimetres.
func appendPointCm(coords []float64, p gcode.Vector3) []float64 {
	return append(coords, p.X/cmToMM, p.Y/cmToMM, p.Z/cmToMM)
}

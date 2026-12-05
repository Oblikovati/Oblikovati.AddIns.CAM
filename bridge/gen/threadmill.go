// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"errors"
	"fmt"
	"math"

	"oblikovati.org/cam/bridge/gcode"
)

// ThreadMillParams configure single-point thread milling: a thread is cut into a pre-drilled
// hole (internal) or onto a boss (external) by helically interpolating the tool around the
// thread axis, advancing one Pitch per revolution. The tool centre orbits at the major radius
// offset by the tool radius — inward for an internal thread, outward for an external one.
type ThreadMillParams struct {
	MajorRadius   float64 // mm — nominal major thread radius
	MinorRadius   float64 // mm — minor thread radius (pilot hole radius for internal; root radius for external); 0 → omit pilot check / use MajorRadius
	ToolRadius    float64 // mm — thread-mill cutter radius
	Pitch         float64 // mm — exact thread lead (axial advance per full 360° revolution)
	Internal      bool    // internal thread (in a hole) vs external (on a boss)
	LeftHand      bool    // false → right-hand thread (default); true → left-hand thread (#151)
	Climb         bool    // climb vs conventional milling
	Passes        int     // radial spring/step-in passes (>=1); <=1 → single full-depth pass (#151)
	RetractHeight float64 // mm — clearance Z for leading positioning and exit retract; raised above top if below (#151)
}

// GenerateThreadMill produces the thread-milling toolpath between the thread's top and bottom
// centre points (a vertical edge): leading clearance retract, safe entry (hole centre for internal;
// outside the boss for external), helical lead-in, exact-pitch helical passes with correct
// handedness (bottom-up G3 for right-hand internal climb), helical lead-out, and clearance
// retract (#151).
func GenerateThreadMill(top, bottom gcode.Vector3, p ThreadMillParams) ([]gcode.Command, error) {
	if err := validateThreadMill(top, bottom, p); err != nil {
		return nil, err
	}
	orbit, err := threadOrbitRadius(p)
	if err != nil {
		return nil, err
	}
	ccw := p.Climb
	if !p.Internal {
		ccw = !ccw
	}
	arc := "G2"
	if ccw {
		arc = "G3"
	}
	// Right-hand thread: CCW moves +Z (bottom-up), CW moves -Z (top-down); left-hand reverses (#151).
	bottomUp := ccw != p.LeftHand
	retractZ := p.RetractHeight
	if retractZ <= top.Z {
		retractZ = top.Z + 2.0
	}
	passes := p.Passes
	if passes < 1 {
		passes = 1
	}
	t := threadState{
		cx: top.X, cy: top.Y,
		orbit: orbit, toolR: p.ToolRadius, pitch: p.Pitch,
		internal: p.Internal, bottomUp: bottomUp, arc: arc, retractZ: retractZ,
	}
	turns := int(math.Ceil(round6((top.Z - bottom.Z) / p.Pitch)))
	if turns < 1 {
		turns = 1
	}
	return t.allPasses(top.Z, bottom.Z, turns, passes), nil
}

// threadOrbitRadius computes the final tool-centre orbit radius and verifies pilot-hole clearance.
func threadOrbitRadius(p ThreadMillParams) (float64, error) {
	if p.Internal {
		if p.MinorRadius > 0 && p.ToolRadius >= p.MinorRadius {
			return 0, fmt.Errorf("thread mill tool radius %g does not fit inside internal minor radius %g", p.ToolRadius, p.MinorRadius)
		}
		orbit := p.MajorRadius - p.ToolRadius
		if orbit <= 0 {
			return 0, fmt.Errorf("thread mill tool radius %g too large for major radius %g", p.ToolRadius, p.MajorRadius)
		}
		return orbit, nil
	}
	baseR := p.MajorRadius
	if p.MinorRadius > 0 {
		baseR = p.MinorRadius
	}
	return baseR + p.ToolRadius, nil
}

// threadState carries the resolved thread geometry through the per-move generation.
type threadState struct {
	cx, cy   float64
	orbit    float64
	toolR    float64
	pitch    float64
	internal bool
	bottomUp bool
	arc      string
	retractZ float64
}

// allPasses emits one or more radial step-in passes at exact pitch, prefixed by a clearance retract.
func (t threadState) allPasses(topZ, bottomZ float64, turns, passes int) []gcode.Command {
	cmds := []gcode.Command{gcode.NewCommand("G0", map[string]float64{"Z": t.retractZ})}
	threadDepth := 0.6134 * t.pitch // standard ISO 60° thread height
	for pass := 1; pass <= passes; pass++ {
		rem := float64(passes-pass) / float64(passes) * threadDepth
		var passOrbit float64
		if t.internal {
			passOrbit = math.Max(t.orbit-rem, t.orbit*0.5)
		} else {
			passOrbit = t.orbit + rem
		}
		cmds = append(cmds, t.singlePass(topZ, bottomZ, turns, passOrbit)...)
	}
	return cmds
}

// singlePass emits one thread pass at orbit radius r with exact pitch per revolution: safe entry
// (axis for internal; outside boss for external), helical lead-in, exact-pitch 180° half-arcs,
// helical lead-out, and clearance retract (#151).
func (t threadState) singlePass(topZ, bottomZ float64, turns int, r float64) []gcode.Command {
	startZ := topZ
	dir := -1.0
	if t.bottomUp {
		startZ = bottomZ
		dir = 1.0
	}
	entryX := t.cx
	if !t.internal {
		// External thread: enter and exit outside the boss, never at the solid boss centre (#151).
		entryX = t.cx + r + math.Max(t.toolR, t.pitch)
	}
	leadDZ := dir * t.pitch / 4
	halfPitch := dir * t.pitch / 2

	cmds := []gcode.Command{
		gcode.NewCommand("G0", map[string]float64{"X": entryX, "Y": t.cy}),
		gcode.NewCommand("G0", map[string]float64{"Z": startZ}),
		t.leadArc(entryX, t.cx+r, startZ+leadDZ),
	}
	curZ := startZ + leadDZ
	for i := 0; i < turns; i++ {
		curZ += halfPitch
		cmds = append(cmds, t.halfArc(-r, curZ))
		curZ += halfPitch
		cmds = append(cmds, t.halfArc(r, curZ))
	}
	return append(cmds,
		t.leadArc(t.cx+r, entryX, curZ+leadDZ),
		gcode.NewCommand("G0", map[string]float64{"Z": t.retractZ}),
	)
}

// halfArc is one 180° thread arc ending at the axis offset dx (Y on the axis) at depth z, with
// the centre on the thread axis.
func (t threadState) halfArc(dx, z float64) gcode.Command {
	return gcode.NewCommand(t.arc, map[string]float64{"X": t.cx + dx, "Y": t.cy, "Z": z, "I": dx, "J": 0})
}

// leadArc is a half-circle (on the Y=cy diameter) from absolute X fromX to toX at depth z, used
// to ease helically on/off the thread; its centre sits midway between the two points.
func (t threadState) leadArc(fromX, toX, z float64) gcode.Command {
	mid := (fromX + toX) / 2
	return gcode.NewCommand(t.arc, map[string]float64{"X": toX, "Y": t.cy, "Z": z, "I": mid - fromX, "J": 0})
}

// validateThreadMill rejects illegal geometry and parameters.
func validateThreadMill(top, bottom gcode.Vector3, p ThreadMillParams) error {
	if !isClose(top.X-bottom.X, 0) || !isClose(top.Y-bottom.Y, 0) {
		return fmt.Errorf("thread axis is not aligned with Z: top=%v bottom=%v", top, bottom)
	}
	if top.Z <= bottom.Z {
		return errors.New("thread top must be above its bottom")
	}
	if p.MajorRadius <= 0 {
		return fmt.Errorf("thread major radius must be > 0, got %g", p.MajorRadius)
	}
	if p.MinorRadius < 0 || (p.MinorRadius > 0 && p.MinorRadius >= p.MajorRadius) {
		return fmt.Errorf("thread minor radius %g must be in [0, %g)", p.MinorRadius, p.MajorRadius)
	}
	if p.Pitch <= 0 {
		return fmt.Errorf("thread pitch must be > 0, got %g", p.Pitch)
	}
	return nil
}

// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"math"

	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/ocl"
)

// TiltedPlaneStyle selects the controller-specific 3+2 tilted workplane G-code dialect (#159).
type TiltedPlaneStyle string

const (
	TiltedPlaneNone       TiltedPlaneStyle = ""           // direct rotary G0 A/B/C positioning
	TiltedPlaneFanucG682  TiltedPlaneStyle = "fanuc_g682" // Fanuc / Haas G68.2 + G53.1 / G69
	TiltedPlaneHeidenhain TiltedPlaneStyle = "heidenhain" // Heidenhain PLANE SPATIAL / PLANE RESET
)

// Workplane defines an orthonormal local machining frame (origin + right-handed basis X/Y/Z in
// world millimetres) and optional WCS override (e.g. "G54", "G55"). All 2.5D, hole, and 3D OCL
// operations operate in the workplane's local frame (local Z = tool axis), enabling 3+2 indexed
// 5-axis machining without duplicating toolpath algorithms (#159).
type Workplane struct {
	Name   string        `json:"name,omitempty"`
	WCS    string        `json:"wcs,omitempty"` // optional WCS override ("G54".."G59")
	Origin gcode.Vector3 `json:"origin"`
	XAxis  gcode.Vector3 `json:"xAxis"`
	YAxis  gcode.Vector3 `json:"yAxis"`
	ZAxis  gcode.Vector3 `json:"zAxis"`
}

// WorldWorkplane returns the default Z-up world machining frame.
func WorldWorkplane() Workplane {
	return Workplane{
		Name:  "World",
		XAxis: gcode.Vector3{X: 1},
		YAxis: gcode.Vector3{Y: 1},
		ZAxis: gcode.Vector3{Z: 1},
	}
}

// WorkplaneFromOriginNormal constructs a right-handed orthonormal Workplane whose local +Z aligns
// with normal (and local +X aligns with refX projected orthogonal to normal, defaulting to world X
// or Y when parallel) (#159).
func WorkplaneFromOriginNormal(origin, normal, refX gcode.Vector3) (Workplane, error) {
	z, ok := normVec3(normal)
	if !ok {
		return Workplane{}, fmt.Errorf("workplane normal is zero: %+v", normal)
	}
	rx, ok := normVec3(refX)
	if !ok || math.Abs(dotVec3(rx, z)) > 0.999 {
		rx = gcode.Vector3{X: 1}
		if math.Abs(dotVec3(rx, z)) > 0.999 {
			rx = gcode.Vector3{Y: 1}
		}
	}
	y, ok := normVec3(crossVec3(z, rx))
	if !ok {
		return Workplane{}, fmt.Errorf("workplane basis degenerate for normal %+v", normal)
	}
	x := crossVec3(y, z)
	return Workplane{Origin: origin, XAxis: x, YAxis: y, ZAxis: z}, nil
}

// WorldToLocal transforms a world-space point (mm) into this workplane's local coordinates.
func (w Workplane) WorldToLocal(p gcode.Vector3) gcode.Vector3 {
	d := gcode.Vector3{X: p.X - w.Origin.X, Y: p.Y - w.Origin.Y, Z: p.Z - w.Origin.Z}
	return gcode.Vector3{X: dotVec3(d, w.XAxis), Y: dotVec3(d, w.YAxis), Z: dotVec3(d, w.ZAxis)}
}

// LocalToWorld transforms a local-frame point (mm) back into world coordinates.
func (w Workplane) LocalToWorld(p gcode.Vector3) gcode.Vector3 {
	return gcode.Vector3{
		X: w.Origin.X + p.X*w.XAxis.X + p.Y*w.YAxis.X + p.Z*w.ZAxis.X,
		Y: w.Origin.Y + p.X*w.XAxis.Y + p.Y*w.YAxis.Y + p.Z*w.ZAxis.Y,
		Z: w.Origin.Z + p.X*w.XAxis.Z + p.Y*w.YAxis.Z + p.Z*w.ZAxis.Z,
	}
}

// TransformTrianglesToLocal transforms a world-space triangle mesh into this workplane's local
// Z-up frame so OCL DropCutter and Waterline can machine any 3+2 indexed orientation (#159).
func (w Workplane) TransformTrianglesToLocal(tris []ocl.Triangle) []ocl.Triangle {
	out := make([]ocl.Triangle, len(tris))
	for i, t := range tris {
		a := w.WorldToLocal(gcode.Vector3{X: t.A[0], Y: t.A[1], Z: t.A[2]})
		b := w.WorldToLocal(gcode.Vector3{X: t.B[0], Y: t.B[1], Z: t.B[2]})
		c := w.WorldToLocal(gcode.Vector3{X: t.C[0], Y: t.C[1], Z: t.C[2]})
		out[i] = ocl.Triangle{A: [3]float64{a.X, a.Y, a.Z}, B: [3]float64{b.X, b.Y, b.Z}, C: [3]float64{c.X, c.Y, c.Z}}
	}
	return out
}

// EulerXYZDeg returns intrinsic XYZ Euler angles (degrees) rotating world axes into this workplane.
func (w Workplane) EulerXYZDeg() (rx, ry, rz float64) {
	// Rotation matrix R has columns XAxis, YAxis, ZAxis: R[row][col].
	const radToDeg = 180.0 / math.Pi
	sy := clampUnit(w.ZAxis.X) // R[0][2] = sin(ry)
	ry = math.Asin(sy)
	if math.Abs(math.Cos(ry)) > 1e-6 {
		rx = math.Atan2(-w.ZAxis.Y, w.ZAxis.Z)
		rz = math.Atan2(-w.YAxis.X, w.XAxis.X)
	} else {
		rx = math.Atan2(w.YAxis.Z, w.YAxis.Y)
		rz = 0
	}
	return rx * radToDeg, ry * radToDeg, rz * radToDeg
}

// TiltedPlaneSetupCommands emits controller-specific 3+2 tilted workplane activation commands (#159).
func (w Workplane) TiltedPlaneSetupCommands(style TiltedPlaneStyle) []gcode.Command {
	var cmds []gcode.Command
	if w.WCS != "" {
		cmds = append(cmds, gcode.NewCommand(w.WCS, nil))
	}
	rx, ry, rz := w.EulerXYZDeg()
	switch style {
	case TiltedPlaneFanucG682:
		cmds = append(cmds,
			gcode.NewCommand("G68.2", map[string]float64{
				"X": w.Origin.X, "Y": w.Origin.Y, "Z": w.Origin.Z,
				"I": rx, "J": ry, "K": rz,
			}),
			gcode.NewCommand("G53.1", nil),
		)
	case TiltedPlaneHeidenhain:
		cmds = append(cmds, gcode.NewCommand(
			fmt.Sprintf("PLANE SPATIAL SPA%+.3f SPB%+.3f SPC%+.3f STAY", rx, ry, rz), nil))
	default:
		if math.Abs(rx) > 1e-4 || math.Abs(ry) > 1e-4 || math.Abs(rz) > 1e-4 {
			cmds = append(cmds, gcode.NewCommand("G0", map[string]float64{"A": rx, "B": ry, "C": rz}))
		}
	}
	return cmds
}

// TiltedPlaneCancelCommands emits the matching tilted workplane cancel sequence (#159).
func TiltedPlaneCancelCommands(style TiltedPlaneStyle) []gcode.Command {
	switch style {
	case TiltedPlaneFanucG682:
		return []gcode.Command{gcode.NewCommand("G69", nil)}
	case TiltedPlaneHeidenhain:
		return []gcode.Command{gcode.NewCommand("PLANE RESET STAY", nil)}
	default:
		return nil
	}
}

func dotVec3(a, b gcode.Vector3) float64 { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }

func crossVec3(a, b gcode.Vector3) gcode.Vector3 {
	return gcode.Vector3{X: a.Y*b.Z - a.Z*b.Y, Y: a.Z*b.X - a.X*b.Z, Z: a.X*b.Y - a.Y*b.X}
}

func normVec3(v gcode.Vector3) (gcode.Vector3, bool) {
	l := math.Sqrt(dotVec3(v, v))
	if l < 1e-9 {
		return gcode.Vector3{}, false
	}
	return gcode.Vector3{X: v.X / l, Y: v.Y / l, Z: v.Z / l}, true
}

func clampUnit(v float64) float64 {
	if v > 1 {
		return 1
	}
	if v < -1 {
		return -1
	}
	return v
}

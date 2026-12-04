// SPDX-License-Identifier: GPL-2.0-only

package post

import (
	"strings"
	"testing"

	"oblikovati.org/cam/bridge/gcode"
)

// TestLinuxCNCPLAndAxisModalSafety verifies P/L are never inch-scaled or float-formatted on G10/G4,
// non-modal I/J/R/Q are never suppressed under --axis-modal, and initial -1 coordinates survive (#141).
func TestLinuxCNCPLAndAxisModalSafety(t *testing.T) {
	objs := []Object{{Label: "op (test)", Path: gcode.NewPath([]gcode.Command{
		gcode.ParseCommand("G0 X-1 Y-1 Z-1"),
		gcode.ParseCommand("G4 P2"),
		gcode.ParseCommand("G4 P2"),
		gcode.ParseCommand("G10 L20 P1 Z0"),
		gcode.ParseCommand("G2 X10 Y0 I5 J0 F200"),
		gcode.ParseCommand("G2 X20 Y0 I5 J0 F200"),
		gcode.ParseCommand("G81 X10 Y10 Z-5 R2 F100"),
		gcode.ParseCommand("G81 X20 Y10 Z-5 R2 F100"),
	})}}
	out := ExportLinuxCNC(objs, "--no-header --inches --modal --axis-modal --no-show-editor")
	for _, want := range []string{
		"(begin operation: op [test])",
		"G0 X-0.0394 Y-0.0394 Z-0.0394",
		"G4 P2 ",
		"G10 Z0.0000 L20 P1 ",
		"I0.1969 J0.0000",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("LinuxCNC output missing %q:\n%s", want, out)
		}
	}
	if strings.Count(out, "G4 P2 ") != 2 {
		t.Errorf("non-modal G4 must not be suppressed under --modal:\n%s", out)
	}
	if strings.Count(out, "I0.1969") != 2 {
		t.Errorf("non-modal arc I must not be suppressed under --axis-modal:\n%s", out)
	}
	if strings.Count(out, "R0.0787") != 2 {
		t.Errorf("canned cycle R must not be suppressed under --axis-modal:\n%s", out)
	}
}

// TestLinuxCNCRigidTapG331 verifies LinuxCNC translates G84/G74 to G33.1 with K pitch in active units (#141).
func TestLinuxCNCRigidTapG331(t *testing.T) {
	objs := []Object{{Label: "tap", Path: gcode.NewPath([]gcode.Command{
		gcode.NewCommand("G84", map[string]float64{"X": 10, "Y": 20, "Z": -12, "R": 2, "F": 1.5, "S": 500}),
	})}}
	out := ExportLinuxCNC(objs, "--no-header --no-comments --no-show-editor")
	if !strings.Contains(out, "G33.1 Z-12.000 K1.500") {
		t.Errorf("expected LinuxCNC G33.1 Z-12.000 K1.500, got:\n%s", out)
	}
	if strings.Contains(out, "G84") {
		t.Errorf("raw G84 must not be emitted for LinuxCNC:\n%s", out)
	}
}

// TestFanucAndHaasSafetyFixes verifies millisecond dwell P, merged G43 Hn on first Z move,
// H/D preservation, K stripping on G17 arcs, and Fanuc M29 / Haas G94 rigid tapping (#141).
func TestFanucAndHaasSafetyFixes(t *testing.T) {
	objs := []Object{{Label: "op (inner)", Path: gcode.NewPath([]gcode.Command{
		gcode.NewCommand("M6", map[string]float64{"T": 2}),
		gcode.NewCommand("M3", map[string]float64{"S": 1000}),
		gcode.NewCommand("G4", map[string]float64{"P": 0.5}),
		gcode.NewCommand("G0", map[string]float64{"Z": 15}),
		gcode.NewCommand("G2", map[string]float64{"X": 10, "Y": 0, "I": 5, "J": 0, "K": 0, "F": 200}),
		gcode.NewCommand("G95", nil),
		gcode.NewCommand("G84", map[string]float64{"X": 5, "Y": 5, "Z": -10, "R": 2, "F": 1.5, "S": 1000}),
		gcode.NewCommand("G80", nil),
		gcode.NewCommand("G94", nil),
	})}}

	fanuc := ExportFanuc(objs, "")
	for _, want := range []string{
		"%\nO0001 (Exported by Oblikovati)\n",
		"(op [inner])",
		"G4 P500",
		"G0 Z15.000 G43 H2",
		"M29 S1000",
		"G84 X5.000 Y5.000 Z-10.000 R2.000 F1.500",
		"G28 G91 Z0.",
	} {
		if !strings.Contains(fanuc, want) {
			t.Errorf("Fanuc missing %q:\n%s", want, fanuc)
		}
	}
	if strings.Contains(fanuc, "K0.000") {
		t.Errorf("Fanuc G17 arc must not emit K:\n%s", fanuc)
	}

	haas := ExportHaas(objs, "--no-sequence-numbers --no-comments")
	for _, want := range []string{
		"G4 P500",
		"G0 Z15.0000 G43 H2",
		"G84 X5.0000 Y5.0000 Z-10.0000 R2.0000 F1500.0000",
		"G53 G0 Z0.",
	} {
		if !strings.Contains(haas, want) {
			t.Errorf("Haas missing %q:\n%s", want, haas)
		}
	}
	if strings.Contains(haas, "G95") {
		t.Errorf("Haas must tap in G94, not G95:\n%s", haas)
	}
}

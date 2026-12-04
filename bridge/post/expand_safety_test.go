// SPDX-License-Identifier: GPL-2.0-only

package post

import (
	"strings"
	"testing"

	"oblikovati.org/cam/bridge/gcode"
)

// TestGRBLExpansionSafety verifies G73/G85 expansion, negative-Q infinite-loop guard, stepped-hole
// curZ tracking, and --work-offset support on GRBL (#142).
func TestGRBLExpansionSafety(t *testing.T) {
	objs := []Object{{Label: "drill", Path: gcode.NewPath([]gcode.Command{
		gcode.ParseCommand("G0 Z15"),
		gcode.NewCommand("G99", nil),
		gcode.NewCommand("G73", map[string]float64{"X": 10, "Y": 10, "Z": -10, "R": 2, "Q": 3, "F": 100}),
		gcode.NewCommand("G85", map[string]float64{"X": 20, "Y": 10, "Z": -8, "R": 5, "F": 80}),
		gcode.NewCommand("G83", map[string]float64{"X": 30, "Y": 10, "Z": -10, "R": 2, "Q": -2, "F": 100}),
	})}}
	out := ExportGRBL(objs, "--no-header --no-comments --work-offset=G55 --no-show-editor")
	if !strings.Contains(out, "G55\n") {
		t.Errorf("GRBL --work-offset=G55 missing:\n%s", out)
	}
	for _, raw := range []string{"G73", "G85", "G83"} {
		if strings.Contains(out, raw) {
			t.Errorf("GRBL must expand %s:\n%s", raw, out)
		}
	}
	// Hole 1 ended at R=2 (G99); hole 2 has R=5, so Z must lift to Z5 before X20 Y10.
	z5 := strings.Index(out, "G0 Z5.000")
	x20 := strings.Index(out, "G0 X20.000 Y10.000")
	if z5 < 0 || x20 < 0 || z5 > x20 {
		t.Errorf("expected G0 Z5.000 before G0 X20.000 Y10.000 (no lateral crash):\n%s", out)
	}
	// G85 feeds out to R5 at F80.
	if !strings.Contains(out, "G1 Z5.000 F80.00") {
		t.Errorf("G85 should feed-retract to R5:\n%s", out)
	}
}

// TestMarlinExpansionAndDwellSafety verifies G73/G85 expansion, tap F*S feed, G4 S seconds dwell,
// and --work-offset on Marlin (#142).
func TestMarlinExpansionAndDwellSafety(t *testing.T) {
	objs := []Object{{Label: "op", Path: gcode.NewPath([]gcode.Command{
		gcode.NewCommand("G4", map[string]float64{"P": 2.5}),
		gcode.NewCommand("G82", map[string]float64{"X": 5, "Y": 5, "Z": -6, "R": 2, "P": 1.5, "F": 100}),
		gcode.NewCommand("G73", map[string]float64{"X": 15, "Y": 5, "Z": -9, "R": 2, "Q": 3, "F": 100}),
		gcode.NewCommand("G95", nil),
		gcode.NewCommand("G84", map[string]float64{"X": 25, "Y": 5, "Z": -10, "R": 2, "F": 1.5, "S": 1000}),
		gcode.NewCommand("G80", nil),
		gcode.NewCommand("G94", nil),
	})}}
	out := ExportMarlin(objs, "--no-comments --work-offset=G56")
	for _, want := range []string{"G56\n", "G4 S2.5\n", "G4 S1.5\n", "G1 Z-10.000 F1500.000\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("Marlin missing %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"G73", "G84", "G95", "G94", "G80", "G4 P"} {
		if strings.Contains(out, bad) {
			t.Errorf("Marlin output must not contain %q:\n%s", bad, out)
		}
	}
}

// TestHeidenhainKlartextSafety verifies C-arc R0, CP helical arcs, TOOL CALL without spindle,
// G73 expansion, tap F*S with spindle reversal, datum setting, and M5 before END PGM (#142).
func TestHeidenhainKlartextSafety(t *testing.T) {
	objs := []Object{{Label: "op", Path: gcode.NewPath([]gcode.Command{
		gcode.NewCommand("M6", map[string]float64{"T": 4}),
		gcode.NewCommand("G0", map[string]float64{"X": 10, "Y": 0, "Z": 5}),
		gcode.NewCommand("G2", map[string]float64{"X": 20, "Y": 10, "I": 0, "J": 10, "F": 200}),
		gcode.NewCommand("G3", map[string]float64{"X": 10, "Y": 0, "Z": 2, "I": -10, "J": 0, "F": 200}),
		gcode.NewCommand("M3", map[string]float64{"S": 1000}),
		gcode.NewCommand("G73", map[string]float64{"X": 5, "Y": 5, "Z": -8, "R": 2, "Q": 3, "F": 80}),
		gcode.NewCommand("G84", map[string]float64{"X": 15, "Y": 5, "Z": -10, "R": 2, "F": 1.5, "S": 1000}),
	})}}
	out := ExportHeidenhain(objs, "--no-comments --work-offset=G55")
	for _, want := range []string{
		"CYCL DEF 247 DATUM SETTING ~",
		"Q339=+2 ;DATUM NUMBER",
		"TOOL CALL 4 Z\n",
		"C X+20.000 Y+10.000 DR- R0 F200",
		"CP IPA+",
		"IZ-3.000 DR+ R0 F200",
		"L Z-8.000 R0 F80",
		"L Z-10.000 R0 F1500",
		" M4\n",
		" M5\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("Heidenhain missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "TOOL CALL 0") {
		t.Errorf("Heidenhain must never emit TOOL CALL 0:\n%s", out)
	}
}

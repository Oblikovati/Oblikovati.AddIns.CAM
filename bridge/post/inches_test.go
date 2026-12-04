// SPDX-License-Identifier: GPL-2.0-only

package post

import (
	"strings"
	"testing"

	"oblikovati.org/cam/bridge/gcode"
)

// TestAllPostsInchFeedScaling verifies every post processor converts mm/min feed rates to in/min
// (dividing by 25.4) when --inches is active (#138).
func TestAllPostsInchFeedScaling(t *testing.T) {
	objs := []Object{{
		Label: "op",
		Path: gcode.NewPath([]gcode.Command{
			gcode.ParseCommand("G1 X25.4 F254"),
		}),
	}}
	for _, dialect := range []string{"linuxcnc", "grbl", "fanuc", "haas", "marlin", "heidenhain"} {
		out, err := Export(dialect, objs, "--inches --no-comments")
		if err != nil {
			t.Fatalf("Export(%s): %v", dialect, err)
		}
		if !strings.Contains(out, "F10.0000") {
			t.Errorf("%s --inches: expected F10.0000 (254 mm/min = 10 in/min), got:\n%s", dialect, out)
		}
		if strings.Contains(out, "F254") {
			t.Errorf("%s --inches: unscaled mm/min feed F254 leaked into inch program:\n%s", dialect, out)
		}
	}
}

// TestAllPostsInchesPreservesExplicitPrecision verifies --inches defaults precision to 4 but does
// not overwrite an explicit --precision=N flag (#138).
func TestAllPostsInchesPreservesExplicitPrecision(t *testing.T) {
	objs := []Object{{
		Label: "op",
		Path: gcode.NewPath([]gcode.Command{
			gcode.ParseCommand("G1 X25.4 F254"),
		}),
	}}
	for _, dialect := range []string{"linuxcnc", "grbl", "fanuc", "haas", "marlin", "heidenhain"} {
		out, err := Export(dialect, objs, "--inches --precision=5 --no-comments")
		if err != nil {
			t.Fatalf("Export(%s): %v", dialect, err)
		}
		if !strings.Contains(out, "1.00000") || !strings.Contains(out, "F10.00000") {
			t.Errorf("%s --inches --precision=5: expected 5-decimal output, got:\n%s", dialect, out)
		}
	}
}

// SPDX-License-Identifier: GPL-2.0-only

package gen

import (
	"testing"

	"oblikovati.org/cam/bridge/gcode"
)

// TestToolLengthProbe checks the cycle stops spindle (M5), cancels TLO (G49), rapids in machine
// coordinates (G53), probes down at the setter, sets TLO relative to the probed position (G10 L10),
// and reactivates G43 H<n>, lifting clearance above setterTop when stock clearance is low (#144).
func TestToolLengthProbe(t *testing.T) {
	cmds, err := GenerateToolLengthProbe(-50, -50, 25, 3, ProbeParams{ClearanceZ: 10, ProbeFeed: 40})
	if err != nil {
		t.Fatalf("GenerateToolLengthProbe: %v", err)
	}
	var hasM5, hasG49, hasG53, hasG43 bool
	var probe, set gcode.Command
	for _, c := range cmds {
		switch c.Name {
		case "M5":
			hasM5 = true
		case "G49":
			hasG49 = true
		case "G53 G0":
			hasG53 = true
		case "G43":
			hasG43 = c.Params["H"] == 3
		case "G38.2":
			probe = c
		case "G10":
			set = c
		}
	}
	if !hasM5 || !hasG49 || !hasG53 || !hasG43 {
		t.Errorf("tool-length probe missing safety codes: M5=%v G49=%v G53=%v G43=%v", hasM5, hasG49, hasG53, hasG43)
	}
	if probe.Name == "" || probe.Params["F"] != 40 || probe.Params["Z"] >= 25 {
		t.Errorf("expected G38.2 below setter top 25 at F40, got %+v", probe)
	}
	if set.Params["L"] != 10 || set.Params["P"] != 3 || set.Params["Z"] != 25 {
		t.Errorf("expected G10 L10 P3 Z25, got %+v", set.Params)
	}
	// First G0 Z must clear setterTop + toolSetterGap = 30 even when ClearanceZ=10.
	if cmds[2].Params["Z"] < 30 {
		t.Errorf("initial clearance Z=%g is below setter top + gap (30)", cmds[2].Params["Z"])
	}
}

// TestToolLengthProbeErrors covers the degenerate feed / tool-number cases.
func TestToolLengthProbeErrors(t *testing.T) {
	if _, err := GenerateToolLengthProbe(0, 0, 25, 1, ProbeParams{ProbeFeed: 0}); err == nil {
		t.Error("a non-positive probe feed must error")
	}
	if _, err := GenerateToolLengthProbe(0, 0, 25, 0, ProbeParams{ProbeFeed: 40}); err == nil {
		t.Error("a non-positive tool number must error")
	}
}

// SPDX-License-Identifier: GPL-2.0-only

package bridge

import "oblikovati.org/cam/bridge/gcode"

// ApplyFeedRates assigns missing positive F words to cutting and canned-cycle commands using
// the tool controller's vertical and horizontal feeds scaled by scale (defaulting <=0 to 1).
// Commands that already carry a positive F, rapid moves (G0/G00), and commands inside feed-per-rev
// mode (G95..G94) are preserved unchanged (#139).
//
// Example:
//
//	path = ApplyFeedRates(path, tc, op.feedFactor())
func ApplyFeedRates(path gcode.Path, tc ToolController, scale float64) gcode.Path {
	if scale <= 0 {
		scale = 1
	}
	vert, horiz := tc.VertFeed*scale, tc.HorizFeed*scale
	if horiz <= 0 {
		horiz = vert
	}
	out := make([]gcode.Command, len(path.Commands))
	feedPerRev := false
	for i, c := range path.Commands {
		if c.Name == "G95" {
			feedPerRev = true
		} else if c.Name == "G94" {
			feedPerRev = false
		}
		out[i] = withMissingFeed(c, vert, horiz, feedPerRev)
	}
	return gcode.NewPath(out)
}

// withMissingFeed returns c unchanged unless it is a cutting/drilling command missing a positive
// F word outside G95 mode, in which case it returns a copy carrying vert or horiz feed.
func withMissingFeed(c gcode.Command, vert, horiz float64, feedPerRev bool) gcode.Command {
	if feedPerRev || c.Params["F"] > 0 {
		return c
	}
	f := feedForCommand(c, vert, horiz)
	if f <= 0 {
		return c
	}
	params := make(map[string]float64, len(c.Params)+1)
	for k, v := range c.Params {
		params[k] = v
	}
	params["F"] = f
	return gcode.NewCommand(c.Name, params)
}

// feedForCommand selects vertical feed for pure-Z plunges and drill cycles, horizontal feed for
// XY linear/arc/helical cuts, and 0 for non-cutting commands.
func feedForCommand(c gcode.Command, vert, horiz float64) float64 {
	switch c.Name {
	case "G1", "G01":
		_, hasX := c.Params["X"]
		_, hasY := c.Params["Y"]
		if !hasX && !hasY {
			return vert
		}
		return horiz
	case "G2", "G02", "G3", "G03":
		return horiz
	case "G81", "G82", "G83", "G73", "G85":
		return vert
	default:
		return 0
	}
}

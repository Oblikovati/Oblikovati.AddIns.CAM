// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"oblikovati.org/cam/bridge/gcode"
)

// SanityFinding is one pre-post check warning or error (#160).
type SanityFinding struct {
	Severity string // "error" | "warning"
	Code     string
	Message  string
}

// SanityReport summarises pre-post validation across a job and its generated toolpaths (#160).
type SanityReport struct {
	Findings  []SanityFinding
	ZMin      float64
	ZMax      float64
	ToolCount int
	OpCount   int
}

// HasErrors reports whether any finding has severity "error".
func (r SanityReport) HasErrors() bool {
	for _, f := range r.Findings {
		if f.Severity == "error" {
			return true
		}
	}
	return false
}

// RunSanityCheck validates tool number conflicts, missing feeds/spindle speeds, rapid stock
// collisions, and computes the program's Z envelope before G-code export (#160).
func RunSanityCheck(job *Job, results []OperationResult) SanityReport {
	rep := SanityReport{ZMin: math.Inf(1), ZMax: math.Inf(-1), OpCount: len(results)}
	if job == nil {
		rep.Findings = append(rep.Findings, SanityFinding{Severity: "error", Code: "NO_JOB", Message: "job is nil"})
		return rep
	}
	rep.ToolCount = len(job.Tools)
	checkToolConflicts(job.Tools, &rep)
	stockTop := job.Stock.TopZ()
	for _, r := range results {
		checkOpFeeds(r, &rep)
		for _, msg := range gcode.LintRapids(r.Path) {
			rep.Findings = append(rep.Findings, SanityFinding{
				Severity: "error", Code: "RAPID_CRASH",
				Message: fmt.Sprintf("op %q: %s", r.Label, msg),
			})
		}
		checkStockRapids(r, stockTop, &rep)
		updateZEnvelope(r.Path, &rep)
	}
	if math.IsInf(rep.ZMin, 1) {
		rep.ZMin, rep.ZMax = 0, 0
	}
	return rep
}

func checkToolConflicts(tools []ToolController, rep *SanityReport) {
	seen := make(map[int]ToolBit, len(tools))
	for _, tc := range tools {
		if prev, dup := seen[tc.ToolNumber]; dup {
			if prev.Diameter != tc.Tool.Diameter || prev.ShapeType != tc.Tool.ShapeType {
				rep.Findings = append(rep.Findings, SanityFinding{
					Severity: "error", Code: "DUPLICATE_TOOL_NUMBER",
					Message: fmt.Sprintf("tool T%d assigned to conflicting bits (%s ⌀%g vs %s ⌀%g)",
						tc.ToolNumber, prev.ShapeType, prev.Diameter, tc.Tool.ShapeType, tc.Tool.Diameter),
				})
			}
		} else {
			seen[tc.ToolNumber] = tc.Tool
		}
	}
}

func checkOpFeeds(r OperationResult, rep *SanityReport) {
	if r.Controller.SpindleSpeed <= 0 {
		rep.Findings = append(rep.Findings, SanityFinding{
			Severity: "warning", Code: "ZERO_SPINDLE",
			Message: fmt.Sprintf("op %q has zero spindle speed", r.Label),
		})
	}
	if r.Controller.HorizFeed <= 0 && r.Controller.VertFeed <= 0 {
		rep.Findings = append(rep.Findings, SanityFinding{
			Severity: "error", Code: "ZERO_FEED",
			Message: fmt.Sprintf("op %q has zero horizontal and vertical feed", r.Label),
		})
	}
}

func checkStockRapids(r OperationResult, stockTop float64, rep *SanityReport) {
	curZ := math.Inf(1)
	for i, c := range r.Path.Commands {
		if z, ok := c.Params["Z"]; ok {
			curZ = z
		}
		if c.Name != "G0" && c.Name != "G00" {
			continue
		}
		_, hx := c.Params["X"]
		_, hy := c.Params["Y"]
		if (hx || hy) && curZ < stockTop-1e-6 {
			rep.Findings = append(rep.Findings, SanityFinding{
				Severity: "error", Code: "RAPID_CRASH",
				Message: fmt.Sprintf("op %q cmd %d: rapid XY move at Z=%g below stock top %g", r.Label, i, curZ, stockTop),
			})
		}
	}
}

func updateZEnvelope(path gcode.Path, rep *SanityReport) {
	for _, c := range path.Commands {
		if z, ok := c.Params["Z"]; ok {
			if z < rep.ZMin {
				rep.ZMin = z
			}
			if z > rep.ZMax {
				rep.ZMax = z
			}
		}
	}
}

// SetupSheet holds parametric depth/height offsets that bind dynamically to stock bounds and
// tool diameter instead of static numbers (#160).
type SetupSheet struct {
	ClearanceOffset  float64 // mm above stock top
	SafeOffset       float64 // mm above stock top
	StepDownFraction float64 // fraction of tool diameter (e.g. 0.5)
}

// DefaultSetupSheet returns standard parametric defaults (5 mm clearance, 2 mm safe, 0.5*D stepdown).
func DefaultSetupSheet() SetupSheet {
	return SetupSheet{ClearanceOffset: 5, SafeOffset: 2, StepDownFraction: 0.5}
}

// ApplyToBase binds OpBase clearance/safe/retract/start/final heights to stock and returns the
// computed parametric step-down (mm) for toolDiameter (#160).
func (s SetupSheet) ApplyToBase(stock Stock, toolDiameter float64, base *OpBase) float64 {
	top := stock.TopZ()
	base.ClearanceHeight = top + s.ClearanceOffset
	base.SafeHeight = top + s.SafeOffset
	base.RetractHeight = top + s.SafeOffset
	base.StartDepth = top
	base.FinalDepth = stock.BottomZ()
	if s.StepDownFraction > 0 && toolDiameter > 0 {
		return s.StepDownFraction * toolDiameter
	}
	return 1.0
}

// FormatOutputFilename expands CAM output filename template tokens:
// %D (document), %j (job), %T (tool number), %W (WCS), %O (operation) (#160).
func FormatOutputFilename(pattern, docName, jobLabel, wcs, opLabel string, toolNum int) string {
	r := strings.NewReplacer(
		"%D", docName,
		"%j", jobLabel,
		"%T", "T"+strconv.Itoa(toolNum),
		"%W", wcs,
		"%O", opLabel,
	)
	return r.Replace(pattern)
}

// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"fmt"
	"strconv"
	"strings"

	"oblikovati.org/cam/bridge/gcode"
	"oblikovati.org/cam/bridge/post"
)

// Multi-fixture program generation: when the Output tab checks several work coordinate systems
// (G54–G59), the program is ordered by Fixture, Tool, or Operation. When split output is off,
// all units are assembled into a single post.Export call with inline G54–G59 fixture switches
// so controllers never hit a mid-file M2/M30/%/END PGM (#140).

// namedProgram is one posted output unit: its file-name suffix and its G-code.
type namedProgram struct {
	Suffix string
	GCode  string
}

// postProgram posts the operation results, honouring the selected fixtures, order-by, and split
// output setting (#140).
func (e *Engine) postProgram(name string, results []OperationResult) (string, error) {
	e.mu.Lock()
	fixtures := checkedFixtures(e.wcs)
	if len(fixtures) == 0 {
		fixtures = []int{workOffsetOrOne(e.workOffset)}
	}
	order := orderByOrFixture(e.orderBy)
	extra := e.postArguments
	split := e.splitOutput
	e.mu.Unlock()

	if !split {
		e.setLastPrograms(nil)
		objs := combinedObjects(results, fixtures, order)
		return post.Export(name, objs, postArgsFor(fixtures[0], extra))
	}
	programs, err := buildSplitPrograms(name, results, fixtures, order, extra)
	if err != nil {
		return "", err
	}
	e.setLastPrograms(splitUnits(split, programs))
	return programs[0].GCode, nil
}

// combinedObjects builds one flat post.Object sequence across all fixtures and groups so a
// non-split job calls post.Export exactly once with inline G54..G59 switches (#140).
func combinedObjects(results []OperationResult, fixtures []int, order string) []post.Object {
	if len(fixtures) <= 1 && order == "Fixture" {
		return PostObjects(results)
	}
	switch order {
	case "Operation":
		return groupsAcrossFixtures(perOperation(results), fixtures)
	case "Tool":
		return groupsAcrossFixtures(groupResultsByTool(results), fixtures)
	default: // Fixture
		return fixturesWithResults(results, fixtures)
	}
}

// fixturesWithResults repeats the full operation list across each fixture with inline WCS switches.
func fixturesWithResults(results []OperationResult, fixtures []int) []post.Object {
	if len(fixtures) <= 1 {
		return PostObjects(results)
	}
	var out []post.Object
	clearZ := maxClearanceZ(results)
	for i, fixture := range fixtures {
		if i > 0 {
			out = append(out, fixtureSwitchObject(fixture, clearZ))
		}
		out = append(out, PostObjects(results)...)
	}
	return out
}

// groupsAcrossFixtures runs each contiguous group across every selected fixture, keeping the
// active tool loaded across fixtures without redundant tool changes (#140).
func groupsAcrossFixtures(groups []resultGroup, fixtures []int) []post.Object {
	var out []post.Object
	for _, group := range groups {
		clearZ := maxClearanceZ(group.results)
		for fi, fixture := range fixtures {
			if fi > 0 || len(out) > 0 {
				out = append(out, fixtureSwitchObject(fixture, clearZ))
			}
			if fi == 0 {
				out = append(out, PostObjects(group.results)...)
			} else {
				out = append(out, operationBodiesOnly(group.results)...)
			}
		}
	}
	return out
}

// operationBodiesOnly emits operation paths without repeating tool-change headers when the same
// tool group moves to the next fixture.
func operationBodiesOnly(results []OperationResult) []post.Object {
	out := make([]post.Object, 0, len(results))
	for _, r := range results {
		out = append(out, post.Object{Label: r.Label, Path: r.Path})
	}
	return out
}

// fixtureSwitchObject emits a safe Z retract (when known) and the fixture's G54..G59 code.
func fixtureSwitchObject(fixture int, clearanceZ float64) post.Object {
	wcs := fixtureSuffix(fixture)
	var cmds []gcode.Command
	if clearanceZ != 0 {
		cmds = append(cmds, gcode.NewCommand("G0", map[string]float64{"Z": clearanceZ}))
	}
	cmds = append(cmds, gcode.NewCommand(wcs, nil))
	return post.Object{Label: "Fixture " + wcs, Path: gcode.NewPath(cmds)}
}

// maxClearanceZ returns the highest positive clearance height among results.
func maxClearanceZ(results []OperationResult) float64 {
	var z float64
	for _, r := range results {
		if r.ClearanceZ > z {
			z = r.ClearanceZ
		}
	}
	return z
}

// buildSplitPrograms produces one posted namedProgram per split output unit.
func buildSplitPrograms(name string, results []OperationResult, fixtures []int, order, extra string) ([]namedProgram, error) {
	switch order {
	case "Operation":
		return unitsAcrossFixtures(name, perOperation(results), fixtures, extra)
	case "Tool":
		return unitsAcrossFixtures(name, groupResultsByTool(results), fixtures, extra)
	default: // Fixture
		return fixtureUnits(name, results, fixtures, extra)
	}
}

// fixtureUnits posts one unit per fixture, each the whole program at that fixture's offset.
func fixtureUnits(name string, results []OperationResult, fixtures []int, extra string) ([]namedProgram, error) {
	programs := make([]namedProgram, 0, len(fixtures))
	for _, fixture := range fixtures {
		g, err := post.Export(name, PostObjects(results), postArgsFor(fixture, extra))
		if err != nil {
			return nil, err
		}
		programs = append(programs, namedProgram{Suffix: fixtureSuffix(fixture), GCode: g})
	}
	return programs, nil
}

// unitsAcrossFixtures posts one single-program unit per group spanning all selected fixtures (#140).
func unitsAcrossFixtures(name string, groups []resultGroup, fixtures []int, extra string) ([]namedProgram, error) {
	programs := make([]namedProgram, 0, len(groups))
	for _, group := range groups {
		objs := groupsAcrossFixtures([]resultGroup{group}, fixtures)
		g, err := post.Export(name, objs, postArgsFor(fixtures[0], extra))
		if err != nil {
			return nil, err
		}
		programs = append(programs, namedProgram{Suffix: group.suffix, GCode: g})
	}
	return programs, nil
}

// resultGroup is a named subset of operation results (a contiguous tool run or a single operation).
type resultGroup struct {
	suffix  string
	results []OperationResult
}

// perOperation makes one group per operation with unique file-name suffixes (#140).
func perOperation(results []OperationResult) []resultGroup {
	groups := make([]resultGroup, len(results))
	seen := map[string]int{}
	for i, r := range results {
		suffix := uniqueSuffix(operationSuffix(i, r), seen)
		groups[i] = resultGroup{suffix: suffix, results: []OperationResult{r}}
	}
	return groups
}

// groupResultsByTool batches only CONTIGUOUS operations sharing the same tool number so machining
// dependency order is never violated (#140).
func groupResultsByTool(results []OperationResult) []resultGroup {
	var groups []resultGroup
	seen := map[string]int{}
	for _, r := range results {
		tn := r.Controller.ToolNumber
		if len(groups) > 0 && groups[len(groups)-1].results[0].Controller.ToolNumber == tn {
			groups[len(groups)-1].results = append(groups[len(groups)-1].results, r)
			continue
		}
		suffix := uniqueSuffix(fmt.Sprintf("T%d", tn), seen)
		groups = append(groups, resultGroup{suffix: suffix, results: []OperationResult{r}})
	}
	return groups
}

// uniqueSuffix appends _2, _3, ... when base has already been used.
func uniqueSuffix(base string, seen map[string]int) string {
	seen[base]++
	if seen[base] == 1 {
		return base
	}
	return fmt.Sprintf("%s_%d", base, seen[base])
}

// postArgsFor builds the post argument string for one fixture: user extra args come BEFORE the
// fixture's --work-offset so a stale user flag never overrides per-fixture WCS (#140).
func postArgsFor(fixture int, extra string) string {
	args := "--no-show-editor"
	if extra = strings.TrimSpace(extra); extra != "" {
		args += " " + extra
	}
	if fixture >= 2 && fixture <= 6 {
		args += " --work-offset=G5" + strconv.Itoa(3+fixture) // 2→G55 … 6→G59
	}
	return args
}

// checkedFixtures returns the selected work coordinate systems (1..6 → G54..G59), ascending.
func checkedFixtures(wcs map[int]bool) []int {
	var out []int
	for n := 1; n <= 6; n++ {
		if wcs[n] {
			out = append(out, n)
		}
	}
	return out
}

// fixtureSuffix names a fixture file: 1→G54 … 6→G59.
func fixtureSuffix(fixture int) string { return fmt.Sprintf("G5%d", 3+fixture) }

// operationSuffix names an operation file by its label, or its 1-based index.
func operationSuffix(i int, r OperationResult) string {
	if s := sanitizeSuffix(r.Label); s != "" {
		return s
	}
	return fmt.Sprintf("op%d", i+1)
}

// sanitizeSuffix keeps a label safe for a file name (alphanumerics and dashes; spaces → _).
func sanitizeSuffix(label string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(label) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-':
			b.WriteRune(r)
		case r == ' ' || r == '_':
			b.WriteByte('_')
		}
	}
	return b.String()
}

// splitUnits returns the units to save separately — only when split output is on and there is more
// than one (a single unit always saves as one file).
func splitUnits(split bool, programs []namedProgram) []namedProgram {
	if split && len(programs) > 1 {
		return programs
	}
	return nil
}

// setLastPrograms records the split output units for the next save (nil = save as one file).
func (e *Engine) setLastPrograms(programs []namedProgram) {
	e.mu.Lock()
	e.lastPrograms = programs
	e.mu.Unlock()
}

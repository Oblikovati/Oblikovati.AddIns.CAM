// SPDX-License-Identifier: GPL-2.0-only

// Package post renders a toolpath (gcode.Path) to machine G-code. Each post processor is a
// pure command-list → string transform with no host or kernel dependency. The first two posts
// — LinuxCNC and GRBL — are validated against exact-string oracle tests.
package post

import (
	"fmt"
	"strconv"
	"strings"

	"oblikovati.org/cam/bridge/gcode"
)

// parseScalarPostArgs reads the comment / inch / precision flags shared by the self-contained
// posts (Marlin, Heidenhain), starting from the given default precision. Inches force 4-decimal
// precision, matching the legacy posts. Posts with extra flags parse those on top of this.
func parseScalarPostArgs(argstring string, defaultPrecision int) (comments, inches bool, precision int) {
	comments, precision = true, defaultPrecision
	precisionSet := false
	for _, tok := range shlexSplit(argstring) {
		switch {
		case tok == "--no-comments":
			comments = false
		case tok == "--inches":
			inches = true
		case strings.HasPrefix(tok, "--precision="):
			if p, err := strconv.Atoi(strings.TrimPrefix(tok, "--precision=")); err == nil {
				precision = p
				precisionSet = true
			}
		}
	}
	if inches && !precisionSet {
		precision = 4
	}
	return comments, inches, precision
}

// sanitizeComment replaces nested parentheses inside comment text with square brackets so
// controllers (LinuxCNC, GRBL, Fanuc, Haas) never reject nested comments (#141).
func sanitizeComment(text string) string {
	r := strings.NewReplacer("(", "[", ")", "]")
	return r.Replace(text)
}

// sanitizeWrappedComment sanitizes the interior of a "(...)" comment token while keeping its
// outer parentheses intact.
func sanitizeWrappedComment(token string) string {
	inner := strings.TrimSuffix(strings.TrimPrefix(token, "("), ")")
	return "(" + sanitizeComment(inner) + ")"
}

// isModalCommand reports whether a command name belongs to modal Group 1 (motion/canned cycles)
// and may be suppressed on consecutive identical blocks under --modal (#141).
func isModalCommand(name string) bool {
	switch name {
	case "G0", "G00", "G1", "G01", "G2", "G02", "G3", "G03",
		"G81", "G82", "G83", "G73", "G84", "G74", "G85":
		return true
	default:
		return false
	}
}

// isAxisModalParam reports whether an address letter is a modal coordinate axis that may be
// suppressed when unchanged under --axis-modal (non-modal I/J/K/R/Q/P/L are never suppressed).
func isAxisModalParam(p string) bool {
	switch p {
	case "X", "Y", "Z", "A", "B", "C":
		return true
	default:
		return false
	}
}

// isCannedCycle reports whether a command name is a canned drilling/tapping/boring cycle.
func isCannedCycle(name string) bool {
	switch name {
	case "G81", "G82", "G83", "G73", "G84", "G74", "G85":
		return true
	default:
		return false
	}
}

// isWorkOffset reports whether a command name selects a work coordinate system (G54..G59).
func isWorkOffset(name string) bool {
	switch name {
	case "G54", "G55", "G56", "G57", "G58", "G59":
		return true
	default:
		return false
	}
}

// Export renders objects with the named post processor ("linuxcnc" | "grbl" | "fanuc" | "marlin"
// | "haas" | "heidenhain"), erroring on an unknown name (the message lists the supported posts).
func Export(name string, objects []Object, argstring string) (string, error) {
	switch name {
	case "linuxcnc", "":
		return ExportLinuxCNC(objects, argstring), nil
	case "grbl":
		return ExportGRBL(objects, argstring), nil
	case "fanuc":
		return ExportFanuc(objects, argstring), nil
	case "marlin":
		return ExportMarlin(objects, argstring), nil
	case "haas":
		return ExportHaas(objects, argstring), nil
	case "heidenhain":
		return ExportHeidenhain(objects, argstring), nil
	default:
		return "", fmt.Errorf("unknown post processor %q (supported: linuxcnc, grbl, fanuc, marlin, haas, heidenhain)", name)
	}
}

// Object is one postable item: a labelled toolpath. A post renders a sequence of Objects
// (operations), wrapping each in the controller-specific operation framing. It is the
// minimal "postable" item.
type Object struct {
	Label string
	Path  gcode.Path
}

// shlexSplit splits a command-argument string the way Python's shlex.split does for the
// subset the posts use: whitespace-separated tokens, with single or double quotes grouping
// a token and suppressing the whitespace inside. Quotes are removed; backslash escapes are
// left literal (the posts do their own `\n` un-escaping on preamble/postamble values).
func shlexSplit(s string) []string {
	var tokens []string
	var cur strings.Builder
	inToken := false
	quote := rune(0)
	flush := func() {
		if inToken {
			tokens = append(tokens, cur.String())
			cur.Reset()
			inToken = false
		}
	}
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
			inToken = true
		case r == ' ' || r == '\t' || r == '\n':
			flush()
		default:
			cur.WriteRune(r)
			inToken = true
		}
	}
	flush()
	return tokens
}

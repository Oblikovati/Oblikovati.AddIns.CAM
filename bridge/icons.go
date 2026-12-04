// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"embed"
	"io/fs"
	"path"
	"strings"
)

// iconFS bundles the Pure SVG 1.1 Dual-Theme CAM glyphs (32x32 large ribbon masters and
// 16x16 small/flyout/tree masters). Each shape binds .f-* / .s-* semantic classes alongside
// Flagship Dark Mode hex fallbacks so the host recolors them across Dark, Light, and High-Contrast.
//
//go:embed icons/*.svg
var iconFS embed.FS

// iconSVG returns the inline SVG markup for a CAM glyph key (without the .svg suffix),
// or "" when no such asset is bundled.
//
//	svg := iconSVG("cmd-cam-pocket-32")
func iconSVG(key string) string {
	b, err := iconFS.ReadFile("icons/" + key + ".svg")
	if err != nil {
		return ""
	}
	return string(b)
}

// bundledIconKeys returns every embedded SVG asset key (without directory or .svg suffix).
//
//	keys := bundledIconKeys()
func bundledIconKeys() []string {
	entries, err := fs.ReadDir(iconFS, "icons")
	if err != nil {
		return nil
	}
	keys := make([]string, 0, len(entries))
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".svg") {
			keys = append(keys, strings.TrimSuffix(path.Base(entry.Name()), ".svg"))
		}
	}
	return keys
}

// SPDX-License-Identifier: GPL-2.0-only

package bridge

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type camManifestCheck struct {
	ID        string `json:"id"`
	APICompat string `json:"apiCompat"`
	UITier    string `json:"uiTier"`
	IconSVG   string `json:"iconSvg"`
}

// TestManifestDeclaresWorkbenchAndIdentity verifies manifest.json preserves com.oblikovati.cam
// while declaring Tier 4 workbench metadata for v0.168.
func TestManifestDeclaresWorkbenchAndIdentity(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest.json: %v", err)
	}
	var m camManifestCheck
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("parse manifest.json: %v", err)
	}
	if m.ID != "com.oblikovati.cam" {
		t.Fatalf("manifest id = %q, MUST remain com.oblikovati.cam", m.ID)
	}
	if m.UITier != "workbench" || m.APICompat != "0.168" || m.IconSVG != "icon.svg" {
		t.Errorf("manifest = %+v, want uiTier=workbench apiCompat=0.168 iconSvg=icon.svg", m)
	}
}

// TestZeroLegacyNeonGreenInRepo verifies no legacy neon-green hex color remains anywhere in the repository.
func TestZeroLegacyNeonGreenInRepo(t *testing.T) {
	legacyHex := "#00" + "ff00"
	err := filepath.WalkDir("..", func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "vendor-src" || name == "build" || name == "dist" {
				return filepath.SkipDir
			}
			return nil
		}
		return checkFileExcludesHex(t, path, legacyHex)
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
}

func checkFileExcludesHex(t *testing.T, path, forbidden string) error {
	t.Helper()
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".svg" && ext != ".go" && ext != ".json" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if strings.Contains(strings.ToLower(string(raw)), forbidden) {
		t.Errorf("%s still contains forbidden legacy color %s", path, forbidden)
	}
	return nil
}

// TestAllApprovedIconsArePureSVG11DualTheme validates icon.svg, all 26 embedded bridge/icons/*.svg,
// and inline tree icons against the Pure SVG 1.1 Dual-Theme contract.
func TestAllApprovedIconsArePureSVG11DualTheme(t *testing.T) {
	rootSVG, err := os.ReadFile(filepath.Join("..", "icon.svg"))
	if err != nil {
		t.Fatalf("read ../icon.svg: %v", err)
	}
	assertPureSVG11DualTheme(t, "icon.svg", string(rootSVG))

	keys := bundledIconKeys()
	if len(keys) != 26 {
		t.Fatalf("bundled icon count = %d, want 26 approved icons", len(keys))
	}
	for _, key := range keys {
		assertPureSVG11DualTheme(t, key+".svg", iconSVG(key))
	}
	assertPureSVG11DualTheme(t, "nodeIconModel", nodeIconModel)
	assertPureSVG11DualTheme(t, "nodeIconStock", nodeIconStock)
}

var forbiddenSVGTags = map[string]bool{
	"style": true, "defs": true, "linearGradient": true, "radialGradient": true,
	"filter": true, "mask": true, "clipPath": true, "pattern": true,
	"image": true, "foreignObject": true, "script": true, "animate": true, "text": true,
}

func assertPureSVG11DualTheme(t *testing.T, name, svg string) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewBufferString(svg))
	hasTitle, hasDesc, hasThemeClass, hasHexFallback := false, false, false, false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("%s invalid XML: %v", name, err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		inspectSVGElement(t, name, start, &hasTitle, &hasDesc, &hasThemeClass, &hasHexFallback)
	}
	if !hasTitle || !hasDesc || !hasThemeClass || !hasHexFallback {
		t.Errorf("%s missing dual-theme/a11y metadata: title=%v desc=%v class=%v hex=%v", name, hasTitle, hasDesc, hasThemeClass, hasHexFallback)
	}
}

func inspectSVGElement(t *testing.T, name string, el xml.StartElement, hasTitle, hasDesc, hasClass, hasHex *bool) {
	t.Helper()
	if forbiddenSVGTags[el.Name.Local] {
		t.Errorf("%s contains forbidden SVG tag <%s>", name, el.Name.Local)
	}
	if el.Name.Local == "title" {
		*hasTitle = true
	}
	if el.Name.Local == "desc" {
		*hasDesc = true
	}
	for _, attr := range el.Attr {
		if attr.Name.Local == "class" && (strings.Contains(attr.Value, "f-") || strings.Contains(attr.Value, "s-")) {
			*hasClass = true
		}
		if (attr.Name.Local == "fill" || attr.Name.Local == "stroke") && strings.HasPrefix(attr.Value, "#") && len(attr.Value) == 7 {
			*hasHex = true
		}
	}
}

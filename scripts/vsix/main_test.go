package main

import (
	"archive/zip"
	"encoding/xml"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const extDir = "../../editors/vscode"

type parsedManifest struct {
	Metadata struct {
		Identity struct {
			ID             string `xml:"Id,attr"`
			Version        string `xml:"Version,attr"`
			Publisher      string `xml:"Publisher,attr"`
			TargetPlatform string `xml:"TargetPlatform,attr"`
		}
		DisplayName string
		Tags        string
		Icon        string
		Properties  struct {
			Property []struct {
				ID    string `xml:"Id,attr"`
				Value string `xml:"Value,attr"`
			}
		}
	}
	Assets struct {
		Asset []struct {
			Type string `xml:"Type,attr"`
			Path string `xml:"Path,attr"`
		}
	}
}

// The extension as it is in the repository passes the Marketplace's checks,
// and its manifest carries the listing: icon, links, platform, changelog.
func TestTheExtensionsManifest(t *testing.T) {
	m, err := loadManifest(extDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := check(m, extDir); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"extension/package.json":    "",
		"extension/README.md":       "",
		"extension/CHANGELOG.md":    "",
		"extension/LICENSE.txt":     "",
		"extension/" + m.Icon:       "",
		"extension/bin/zaxis":       "",
		"extension/media/picker.js": "",
	}
	raw := vsixManifest(m, "linux-x64", files)
	var p parsedManifest
	if err := xml.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("not valid XML: %v\n%s", err, raw)
	}
	id := p.Metadata.Identity
	if id.ID != m.Name || id.Publisher != m.Publisher || id.Version != m.Version || id.TargetPlatform != "linux-x64" {
		t.Errorf("identity = %+v", id)
	}
	if p.Metadata.DisplayName != m.DisplayName {
		t.Errorf("display name = %q", p.Metadata.DisplayName)
	}
	if p.Metadata.Icon != "extension/media/icon.png" {
		t.Errorf("icon = %q", p.Metadata.Icon)
	}
	if !strings.Contains(","+p.Metadata.Tags+",", ",keybindings,") {
		t.Errorf("tags %q lack keybindings, which vsce adds for contributed keys", p.Metadata.Tags)
	}
	props := map[string]string{}
	for _, pr := range p.Metadata.Properties.Property {
		props[pr.ID] = pr.Value
	}
	for id, want := range map[string]string{
		"Microsoft.VisualStudio.Code.ExecutesCode":        "true",
		"Microsoft.VisualStudio.Services.Links.GitHub":    "https://github.com/4kaws/z-axis.git",
		"Microsoft.VisualStudio.Services.Links.Support":   "https://github.com/4kaws/z-axis/issues",
		"Microsoft.VisualStudio.Services.Branding.Theme":  "dark",
		"Microsoft.VisualStudio.Services.Content.Pricing": "Free",
		"Microsoft.VisualStudio.Code.Engine":              m.Engines["vscode"],
	} {
		if props[id] != want {
			t.Errorf("%s = %q, want %q", id, props[id], want)
		}
	}
	assets := map[string]string{}
	for _, a := range p.Assets.Asset {
		assets[a.Type] = a.Path
	}
	for typ, want := range map[string]string{
		"Microsoft.VisualStudio.Code.Manifest":              "extension/package.json",
		"Microsoft.VisualStudio.Services.Content.Details":   "extension/README.md",
		"Microsoft.VisualStudio.Services.Content.Changelog": "extension/CHANGELOG.md",
		"Microsoft.VisualStudio.Services.Content.License":   "extension/LICENSE.txt",
		"Microsoft.VisualStudio.Services.Icons.Default":     "extension/media/icon.png",
	} {
		if assets[typ] != want {
			t.Errorf("asset %s = %q, want %q", typ, assets[typ], want)
		}
	}
}

func TestCheckRefusesWhatTheMarketplaceWould(t *testing.T) {
	good, err := loadManifest(extDir)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*manifest){
		"a display name as publisher": func(m *manifest) { m.Publisher = "Andrei Necula" },
		"an uppercase name":           func(m *manifest) { m.Name = "ZAxis" },
		"a pre-release version":       func(m *manifest) { m.Version = "0.2.0-beta" },
		"any VS Code":                 func(m *manifest) { m.Engines = map[string]string{"vscode": "*"} },
		"no icon":                     func(m *manifest) { m.Icon = "" },
		"an SVG icon":                 func(m *manifest) { m.Icon = "media/icon.svg" },
		"a missing icon":              func(m *manifest) { m.Icon = "media/nope.png" },
	} {
		m := good // each change replaces a field, so good stays as it is
		change(&m)
		if err := check(m, extDir); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	// A publisher ID may have capitals (vsce allows them).
	m := good
	m.Publisher = "JunesData"
	if err := check(m, extDir); err != nil {
		t.Errorf("capitals in the publisher ID: %v", err)
	}
}

// Open VSX refuses a package whose zip entries have any extra field, and the
// Marketplace keeps the entries' times, so: no extra fields, the right time.
func TestPackageHasNoExtraFields(t *testing.T) {
	m, err := loadManifest(extDir)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "test.vsix")
	files := map[string]string{
		"extension/package.json":   filepath.Join(extDir, "package.json"),
		"extension/media/icon.png": filepath.Join(extDir, "media", "icon.png"),
	}
	before := time.Now().Add(-2 * time.Second)
	if err := write(file, m, "win32-x64", files); err != nil {
		t.Fatal(err)
	}
	r, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if len(r.File) != 4 {
		t.Errorf("%d entries, want 4", len(r.File))
	}
	for _, f := range r.File {
		if len(f.Extra) != 0 {
			t.Errorf("%s has %d bytes of extra fields", f.Name, len(f.Extra))
		}
		// Read back, a time with no zone is UTC; it was written as local time.
		got := f.Modified
		local := time.Date(got.Year(), got.Month(), got.Day(), got.Hour(), got.Minute(), got.Second(), 0, time.Local)
		if local.Before(before.Truncate(2*time.Second)) || local.After(time.Now()) {
			t.Errorf("%s: time %v, want about now", f.Name, local)
		}
	}
}

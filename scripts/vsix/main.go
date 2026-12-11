// Command vsix packages the VS Code extension, with zaxis built in, as a
// .vsix file you can install in VS Code (Extensions view → … → Install from
// VSIX…, or `code --install-extension`). It needs only Go: no npm, no vsce.
//
//	go run ./scripts/vsix                      # for this computer
//	go run ./scripts/vsix -target linux-x64    # for another one
//	go run ./scripts/vsix -target all          # one file per platform
//
// Each .vsix holds the zaxis program for one platform, so it says which in
// its manifest, as the VS Code Marketplace expects.
package main

import (
	"archive/zip"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
)

// targets maps VS Code's platform names to Go's.
var targets = map[string][2]string{
	"win32-x64":    {"windows", "amd64"},
	"win32-arm64":  {"windows", "arm64"},
	"linux-x64":    {"linux", "amd64"},
	"linux-arm64":  {"linux", "arm64"},
	"alpine-x64":   {"linux", "amd64"},
	"alpine-arm64": {"linux", "arm64"},
	"darwin-x64":   {"darwin", "amd64"},
	"darwin-arm64": {"darwin", "arm64"},
}

// The extension's files that go in the package; tests and editor settings
// don't.
var include = []string{"package.json", "extension.js", "lib", "media", "README.md", "CHANGELOG.md"}

// manifest is what the package needs from package.json.
type manifest struct {
	Name          string          `json:"name"`
	DisplayName   string          `json:"displayName"`
	Description   string          `json:"description"`
	Version       string          `json:"version"`
	Publisher     string          `json:"publisher"`
	Main          string          `json:"main"`
	Icon          string          `json:"icon"`
	Pricing       string          `json:"pricing"`
	Homepage      string          `json:"homepage"`
	Repository    json.RawMessage `json:"repository"`
	Bugs          json.RawMessage `json:"bugs"`
	GalleryBanner struct {
		Color string `json:"color"`
		Theme string `json:"theme"`
	} `json:"galleryBanner"`
	Engines     map[string]string          `json:"engines"`
	Categories  []string                   `json:"categories"`
	Keywords    []string                   `json:"keywords"`
	Contributes map[string]json.RawMessage `json:"contributes"`
}

func loadManifest(extDir string) (manifest, error) {
	var m manifest
	raw, err := os.ReadFile(filepath.Join(extDir, "package.json"))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("package.json: %w", err)
	}
	return m, nil
}

var (
	publisherPattern = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9-]*$`) // vsce's rule
	namePattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	versionPattern   = regexp.MustCompile(`^\d+\.\d+\.\d+$`)
)

// check catches what the Marketplace would refuse, before anything is built.
func check(m manifest, extDir string) error {
	switch {
	case !publisherPattern.MatchString(m.Publisher):
		return fmt.Errorf("publisher %q must be the publisher's ID (letters, digits and -), not its display name", m.Publisher)
	case !namePattern.MatchString(m.Name):
		return fmt.Errorf("name %q must be lowercase letters, digits and -", m.Name)
	case !versionPattern.MatchString(m.Version):
		return fmt.Errorf("version %q must be MAJOR.MINOR.PATCH; the Marketplace takes no pre-release versions", m.Version)
	case m.Engines["vscode"] == "" || m.Engines["vscode"] == "*":
		return fmt.Errorf("engines.vscode must name the oldest VS Code it runs on")
	case m.Icon == "":
		return fmt.Errorf("an icon is needed: a PNG of at least 128x128")
	}
	if !strings.EqualFold(path.Ext(m.Icon), ".png") {
		return fmt.Errorf("icon %s must be a PNG (the Marketplace refuses SVG)", m.Icon)
	}
	f, err := os.Open(filepath.Join(extDir, filepath.FromSlash(m.Icon)))
	if err != nil {
		return fmt.Errorf("icon: %w", err)
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		return fmt.Errorf("icon %s: %w", m.Icon, err)
	}
	if cfg.Width < 128 || cfg.Height < 128 {
		return fmt.Errorf("icon %s is %dx%d; it must be at least 128x128", m.Icon, cfg.Width, cfg.Height)
	}
	return nil
}

// urlOf reads package.json's repository or bugs field, a string or {"url": ...}.
func urlOf(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var o struct {
		URL string `json:"url"`
	}
	json.Unmarshal(raw, &o)
	return o.URL
}

func main() {
	target := flag.String("target", "", "platform: win32-x64, linux-arm64, darwin-arm64... or all (default: this computer)")
	out := flag.String("out", "dist", "folder for the .vsix files")
	root := flag.String("root", ".", "the Z-Axis repository")
	flag.Parse()

	names := []string{*target}
	switch *target {
	case "":
		names = []string{current()}
	case "all":
		names = names[:0]
		for t := range targets {
			names = append(names, t)
		}
		sort.Strings(names)
	}
	for _, t := range names {
		file, err := build(*root, t, *out)
		if err != nil {
			fmt.Fprintf(os.Stderr, "vsix: %s: %v\n", t, err)
			os.Exit(1)
		}
		fmt.Println(file)
	}
}

func current() string {
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	osName := map[string]string{"windows": "win32", "linux": "linux", "darwin": "darwin"}[runtime.GOOS]
	return osName + "-" + arch
}

func build(root, target, outDir string) (string, error) {
	goos, ok := targets[target]
	if !ok {
		return "", fmt.Errorf("unknown target; use one of %s", strings.Join(keys(), ", "))
	}
	extDir := filepath.Join(root, "editors", "vscode")
	m, err := loadManifest(extDir)
	if err != nil {
		return "", err
	}
	if err := check(m, extDir); err != nil {
		return "", fmt.Errorf("package.json: %w", err)
	}

	// Build zaxis for the target platform.
	tmp, err := os.MkdirTemp("", "zaxis-vsix-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	exe := "zaxis"
	if goos[0] == "windows" {
		exe = "zaxis.exe"
	}
	bin := filepath.Join(tmp, exe)
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", bin, "./cmd/zaxis")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOOS="+goos[0], "GOARCH="+goos[1], "CGO_ENABLED=0")
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("building zaxis: %w", err)
	}

	// Collect the files: path in the package → path on disk.
	files := map[string]string{"extension/bin/" + exe: bin}
	for _, name := range include {
		if _, err := os.Stat(filepath.Join(extDir, name)); os.IsNotExist(err) {
			continue // optional, like CHANGELOG.md
		}
		err := filepath.Walk(filepath.Join(extDir, name), func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return err
			}
			rel, _ := filepath.Rel(extDir, p)
			files["extension/"+filepath.ToSlash(rel)] = p
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	files["extension/LICENSE.txt"] = filepath.Join(root, "LICENSE")

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	file := filepath.Join(outDir, fmt.Sprintf("%s-%s-%s.vsix", m.Name, m.Version, target))
	return file, write(file, m, target, files)
}

func write(file string, m manifest, target string, files map[string]string) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	z := zip.NewWriter(f)
	date, clock := msDosTime(time.Now())
	add := func(name string, mode os.FileMode, r io.Reader) error {
		// The time goes in the zip's own date fields. FileHeader.Modified would
		// add an "extended timestamp" extra field to every entry, and Open VSX
		// refuses a package with any extra field.
		h := &zip.FileHeader{Name: name, Method: zip.Deflate, ModifiedDate: date, ModifiedTime: clock}
		h.SetMode(mode)
		w, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, r)
		return err
	}

	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	if err := add("extension.vsixmanifest", 0o644, strings.NewReader(vsixManifest(m, target, files))); err != nil {
		return err
	}
	if err := add("[Content_Types].xml", 0o644, strings.NewReader(contentTypes(names))); err != nil {
		return err
	}
	for _, n := range names {
		src, err := os.Open(files[n])
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if strings.HasPrefix(n, "extension/bin/") {
			mode = 0o755 // zaxis must stay runnable on Linux and macOS
		}
		err = add(n, mode, src)
		src.Close()
		if err != nil {
			return err
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	return f.Close()
}

// msDosTime is t in the zip format's date and time fields (MS-DOS format:
// local time, to two seconds).
func msDosTime(t time.Time) (date, clock uint16) {
	date = uint16(t.Day() + int(t.Month())<<5 + (t.Year()-1980)<<9)
	clock = uint16(t.Second()/2 + t.Minute()<<5 + t.Hour()<<11)
	return date, clock
}

func esc(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// vsixManifest writes extension.vsixmanifest the way vsce, VS Code's own
// packaging tool, does: the Marketplace reads the listing from it (name,
// icon, links, tags, platform). files are the package's files.
func vsixManifest(m manifest, target string, files map[string]string) string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	prop := func(id, value string) {
		line(`      <Property Id="%s" Value="%s"/>`, id, esc(value))
	}
	has := func(name string) bool { _, ok := files[name]; return ok }

	// Tags: the keywords, plus the ones vsce derives from what the
	// extension contributes.
	var tags []string
	seen := map[string]bool{}
	for _, t := range m.Keywords {
		if !seen[t] {
			seen[t] = true
			tags = append(tags, t)
		}
	}
	for _, ct := range [][2]string{{"keybindings", "keybindings"}, {"snippets", "snippet"}} {
		if _, ok := m.Contributes[ct[0]]; ok && !seen[ct[1]] {
			tag := ct[1]
			seen[tag] = true
			tags = append(tags, tag)
		}
	}
	pricing := m.Pricing
	if pricing == "" {
		pricing = "Free"
	}
	repo, bugs := urlOf(m.Repository), urlOf(m.Bugs)
	icon := "extension/" + path.Clean(m.Icon)

	line(`<?xml version="1.0" encoding="utf-8"?>`)
	line(`<PackageManifest Version="2.0.0" xmlns="http://schemas.microsoft.com/developer/vsx-schema/2011" xmlns:d="http://schemas.microsoft.com/developer/vsx-schema-design/2011">`)
	line(`  <Metadata>`)
	line(`    <Identity Language="en-US" Id="%s" Version="%s" Publisher="%s" TargetPlatform="%s"/>`, esc(m.Name), esc(m.Version), esc(m.Publisher), esc(target))
	line(`    <DisplayName>%s</DisplayName>`, esc(m.DisplayName))
	line(`    <Description xml:space="preserve">%s</Description>`, esc(m.Description))
	line(`    <Tags>%s</Tags>`, esc(strings.Join(tags, ",")))
	line(`    <Categories>%s</Categories>`, esc(strings.Join(m.Categories, ",")))
	line(`    <GalleryFlags>Public</GalleryFlags>`)
	line(`    <Properties>`)
	prop("Microsoft.VisualStudio.Code.Engine", m.Engines["vscode"])
	prop("Microsoft.VisualStudio.Code.ExtensionDependencies", "")
	prop("Microsoft.VisualStudio.Code.ExtensionPack", "")
	prop("Microsoft.VisualStudio.Code.ExtensionKind", "workspace")
	prop("Microsoft.VisualStudio.Code.LocalizedLanguages", "")
	prop("Microsoft.VisualStudio.Code.EnabledApiProposals", "")
	if m.Main != "" {
		prop("Microsoft.VisualStudio.Code.ExecutesCode", "true")
	}
	if repo != "" {
		prop("Microsoft.VisualStudio.Services.Links.Source", repo)
		prop("Microsoft.VisualStudio.Services.Links.Getstarted", repo)
		if strings.Contains(repo, "github.com") {
			prop("Microsoft.VisualStudio.Services.Links.GitHub", repo)
		} else {
			prop("Microsoft.VisualStudio.Services.Links.Repository", repo)
		}
	}
	if bugs != "" {
		prop("Microsoft.VisualStudio.Services.Links.Support", bugs)
	}
	if m.Homepage != "" {
		prop("Microsoft.VisualStudio.Services.Links.Learn", m.Homepage)
	}
	if m.GalleryBanner.Color != "" {
		prop("Microsoft.VisualStudio.Services.Branding.Color", m.GalleryBanner.Color)
	}
	if m.GalleryBanner.Theme != "" {
		prop("Microsoft.VisualStudio.Services.Branding.Theme", m.GalleryBanner.Theme)
	}
	prop("Microsoft.VisualStudio.Services.GitHubFlavoredMarkdown", "true")
	prop("Microsoft.VisualStudio.Services.Content.Pricing", pricing)
	line(`    </Properties>`)
	line(`    <License>extension/LICENSE.txt</License>`)
	if has(icon) {
		line(`    <Icon>%s</Icon>`, esc(icon))
	}
	line(`  </Metadata>`)
	line(`  <Installation>`)
	line(`    <InstallationTarget Id="Microsoft.VisualStudio.Code"/>`)
	line(`  </Installation>`)
	line(`  <Dependencies/>`)
	line(`  <Assets>`)
	asset := func(typ, name string) {
		line(`    <Asset Type="%s" Path="%s" Addressable="true"/>`, typ, esc(name))
	}
	asset("Microsoft.VisualStudio.Code.Manifest", "extension/package.json")
	asset("Microsoft.VisualStudio.Services.Content.Details", "extension/README.md")
	if has("extension/CHANGELOG.md") {
		asset("Microsoft.VisualStudio.Services.Content.Changelog", "extension/CHANGELOG.md")
	}
	asset("Microsoft.VisualStudio.Services.Content.License", "extension/LICENSE.txt")
	if has(icon) {
		asset("Microsoft.VisualStudio.Services.Icons.Default", icon)
	}
	line(`  </Assets>`)
	line(`</PackageManifest>`)
	return b.String()
}

func contentTypes(names []string) string {
	types := map[string]string{
		".json": "application/json", ".js": "application/javascript", ".css": "text/css",
		".md": "text/markdown", ".txt": "text/plain", ".exe": "application/octet-stream", ".png": "image/png",
		".vsixmanifest": "text/xml", ".xml": "text/xml",
	}
	seen := map[string]bool{".vsixmanifest": true}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n" + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` + "\n")
	b.WriteString(`  <Default Extension=".vsixmanifest" ContentType="text/xml"/>` + "\n")
	for _, n := range names {
		ext := strings.ToLower(path.Ext(n))
		if ext == "" {
			fmt.Fprintf(&b, `  <Override PartName="/%s" ContentType="application/octet-stream"/>`+"\n", esc(n))
			continue
		}
		if seen[ext] {
			continue
		}
		seen[ext] = true
		t := types[ext]
		if t == "" {
			t = "application/octet-stream"
		}
		fmt.Fprintf(&b, `  <Default Extension="%s" ContentType="%s"/>`+"\n", esc(ext), t)
	}
	b.WriteString("</Types>\n")
	return b.String()
}

func keys() []string {
	var k []string
	for t := range targets {
		k = append(k, t)
	}
	sort.Strings(k)
	return k
}

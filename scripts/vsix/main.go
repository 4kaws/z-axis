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
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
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
var include = []string{"package.json", "extension.js", "lib", "media", "README.md"}

type manifest struct {
	Name        string            `json:"name"`
	DisplayName string            `json:"displayName"`
	Description string            `json:"description"`
	Version     string            `json:"version"`
	Publisher   string            `json:"publisher"`
	Engines     map[string]string `json:"engines"`
	Categories  []string          `json:"categories"`
	Keywords    []string          `json:"keywords"`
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
	raw, err := os.ReadFile(filepath.Join(extDir, "package.json"))
	if err != nil {
		return "", err
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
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
	add := func(name string, mode os.FileMode, r io.Reader) error {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()}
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
	if err := add("extension.vsixmanifest", 0o644, strings.NewReader(vsixManifest(m, target))); err != nil {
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

func esc(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func vsixManifest(m manifest, target string) string {
	return `<?xml version="1.0" encoding="utf-8"?>
<PackageManifest Version="2.0.0" xmlns="http://schemas.microsoft.com/developer/vsx-schema/2011" xmlns:d="http://schemas.microsoft.com/developer/vsx-schema-design/2011">
  <Metadata>
    <Identity Language="en-US" Id="` + esc(m.Name) + `" Version="` + esc(m.Version) + `" Publisher="` + esc(m.Publisher) + `" TargetPlatform="` + esc(target) + `"/>
    <DisplayName>` + esc(m.DisplayName) + `</DisplayName>
    <Description xml:space="preserve">` + esc(m.Description) + `</Description>
    <Tags>` + esc(strings.Join(m.Keywords, ",")) + `</Tags>
    <Categories>` + esc(strings.Join(m.Categories, ",")) + `</Categories>
    <GalleryFlags>Public</GalleryFlags>
    <Properties>
      <Property Id="Microsoft.VisualStudio.Code.Engine" Value="` + esc(m.Engines["vscode"]) + `"/>
      <Property Id="Microsoft.VisualStudio.Code.ExtensionDependencies" Value=""/>
      <Property Id="Microsoft.VisualStudio.Code.ExtensionPack" Value=""/>
      <Property Id="Microsoft.VisualStudio.Code.ExtensionKind" Value="workspace"/>
      <Property Id="Microsoft.VisualStudio.Code.LocalizedLanguages" Value=""/>
      <Property Id="Microsoft.VisualStudio.Services.GitHubFlavoredMarkdown" Value="true"/>
      <Property Id="Microsoft.VisualStudio.Services.Content.Pricing" Value="Free"/>
    </Properties>
    <License>extension/LICENSE.txt</License>
  </Metadata>
  <Installation>
    <InstallationTarget Id="Microsoft.VisualStudio.Code"/>
  </Installation>
  <Dependencies/>
  <Assets>
    <Asset Type="Microsoft.VisualStudio.Code.Manifest" Path="extension/package.json" Addressable="true"/>
    <Asset Type="Microsoft.VisualStudio.Services.Content.Details" Path="extension/README.md" Addressable="true"/>
    <Asset Type="Microsoft.VisualStudio.Services.Content.License" Path="extension/LICENSE.txt" Addressable="true"/>
  </Assets>
</PackageManifest>
`
}

func contentTypes(names []string) string {
	types := map[string]string{
		".json": "application/json", ".js": "application/javascript", ".css": "text/css",
		".md": "text/markdown", ".txt": "text/plain", ".exe": "application/octet-stream",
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

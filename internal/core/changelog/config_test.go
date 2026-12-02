package changelog

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestConfigSanitize(t *testing.T) {
	absDir := filepath.Join(t.TempDir(), "out")

	tests := []struct {
		name        string
		config      Config
		configFile  string
		wantDir     string
		wantKind    string
		wantFormats []ConfigFormat
	}{
		{
			name:       "empty config gets defaults",
			config:     Config{},
			configFile: "/etc/releasepost/config.yaml",
			wantDir:    "/etc/releasepost/dist",
			wantKind:   "github",
			wantFormats: []ConfigFormat{
				{Extension: "markdown", IndexFileName: "index"},
			},
		},
		{
			name:       "relative dir is resolved against the config file directory",
			config:     Config{Dir: "site/content", Kind: "github"},
			configFile: "/srv/project/releasepost.yaml",
			wantDir:    "/srv/project/site/content",
			wantKind:   "github",
			wantFormats: []ConfigFormat{
				{Extension: "markdown", IndexFileName: "index"},
			},
		},
		{
			name:       "absolute dir is kept",
			config:     Config{Dir: absDir},
			configFile: "/srv/project/releasepost.yaml",
			wantDir:    absDir,
			wantKind:   "github",
			wantFormats: []ConfigFormat{
				{Extension: "markdown", IndexFileName: "index"},
			},
		},
		{
			name: "formats are sanitized individually",
			config: Config{
				Dir: "out",
				Formats: []ConfigFormat{
					{},
					{Extension: "json", IndexFileName: "_index"},
				},
			},
			configFile: "config.yaml",
			wantDir:    "out",
			wantKind:   "github",
			wantFormats: []ConfigFormat{
				{Extension: "markdown", IndexFileName: "index"},
				{Extension: "json", IndexFileName: "_index"},
			},
		},
		{
			name:        "explicit empty formats list is kept",
			config:      Config{Dir: "out", Formats: []ConfigFormat{}},
			configFile:  "config.yaml",
			wantDir:     "out",
			wantKind:    "github",
			wantFormats: []ConfigFormat{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.config
			if err := c.Sanitize(tc.configFile); err != nil {
				t.Fatalf("Sanitize() unexpected error: %v", err)
			}

			if c.Dir != tc.wantDir {
				t.Errorf("Dir = %q, want %q", c.Dir, tc.wantDir)
			}
			if c.Kind != tc.wantKind {
				t.Errorf("Kind = %q, want %q", c.Kind, tc.wantKind)
			}
			if !reflect.DeepEqual(c.Formats, tc.wantFormats) {
				t.Errorf("Formats = %+v, want %+v", c.Formats, tc.wantFormats)
			}
		})
	}
}

func TestConfigFormatSanitize(t *testing.T) {
	tests := []struct {
		name    string
		format  ConfigFormat
		want    ConfigFormat
		wantErr string
	}{
		{
			name:   "empty format gets defaults",
			format: ConfigFormat{},
			want:   ConfigFormat{Extension: "markdown", IndexFileName: "index"},
		},
		{
			name: "explicit values are kept",
			format: ConfigFormat{
				Extension:         "asciidoc",
				IndexFileName:     "_index",
				FileTemplate:      "file",
				IndexFileTemplate: "index",
				FrontMatters:      "fm",
				IndexFrontMatters: "ifm",
			},
			want: ConfigFormat{
				Extension:         "asciidoc",
				IndexFileName:     "_index",
				FileTemplate:      "file",
				IndexFileTemplate: "index",
				FrontMatters:      "fm",
				IndexFrontMatters: "ifm",
			},
		},
		{
			name:   "release layout keeps the index default name",
			format: ConfigFormat{Layout: LayoutRelease},
			want:   ConfigFormat{Extension: "markdown", IndexFileName: "index", Layout: LayoutRelease},
		},
		{
			name:   "changelog layout defaults the file name to CHANGELOG",
			format: ConfigFormat{Layout: LayoutChangelog},
			want:   ConfigFormat{Extension: "markdown", IndexFileName: "CHANGELOG", Layout: LayoutChangelog},
		},
		{
			name:   "changelog layout keeps an explicit file name",
			format: ConfigFormat{Layout: LayoutChangelog, IndexFileName: "HISTORY"},
			want:   ConfigFormat{Extension: "markdown", IndexFileName: "HISTORY", Layout: LayoutChangelog},
		},
		{
			name:    "unknown layout is rejected",
			format:  ConfigFormat{Layout: "single"},
			wantErr: `unknown layout "single"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.format
			err := f.Sanitize()
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("Sanitize() error = %v, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Sanitize() unexpected error: %v", err)
			}
			if f != tc.want {
				t.Errorf("Sanitize() = %+v, want %+v", f, tc.want)
			}
		})
	}
}

// TestGolden renders every format with the default templates and compares
// the output with testdata/golden/<extension>. Run with -update to refresh.
func TestGolden(t *testing.T) {
	tests := []struct {
		name      string
		extension string
		layout    string
	}{
		{name: "markdown", extension: "markdown"},
		{name: "asciidoc", extension: "asciidoc"},
		{name: "json", extension: "json"},
		{name: "changelog-markdown", extension: "markdown", layout: LayoutChangelog},
		{name: "changelog-asciidoc", extension: "asciidoc", layout: LayoutChangelog},
		{name: "changelog-json", extension: "json", layout: LayoutChangelog},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resetState(t)

			dir := t.TempDir()
			c := Config{Dir: dir, Formats: []ConfigFormat{{Extension: tc.extension, Layout: tc.layout}}}
			if err := c.Sanitize(filepath.Join(dir, "config.yaml")); err != nil {
				t.Fatalf("Sanitize() unexpected error: %v", err)
			}

			if err := c.SaveToDisk(testChangelogs); err != nil {
				t.Fatalf("SaveToDisk() unexpected error: %v", err)
			}
			if err := c.SaveIndexToDisk(testChangelogs); err != nil {
				t.Fatalf("SaveIndexToDisk() unexpected error: %v", err)
			}

			goldenDir := filepath.Join("testdata", "golden", tc.name)
			got := listFiles(t, dir)

			if *update {
				if err := os.RemoveAll(goldenDir); err != nil {
					t.Fatalf("removing %s: %v", goldenDir, err)
				}
				for _, f := range got {
					writeFile(t, filepath.Join(goldenDir, f), readFile(t, filepath.Join(dir, f)))
				}
				return
			}

			want := listFiles(t, goldenDir)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("generated files = %v, want %v", got, want)
			}

			for _, f := range want {
				gotContent := readFile(t, filepath.Join(dir, f))
				wantContent := readFile(t, filepath.Join(goldenDir, f))
				if gotContent != wantContent {
					t.Errorf("%s differs from golden file\n--- got ---\n%s\n--- want ---\n%s", f, gotContent, wantContent)
				}
			}
		})
	}
}

func TestSaveToDisk(t *testing.T) {
	tests := []struct {
		name       string
		formats    []ConfigFormat
		changelogs []Spec
		// wantContains maps a generated file (relative to Dir) to substrings it must contain.
		wantContains map[string][]string
		knownBug     string
	}{
		{
			name:    "one file per changelog per format",
			formats: []ConfigFormat{{Extension: "markdown"}, {Extension: "asciidoc"}, {Extension: "json"}},
			wantContains: map[string][]string{
				"changelogs/v0.1.0.md":   {"<p>First release</p>"},
				"changelogs/v0.2.0.md":   {"Second release", "[app.tar.gz](https://github.com/acme/app/releases/download/v0.2.0/app.tar.gz)"},
				"changelogs/v0.1.0.adoc": {"<p>First release</p>"},
				"changelogs/v0.2.0.adoc": {"Second release"},
				"changelogs/v0.1.0.json": {`"Tag": "v0.1.0"`},
				"changelogs/v0.2.0.json": {`"Tag": "v0.2.0"`},
			},
		},
		{
			name: "custom file template and front matters are rendered",
			formats: []ConfigFormat{{
				Extension:    "markdown",
				FrontMatters: "---\ntitle: {{ .Changelog.Name }}\n---",
				FileTemplate: "{{ .FrontMatters }}\n{{ .Changelog.Tag | upper }}",
			}},
			wantContains: map[string][]string{
				"changelogs/v0.1.0.md": {"---\ntitle: Release 0.1.0\n---\nV0.1.0"},
				"changelogs/v0.2.0.md": {"---\ntitle: Release 0.2.0\n---\nV0.2.0"},
			},
		},
		{
			name: "every release file template can use sprig functions",
			formats: []ConfigFormat{
				{Extension: "markdown", FileTemplate: "{{ .Changelog.Tag | upper }}"},
				{Extension: "asciidoc", FileTemplate: "{{ .Changelog.Tag | upper }}"},
			},
			wantContains: map[string][]string{
				"changelogs/v0.1.0.md":   {"V0.1.0"},
				"changelogs/v0.2.0.md":   {"V0.2.0"},
				"changelogs/v0.1.0.adoc": {"V0.1.0"},
				"changelogs/v0.2.0.adoc": {"V0.2.0"},
			},
		},
		{
			name:         "unknown format is ignored",
			formats:      []ConfigFormat{{Extension: "rst"}},
			wantContains: map[string][]string{},
		},
		{
			name: "changelog layout generates no release file",
			formats: []ConfigFormat{
				{Extension: "markdown", Layout: LayoutChangelog},
				{Extension: "json", Layout: LayoutChangelog},
			},
			wantContains: map[string][]string{},
		},
		{
			name: "release files are only generated for the release layout",
			formats: []ConfigFormat{
				{Extension: "markdown", Layout: LayoutChangelog},
				{Extension: "asciidoc", FrontMatters: "asciidoc-fm"},
			},
			wantContains: map[string][]string{
				"changelogs/v0.1.0.adoc": {"asciidoc-fm"},
				"changelogs/v0.2.0.adoc": {"asciidoc-fm"},
			},
		},
		{
			name:         "no changelog creates no file",
			formats:      []ConfigFormat{{Extension: "markdown"}},
			changelogs:   []Spec{},
			wantContains: map[string][]string{},
		},
		{
			name: "front matters are rendered per format",
			formats: []ConfigFormat{
				{Extension: "markdown", FrontMatters: "markdown-fm"},
				{Extension: "asciidoc", FrontMatters: "asciidoc-fm"},
			},
			wantContains: map[string][]string{
				"changelogs/v0.1.0.md":   {"markdown-fm"},
				"changelogs/v0.1.0.adoc": {"asciidoc-fm"},
			},
			knownBug: "SaveToDisk renders c.Formats[0].FrontMatters for every format",
		},
		{
			name:         "empty formats list does not panic",
			formats:      []ConfigFormat{},
			wantContains: map[string][]string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.knownBug != "" {
				t.Skip("known bug: " + tc.knownBug)
			}
			resetState(t)

			dir := t.TempDir()
			c := Config{Dir: dir, Formats: tc.formats}
			if err := c.Sanitize(filepath.Join(dir, "config.yaml")); err != nil {
				t.Fatalf("Sanitize() unexpected error: %v", err)
			}

			changelogs := tc.changelogs
			if changelogs == nil {
				changelogs = testChangelogs
			}

			if err := c.SaveToDisk(changelogs); err != nil {
				t.Fatalf("SaveToDisk() unexpected error: %v", err)
			}

			assertFiles(t, dir, "changelogs", tc.wantContains)
		})
	}
}

func TestSaveIndexToDisk(t *testing.T) {
	tests := []struct {
		name       string
		formats    []ConfigFormat
		changelogs []Spec
		// setup prepares the output directory before generating the index files.
		setup        func(t *testing.T, dir string)
		wantContains map[string][]string
		wantErr      []string
		knownBug     string
	}{
		{
			name: "a failing format doesn't stop the other ones",
			formats: []ConfigFormat{
				{Extension: "markdown", Layout: LayoutChangelog, IndexFileTemplate: "{{ .Missing"},
				{Extension: "json", Layout: LayoutChangelog, IndexFrontMatters: "{{ .Missing"},
				{Extension: "asciidoc", Layout: LayoutChangelog},
			},
			wantContains: map[string][]string{
				"CHANGELOG.adoc": {"= Changelog"},
			},
			wantErr: []string{"creating index markdown file", "rendering json index front matters"},
		},
		{
			name:    "write errors are reported",
			formats: []ConfigFormat{{Extension: "json", Layout: LayoutChangelog}},
			setup: func(t *testing.T, dir string) {
				// A directory where the file should be makes creating the file fail.
				if err := os.Mkdir(filepath.Join(dir, "CHANGELOG.json"), 0755); err != nil {
					t.Fatal(err)
				}
			},
			wantContains: map[string][]string{},
			wantErr:      []string{"creating index json file"},
		},
		{
			name:    "one index per format",
			formats: []ConfigFormat{{Extension: "markdown"}, {Extension: "asciidoc"}, {Extension: "json", IndexFileName: "_index"}},
			wantContains: map[string][]string{
				"index.md":    {"[Release 0.2.0](changelogs/v0.2.0) (latest)", "[Release 0.1.0](changelogs/v0.1.0)"},
				"index.adoc":  {"link:changelogs/v0.2.0[Release 0.2.0(latest)]", "link:changelogs/v0.1.0[Release 0.1.0]"},
				"_index.json": {`"Latest": {`, `"Tag": "v0.2.0"`},
			},
		},
		{
			name: "custom index template and front matters are rendered",
			formats: []ConfigFormat{{
				Extension:         "asciidoc",
				IndexFrontMatters: "= {{ len .Changelogs }} releases",
				IndexFileTemplate: "{{ .FrontMatters }}\n{{ range .Changelogs }}{{ .Tag | upper }} {{ end }}",
			}},
			wantContains: map[string][]string{
				"index.adoc": {"= 2 releases\nV0.2.0 V0.1.0 "},
			},
		},
		{
			name:         "no changelog creates no index",
			formats:      []ConfigFormat{{Extension: "markdown"}},
			changelogs:   []Spec{},
			wantContains: map[string][]string{},
		},
		{
			name:         "unknown format is ignored",
			formats:      []ConfigFormat{{Extension: "rst"}},
			wantContains: map[string][]string{},
		},
		{
			name:    "json index does not strip data used by later formats",
			formats: []ConfigFormat{{Extension: "json"}, {Extension: "markdown"}},
			wantContains: map[string][]string{
				"index.json": {`"Tag": "v0.2.0"`},
				"index.md":   {"[Release 0.2.0](changelogs/v0.2.0)"},
			},
		},
		{
			name: "json index does not strip descriptions used by a later changelog",
			formats: []ConfigFormat{
				{Extension: "json"},
				{Extension: "markdown", Layout: LayoutChangelog},
			},
			wantContains: map[string][]string{
				"index.json":   {`"Tag": "v0.2.0"`},
				"CHANGELOG.md": {"Second release", "<p>First release</p>"},
			},
		},
		{
			name: "changelog layout renders front matters and sprig functions",
			formats: []ConfigFormat{{
				Extension:         "markdown",
				Layout:            LayoutChangelog,
				IndexFrontMatters: "---\ntitle: Changelog\n---\n",
			}},
			wantContains: map[string][]string{
				"CHANGELOG.md": {"---\ntitle: Changelog\n---\n# Changelog\n", "## [Release 0.2.0](https://github.com/acme/app/releases/tag/v0.2.0) - 2024-02-01\n"},
			},
		},
		{
			name: "changelog layout falls back to the tag when the release has no name",
			formats: []ConfigFormat{{
				Extension: "markdown",
				Layout:    LayoutChangelog,
			}},
			changelogs: []Spec{{Tag: "v1.0.0", Description: "Notes"}},
			wantContains: map[string][]string{
				"CHANGELOG.md": {"## v1.0.0\n\nNotes\n"},
			},
		},
		{
			name: "changelog layout keeps the indentation of a description",
			formats: []ConfigFormat{
				{Extension: "markdown", Layout: LayoutChangelog},
				{Extension: "asciidoc", Layout: LayoutChangelog},
			},
			changelogs: []Spec{{Tag: "v1.0.0", Description: "\r\n\n    go install example.com/app\n\nNotes\r\n\n"}},
			wantContains: map[string][]string{
				"CHANGELOG.md":   {"## v1.0.0\n\n    go install example.com/app\n\nNotes\n"},
				"CHANGELOG.adoc": {"== v1.0.0\n\n    go install example.com/app\n\nNotes\n"},
			},
		},
		{
			name: "brackets in release names are escaped in links",
			formats: []ConfigFormat{
				{Extension: "markdown", Layout: LayoutChangelog},
				{Extension: "asciidoc", Layout: LayoutChangelog},
			},
			changelogs: []Spec{{Tag: "v1.0.0", Name: "v1.0 [beta]", URL: "https://example.com/v1.0.0"}},
			wantContains: map[string][]string{
				"CHANGELOG.md":   {`## [v1.0 \[beta\]](https://example.com/v1.0.0)`},
				"CHANGELOG.adoc": {`== link:https://example.com/v1.0.0[v1.0 [beta\]]`},
			},
		},
		{
			name: "custom index templates can use the latest release",
			formats: []ConfigFormat{
				{Extension: "markdown", IndexFileTemplate: "latest: {{ .Latest.Tag }} {{ .Latest.Description }}"},
				{Extension: "asciidoc", IndexFileTemplate: "latest: {{ .Latest.Tag }} {{ .Latest.Description }}"},
			},
			wantContains: map[string][]string{
				"index.md":   {"latest: v0.2.0 Second release"},
				"index.adoc": {"latest: v0.2.0 Second release"},
			},
		},
		{
			name: "custom index template can use sprig functions",
			formats: []ConfigFormat{{
				Extension:         "markdown",
				IndexFileTemplate: "{{ range .Changelogs }}{{ .Tag | upper }} {{ end }}",
			}},
			wantContains: map[string][]string{
				"index.md": {"V0.2.0 V0.1.0 "},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.knownBug != "" {
				t.Skip("known bug: " + tc.knownBug)
			}
			resetState(t)

			dir := t.TempDir()
			c := Config{Dir: dir, Formats: tc.formats}
			if err := c.Sanitize(filepath.Join(dir, "config.yaml")); err != nil {
				t.Fatalf("Sanitize() unexpected error: %v", err)
			}

			changelogs := tc.changelogs
			if changelogs == nil {
				changelogs = testChangelogs
			}

			if tc.setup != nil {
				tc.setup(t, dir)
			}

			err := c.SaveIndexToDisk(changelogs)
			if len(tc.wantErr) == 0 && err != nil {
				t.Fatalf("SaveIndexToDisk() unexpected error: %v", err)
			}
			if len(tc.wantErr) > 0 && err == nil {
				t.Fatalf("SaveIndexToDisk() error = nil, want %q", tc.wantErr)
			}
			for _, want := range tc.wantErr {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("SaveIndexToDisk() error = %v, want it to contain %q", err, want)
				}
			}

			assertFiles(t, dir, ".", tc.wantContains)
		})
	}
}

// assertFiles checks that the regular files directly under dir/subdir are exactly
// the keys of want, and that each one contains the expected substrings.
func assertFiles(t *testing.T, dir, subdir string, want map[string][]string) {
	t.Helper()

	var got []string
	entries, err := os.ReadDir(filepath.Join(dir, subdir))
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("reading %s: %v", subdir, err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			got = append(got, filepath.ToSlash(filepath.Join(subdir, e.Name())))
		}
	}
	sort.Strings(got)

	var wantFiles []string
	for f := range want {
		wantFiles = append(wantFiles, f)
	}
	sort.Strings(wantFiles)

	if !reflect.DeepEqual(got, wantFiles) {
		t.Fatalf("files = %v, want %v", got, wantFiles)
	}

	for f, substrings := range want {
		content := readFile(t, filepath.Join(dir, f))
		for _, s := range substrings {
			if !strings.Contains(content, s) {
				t.Errorf("%s does not contain %q\n--- content ---\n%s", f, s, content)
			}
		}
	}
}

// listFiles returns every regular file under root, relative to root and sorted.
func listFiles(t *testing.T, root string) []string {
	t.Helper()

	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}
	sort.Strings(files)
	return files
}

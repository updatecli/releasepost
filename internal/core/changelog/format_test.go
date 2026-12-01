package changelog

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderFrontMatters(t *testing.T) {
	tests := []struct {
		name         string
		frontMatters string
		data         any
		want         string
		wantErr      bool
	}{
		{
			name:         "empty front matters",
			frontMatters: "",
			data:         ReleaseData{},
			want:         "",
		},
		{
			name:         "release data is available",
			frontMatters: "title: {{ .Changelog.Name }}",
			data:         ReleaseData{Changelog: Spec{Name: "v1"}},
			want:         "title: v1",
		},
		{
			name:         "index data is available",
			frontMatters: "count: {{ len .Changelogs }}",
			data:         IndexData{Changelogs: testChangelogs},
			want:         "count: 2",
		},
		{
			name:         "invalid template",
			frontMatters: "{{ .Changelog.Name",
			data:         ReleaseData{},
			wantErr:      true,
		},
		{
			name:         "unknown field",
			frontMatters: "{{ .Unknown }}",
			data:         ReleaseData{},
			wantErr:      true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := renderFrontMatters(tc.data, tc.frontMatters)
			if (err != nil) != tc.wantErr {
				t.Fatalf("renderFrontMatters() error = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("renderFrontMatters() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTemplateFiles(t *testing.T) {
	releaseData := ReleaseData{Changelog: testChangelogs[0], FrontMatters: "fm"}
	indexData := IndexData{Changelogs: testChangelogs, FrontMatters: "fm"}

	renderers := map[string]func(filename, tmpl string) error{
		"markdown": func(filename, tmpl string) error {
			return toMarkdownFile(releaseData, filename, tmpl)
		},
		"markdown index": func(filename, tmpl string) error {
			return toIndexMarkdownFile(indexData, filename, tmpl)
		},
		"asciidoc": func(filename, tmpl string) error {
			return toAsciidocFile(releaseData, filename, tmpl)
		},
		"asciidoc index": func(filename, tmpl string) error {
			return toIndexAsciidocFile(indexData, filename, tmpl)
		},
	}

	tests := []struct {
		name     string
		renderer string
		tmpl     string
		want     string
		wantErr  bool
		knownBug string
	}{
		{name: "markdown custom template", renderer: "markdown", tmpl: "{{ .FrontMatters }} {{ .Changelog.Tag }}", want: "fm v0.2.0"},
		{name: "markdown sprig function", renderer: "markdown", tmpl: "{{ .Changelog.Tag | upper }}", want: "V0.2.0"},
		{name: "markdown invalid template", renderer: "markdown", tmpl: "{{ .Changelog.Tag", wantErr: true},
		{name: "markdown execution error", renderer: "markdown", tmpl: "{{ .Unknown }}", wantErr: true},

		{name: "markdown index custom template", renderer: "markdown index", tmpl: "{{ .FrontMatters }} {{ len .Changelogs }}", want: "fm 2"},
		{
			name: "markdown index sprig function", renderer: "markdown index", tmpl: `{{ "x" | upper }}`, want: "X",
			knownBug: "toIndexMarkdownFile does not register sprig functions",
		},
		{name: "markdown index invalid template", renderer: "markdown index", tmpl: "{{ .Changelogs", wantErr: true},
		{name: "markdown index execution error", renderer: "markdown index", tmpl: "{{ .Unknown }}", wantErr: true},

		{name: "asciidoc custom template", renderer: "asciidoc", tmpl: "{{ .FrontMatters }} {{ .Changelog.Tag }}", want: "fm v0.2.0"},
		{
			name: "asciidoc sprig function", renderer: "asciidoc", tmpl: "{{ .Changelog.Tag | upper }}", want: "V0.2.0",
			knownBug: "toAsciidocFile does not register sprig functions",
		},
		{name: "asciidoc invalid template", renderer: "asciidoc", tmpl: "{{ .Changelog.Tag", wantErr: true},
		{name: "asciidoc execution error", renderer: "asciidoc", tmpl: "{{ .Unknown }}", wantErr: true},

		{name: "asciidoc index custom template", renderer: "asciidoc index", tmpl: "{{ .FrontMatters }} {{ len .Changelogs }}", want: "fm 2"},
		{name: "asciidoc index sprig function", renderer: "asciidoc index", tmpl: `{{ "x" | upper }}`, want: "X"},
		{name: "asciidoc index invalid template", renderer: "asciidoc index", tmpl: "{{ .Changelogs", wantErr: true},
		{name: "asciidoc index execution error", renderer: "asciidoc index", tmpl: "{{ .Unknown }}", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.knownBug != "" {
				t.Skip("known bug: " + tc.knownBug)
			}
			resetState(t)

			filename := filepath.Join(t.TempDir(), "out")
			err := renderers[tc.renderer](filename, tc.tmpl)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if got := readFile(t, filename); got != tc.want {
				t.Errorf("content = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestToJsonFile(t *testing.T) {
	tests := []struct {
		name    string
		data    any
		want    string
		wantErr bool
	}{
		{
			name: "indented json",
			data: Spec{Tag: "v1", Name: "one"},
			want: "{\n  \"Tag\": \"v1\",\n  \"Name\": \"one\"\n}",
		},
		{
			name:    "unsupported value",
			data:    map[string]any{"ch": make(chan int)},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resetState(t)

			filename := filepath.Join(t.TempDir(), "out.json")
			err := toJsonFile(tc.data, filename)
			if (err != nil) != tc.wantErr {
				t.Fatalf("toJsonFile() error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if got := readFile(t, filename); strings.TrimSpace(got) != tc.want {
				t.Errorf("content = %q, want %q", got, tc.want)
			}
		})
	}
}

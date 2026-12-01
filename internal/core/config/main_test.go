package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		content *string
		wantErr string
		// check validates the loaded configuration; dir is the config file directory.
		check func(t *testing.T, c Config, dir string)
	}{
		{
			name:    "missing file",
			wantErr: "opening releasepost configuration file",
		},
		{
			name:    "invalid yaml",
			content: ptr("changelogs: ["),
			wantErr: "parsing Updatecli compose file",
		},
		{
			name: "invalid format layout",
			content: ptr(`changelogs:
  - name: app
    formats:
      - layout: single
`),
			wantErr: `unknown layout "single"`,
		},
		{
			name:    "empty file",
			content: ptr(""),
			check: func(t *testing.T, c Config, _ string) {
				if len(c.Changelogs) != 0 {
					t.Errorf("len(Changelogs) = %d, want 0", len(c.Changelogs))
				}
			},
		},
		{
			name: "changelogs are loaded and sanitized",
			content: ptr(`changelogs:
  - name: app
    kind: github
    dir: site/app
    formats:
      - extension: json
        indexfilename: _index
    spec:
      owner: acme
      repository: app
  - name: defaults
`),
			check: func(t *testing.T, c Config, dir string) {
				if len(c.Changelogs) != 2 {
					t.Fatalf("len(Changelogs) = %d, want 2", len(c.Changelogs))
				}

				app := c.Changelogs[0]
				if app.Name != "app" || app.Kind != "github" {
					t.Errorf("Name, Kind = %q, %q, want %q, %q", app.Name, app.Kind, "app", "github")
				}
				if want := filepath.Join(dir, "site/app"); app.Dir != want {
					t.Errorf("Dir = %q, want %q", app.Dir, want)
				}
				if len(app.Formats) != 1 || app.Formats[0].Extension != "json" || app.Formats[0].IndexFileName != "_index" {
					t.Errorf("Formats = %+v, want one json format with index _index", app.Formats)
				}
				spec, ok := app.Spec.(map[string]any)
				if !ok || spec["owner"] != "acme" || spec["repository"] != "app" {
					t.Errorf("Spec = %#v, want owner acme and repository app", app.Spec)
				}

				defaults := c.Changelogs[1]
				if defaults.Kind != "github" {
					t.Errorf("default Kind = %q, want %q", defaults.Kind, "github")
				}
				if want := filepath.Join(dir, "dist"); defaults.Dir != want {
					t.Errorf("default Dir = %q, want %q", defaults.Dir, want)
				}
				if len(defaults.Formats) != 1 || defaults.Formats[0].Extension != "markdown" {
					t.Errorf("default Formats = %+v, want one markdown format", defaults.Formats)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			ConfigFile = filepath.Join(dir, "releasepost.yaml")
			t.Cleanup(func() { ConfigFile = "" })

			if tc.content != nil {
				if err := os.WriteFile(ConfigFile, []byte(*tc.content), 0600); err != nil {
					t.Fatalf("writing config: %v", err)
				}
			}

			c := Config{}
			err := c.Load()
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("Load() error = %v, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() unexpected error: %v", err)
			}
			tc.check(t, c, dir)
		})
	}
}

func ptr(s string) *string {
	return &s
}

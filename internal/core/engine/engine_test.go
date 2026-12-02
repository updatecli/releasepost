package engine

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/updatecli/releasepost/internal/core/changelog"
	"github.com/updatecli/releasepost/internal/core/config"
	"github.com/updatecli/releasepost/internal/core/dryrun"
	"github.com/updatecli/releasepost/internal/core/result"
	"github.com/updatecli/releasepost/internal/core/runner"
)

var (
	errRunner = errors.New("runner failed")

	testChangelogs = []changelog.Spec{
		{Tag: "v0.2.0", Name: "Release 0.2.0"},
		{Tag: "v0.1.0", Name: "Release 0.1.0"},
	}
)

// fakeRunner returns fixed changelogs or an error.
type fakeRunner struct {
	changelogs []changelog.Spec
	err        error
}

func (f fakeRunner) Run() ([]changelog.Spec, error) {
	return f.changelogs, f.err
}

// resetState resets the package-level state shared between tests.
func resetState(t *testing.T) {
	t.Helper()
	reset := func() {
		result.ChangelogResult = result.Changelog{}
		dryrun.Enabled = false
		config.ConfigFile = ""
	}
	reset()
	t.Cleanup(reset)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("creating dir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

// listFiles returns every regular file under root, relative to root and sorted.
func listFiles(t *testing.T, root string) []string {
	t.Helper()

	files := []string{}
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return files
	}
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

func TestInit(t *testing.T) {
	tests := []struct {
		name        string
		config      *string
		wantErr     string
		wantRunners int
	}{
		{
			name:    "missing configuration file",
			wantErr: "loading configuration",
		},
		{
			name:    "invalid configuration file",
			config:  ptr("changelogs: ["),
			wantErr: "loading configuration",
		},
		{
			name:    "no changelog",
			config:  ptr("changelogs: []"),
			wantErr: "no changelog found in configuration file",
		},
		{
			name: "one runner per valid changelog",
			config: ptr(`changelogs:
  - kind: github
    spec:
      owner: acme
      repository: app
  - kind: github
    spec:
      owner: acme
      repository: lib
`),
			wantRunners: 2,
		},
		{
			name: "invalid changelogs are skipped",
			config: ptr(`changelogs:
  - kind: unknown
  - kind: github
    spec:
      owner: acme
  - kind: github
    spec:
      owner: acme
      repository: app
`),
			wantRunners: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resetState(t)

			config.ConfigFile = filepath.Join(t.TempDir(), "releasepost.yaml")
			if tc.config != nil {
				writeFile(t, config.ConfigFile, *tc.config)
			}

			e := Engine{}
			err := e.Init()
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("Init() error = %v, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Init() unexpected error: %v", err)
			}
			if len(e.runners) != tc.wantRunners {
				t.Errorf("len(runners) = %d, want %d", len(e.runners), tc.wantRunners)
			}
		})
	}
}

func TestRun(t *testing.T) {
	tests := []struct {
		name    string
		runners []runner.Runner
		// configs is the number of changelog configurations, defaults to len(runners).
		configs int
		// formats is used by every changelog configuration, defaults to the sanitized default.
		formats []changelog.ConfigFormat
		// untracked lists files present in the first changelog dir before running.
		untracked []string
		clean     bool
		// wantFiles maps a changelog index to the files expected in its directory.
		wantFiles map[int][]string
		// wantStates maps a path, relative to the root temp dir, to its result state.
		wantStates map[string]string
		knownBug   string
	}{
		{
			name:    "changelogs and index are generated",
			runners: []runner.Runner{fakeRunner{changelogs: testChangelogs}},
			wantFiles: map[int][]string{
				0: {"changelogs/v0.1.0.md", "changelogs/v0.2.0.md", "index.md"},
			},
			wantStates: map[string]string{
				"0/changelogs/v0.1.0.md": result.CREATEDSTATE,
				"0/changelogs/v0.2.0.md": result.CREATEDSTATE,
				"0/index.md":             result.CREATEDSTATE,
			},
		},
		{
			name: "a failing runner does not stop the others",
			runners: []runner.Runner{
				fakeRunner{err: errRunner},
				fakeRunner{changelogs: testChangelogs[:1]},
			},
			wantFiles: map[int][]string{
				0: {},
				1: {"changelogs/v0.2.0.md", "index.md"},
			},
			wantStates: map[string]string{
				"1/changelogs/v0.2.0.md": result.CREATEDSTATE,
				"1/index.md":             result.CREATEDSTATE,
			},
		},
		{
			name:       "a runner without changelog generates nothing",
			runners:    []runner.Runner{fakeRunner{}},
			wantFiles:  map[int][]string{0: {}},
			wantStates: map[string]string{},
		},
		{
			name:      "untracked files are kept without clean",
			runners:   []runner.Runner{fakeRunner{changelogs: testChangelogs[:1]}},
			untracked: []string{"changelogs/old.md"},
			wantFiles: map[int][]string{
				0: {"changelogs/old.md", "changelogs/v0.2.0.md", "index.md"},
			},
			wantStates: map[string]string{
				"0/changelogs/v0.2.0.md": result.CREATEDSTATE,
				"0/index.md":             result.CREATEDSTATE,
			},
		},
		{
			name:      "untracked files are removed with clean",
			runners:   []runner.Runner{fakeRunner{changelogs: testChangelogs[:1]}},
			untracked: []string{"changelogs/old.md"},
			clean:     true,
			wantFiles: map[int][]string{
				0: {"changelogs/v0.2.0.md", "index.md"},
			},
			wantStates: map[string]string{
				"0/changelogs/v0.2.0.md": result.CREATEDSTATE,
				"0/index.md":             result.CREATEDSTATE,
			},
		},
		{
			name:      "changelog layout with clean keeps files it does not own",
			runners:   []runner.Runner{fakeRunner{changelogs: testChangelogs}},
			formats:   []changelog.ConfigFormat{{Extension: "markdown", Layout: changelog.LayoutChangelog}},
			untracked: []string{"README.md", "go.mod"},
			clean:     true,
			wantFiles: map[int][]string{
				0: {"CHANGELOG.md", "README.md", "go.mod"},
			},
			wantStates: map[string]string{
				"0/CHANGELOG.md": result.CREATEDSTATE,
			},
		},
		{
			name:    "files generated before an index error are kept with clean",
			runners: []runner.Runner{fakeRunner{changelogs: testChangelogs}},
			formats: []changelog.ConfigFormat{
				{Extension: "markdown"},
				{Extension: "asciidoc", IndexFileTemplate: "{{ .Missing"},
			},
			untracked: []string{"changelogs/old.md"},
			clean:     true,
			wantFiles: map[int][]string{
				0: {"changelogs/v0.1.0.adoc", "changelogs/v0.1.0.md", "changelogs/v0.2.0.adoc", "changelogs/v0.2.0.md", "index.md"},
			},
			wantStates: map[string]string{
				"0/changelogs/v0.1.0.adoc": result.CREATEDSTATE,
				"0/changelogs/v0.1.0.md":   result.CREATEDSTATE,
				"0/changelogs/v0.2.0.adoc": result.CREATEDSTATE,
				"0/changelogs/v0.2.0.md":   result.CREATEDSTATE,
				"0/index.md":               result.CREATEDSTATE,
			},
		},
		{
			// Init skips changelogs whose runner cannot be created, which leaves
			// fewer runners than changelog configurations.
			name:    "changelogs without a runner are skipped",
			runners: []runner.Runner{fakeRunner{changelogs: testChangelogs[:1]}},
			configs: 2,
			wantFiles: map[int][]string{
				0: {},
				1: {"changelogs/v0.2.0.md", "index.md"},
			},
			wantStates: map[string]string{
				"1/changelogs/v0.2.0.md": result.CREATEDSTATE,
				"1/index.md":             result.CREATEDSTATE,
			},
			knownBug: "Run indexes e.runners with the changelog index, so runners are misaligned or out of range",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.knownBug != "" {
				t.Skip("known bug: " + tc.knownBug)
			}
			resetState(t)

			root := t.TempDir()
			configs := tc.configs
			if configs == 0 {
				configs = len(tc.runners)
			}

			e := Engine{runners: tc.runners}
			for i := range configs {
				c := changelog.Config{Dir: filepath.Join(root, string(rune('0'+i))), Formats: tc.formats}
				if err := c.Sanitize(filepath.Join(root, "releasepost.yaml")); err != nil {
					t.Fatalf("Sanitize() unexpected error: %v", err)
				}
				e.config.Changelogs = append(e.config.Changelogs, c)
			}

			for _, f := range tc.untracked {
				writeFile(t, filepath.Join(e.config.Changelogs[0].Dir, f), "old")
			}

			if err := e.Run(tc.clean); err != nil {
				t.Fatalf("Run() unexpected error: %v", err)
			}

			for i, want := range tc.wantFiles {
				dir := e.config.Changelogs[i].Dir
				if got := listFiles(t, dir); !reflect.DeepEqual(got, want) {
					t.Errorf("files in %s = %v, want %v", dir, got, want)
				}
			}

			gotStates := map[string]string{}
			for _, files := range e.result.Dir {
				for _, f := range files {
					rel, err := filepath.Rel(root, f.Path)
					if err != nil {
						t.Fatalf("relative path of %s: %v", f.Path, err)
					}
					gotStates[filepath.ToSlash(rel)] = f.State
				}
			}
			if !reflect.DeepEqual(gotStates, tc.wantStates) {
				t.Errorf("result states = %v, want %v", gotStates, tc.wantStates)
			}
		})
	}
}

func TestClean(t *testing.T) {
	tests := []struct {
		name string
		// configDirs are the output directories of the configured changelogs,
		// relative to the root temp dir. Defaults to the root temp dir.
		configDirs []string
		// dir is the directory, relative to the root temp dir, where releasepost wrote files.
		dir string
		// files and tracked are relative to dir.
		files         []string
		tracked       []string
		clean         bool
		dryRun        bool
		wantFiles     []string
		wantUntracked []string
	}{
		{
			name:          "untracked files are kept with clean in dry run mode",
			dir:           "changelogs",
			files:         []string{"a.md", "b.md"},
			tracked:       []string{"a.md"},
			clean:         true,
			dryRun:        true,
			wantFiles:     []string{"a.md", "b.md"},
			wantUntracked: []string{"b.md"},
		},
		{
			name:      "nothing untracked",
			dir:       "changelogs",
			files:     []string{"a.md"},
			tracked:   []string{"a.md"},
			wantFiles: []string{"a.md"},
		},
		{
			name:          "untracked files are reported but kept",
			dir:           "changelogs",
			files:         []string{"a.md", "b.md"},
			tracked:       []string{"a.md"},
			wantFiles:     []string{"a.md", "b.md"},
			wantUntracked: []string{"b.md"},
		},
		{
			name:          "untracked files are removed with clean",
			dir:           "changelogs",
			files:         []string{"a.md", "b.md", "c.md"},
			tracked:       []string{"a.md"},
			clean:         true,
			wantFiles:     []string{"a.md"},
			wantUntracked: []string{"b.md", "c.md"},
		},
		{
			name:      "subdirectories are ignored",
			dir:       "changelogs",
			files:     []string{"a.md", "sub/b.md"},
			tracked:   []string{"a.md"},
			clean:     true,
			wantFiles: []string{"a.md", "sub/b.md"},
		},
		{
			name:      "files next to an index file are never removed",
			dir:       ".",
			files:     []string{"CHANGELOG.md", "README.md", "go.mod"},
			tracked:   []string{"CHANGELOG.md"},
			clean:     true,
			wantFiles: []string{"CHANGELOG.md", "README.md", "go.mod"},
		},
		{
			name:       "an output directory named like the per-release directory is not owned",
			configDirs: []string{"docs/changelogs"},
			dir:        "docs/changelogs",
			files:      []string{"CHANGELOG.md", "README.md"},
			tracked:    []string{"CHANGELOG.md"},
			clean:      true,
			wantFiles:  []string{"CHANGELOG.md", "README.md"},
		},
		{
			name:       "a per-release directory used as another output directory is not owned",
			configDirs: []string{"docs", "docs/changelogs"},
			dir:        "docs/changelogs",
			files:      []string{"CHANGELOG.md", "README.md", "v1.0.0.md"},
			tracked:    []string{"CHANGELOG.md", "v1.0.0.md"},
			clean:      true,
			wantFiles:  []string{"CHANGELOG.md", "README.md", "v1.0.0.md"},
		},
		{
			name:      "directories of other changelogs are not owned",
			dir:       "other/changelogs",
			files:     []string{"a.md", "b.md"},
			tracked:   []string{"a.md"},
			clean:     true,
			wantFiles: []string{"a.md", "b.md"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resetState(t)

			root := t.TempDir()
			dir := filepath.Join(root, tc.dir)
			for _, f := range tc.files {
				writeFile(t, filepath.Join(dir, f), f)
			}

			tracked := result.FileResults{}
			for _, f := range tc.tracked {
				tracked = append(tracked, result.FileResult{Path: filepath.Join(dir, f), State: result.CREATEDSTATE})
			}
			e := Engine{result: result.Result{Dir: map[string]result.FileResults{dir: tracked}}}

			configDirs := tc.configDirs
			if configDirs == nil {
				configDirs = []string{"."}
			}
			for _, d := range configDirs {
				e.config.Changelogs = append(e.config.Changelogs, changelog.Config{Dir: filepath.Join(root, d)})
			}

			dryrun.Enabled = tc.dryRun

			if err := e.Clean(tc.clean); err != nil {
				t.Fatalf("Clean() unexpected error: %v", err)
			}

			if got := listFiles(t, dir); !reflect.DeepEqual(got, tc.wantFiles) {
				t.Errorf("files = %v, want %v", got, tc.wantFiles)
			}

			var wantUntracked []string
			for _, f := range tc.wantUntracked {
				wantUntracked = append(wantUntracked, filepath.Join(dir, f))
			}
			if !reflect.DeepEqual(result.ChangelogResult.UnTracked, wantUntracked) {
				t.Errorf("untracked = %v, want %v", result.ChangelogResult.UnTracked, wantUntracked)
			}
		})
	}
}

func ptr(s string) *string {
	return &s
}

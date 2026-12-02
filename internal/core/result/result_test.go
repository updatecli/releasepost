package result

import (
	"reflect"
	"testing"
)

func TestExitCode(t *testing.T) {
	tests := []struct {
		name             string
		changelog        Changelog
		detailedExitCode bool
		want             int
	}{
		{
			name:      "detailed exit code disabled",
			changelog: Changelog{Created: []string{"a"}},
			want:      0,
		},
		{
			name:             "no change",
			changelog:        Changelog{UnModified: []string{"a"}, UnTracked: []string{"b"}},
			detailedExitCode: true,
			want:             0,
		},
		{
			name:             "created file",
			changelog:        Changelog{Created: []string{"a"}},
			detailedExitCode: true,
			want:             2,
		},
		{
			name:             "modified file",
			changelog:        Changelog{Modified: []string{"a"}},
			detailedExitCode: true,
			want:             2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.changelog.ExitCode(tc.detailedExitCode); got != tc.want {
				t.Errorf("ExitCode() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestUpdateResult(t *testing.T) {
	tests := []struct {
		name      string
		changelog Changelog
		result    Result
		want      Result
	}{
		{
			name:      "empty changelog leaves a nil map untouched",
			changelog: Changelog{},
			result:    Result{},
			want:      Result{},
		},
		{
			name: "files are grouped by directory",
			changelog: Changelog{
				Created:    []string{"dist/index.md"},
				Modified:   []string{"dist/changelogs/v1.md"},
				UnModified: []string{"dist/changelogs/v2.md"},
			},
			result: Result{},
			want: Result{Dir: map[string]FileResults{
				"dist": {{Path: "dist/index.md", State: CREATEDSTATE}},
				"dist/changelogs": {
					{Path: "dist/changelogs/v1.md", State: MODIFIEDSTATE},
					{Path: "dist/changelogs/v2.md", State: UNMODIFIEDSTATE},
				},
			}},
		},
		{
			name: "a file keeps its first state",
			changelog: Changelog{
				Modified:   []string{"dist/a.md"},
				UnModified: []string{"dist/a.md"},
			},
			result: Result{},
			want: Result{Dir: map[string]FileResults{
				"dist": {{Path: "dist/a.md", State: MODIFIEDSTATE}},
			}},
		},
		{
			name:      "existing entries are not duplicated",
			changelog: Changelog{Created: []string{"dist/a.md", "dist/b.md"}},
			result: Result{Dir: map[string]FileResults{
				"dist": {{Path: "dist/a.md", State: UNMODIFIEDSTATE}},
			}},
			want: Result{Dir: map[string]FileResults{
				"dist": {
					{Path: "dist/a.md", State: UNMODIFIEDSTATE},
					{Path: "dist/b.md", State: CREATEDSTATE},
				},
			}},
		},
		{
			name:      "untracked files are ignored",
			changelog: Changelog{UnTracked: []string{"dist/a.md"}},
			result:    Result{},
			want:      Result{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := tc.result
			if err := tc.changelog.UpdateResult(&r); err != nil {
				t.Fatalf("UpdateResult() unexpected error: %v", err)
			}
			if !reflect.DeepEqual(r, tc.want) {
				t.Errorf("UpdateResult() = %+v, want %+v", r, tc.want)
			}
		})
	}
}

func TestIsFileExist(t *testing.T) {
	files := FileResults{{Path: "a.md"}, {Path: "b.md"}}

	tests := []struct {
		name  string
		files FileResults
		file  string
		want  bool
	}{
		{name: "existing file", files: files, file: "b.md", want: true},
		{name: "missing file", files: files, file: "c.md", want: false},
		{name: "nil list", files: nil, file: "a.md", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.files.IsFileExist(tc.file); got != tc.want {
				t.Errorf("IsFileExist(%q) = %v, want %v", tc.file, got, tc.want)
			}
		})
	}
}

func TestResultString(t *testing.T) {
	tests := []struct {
		name   string
		result Result
		want   string
	}{
		{
			name:   "empty result",
			result: Result{},
			want:   "Result\n",
		},
		{
			name: "one line per file",
			result: Result{Dir: map[string]FileResults{
				"dist": {
					{Path: "dist/a.md", State: CREATEDSTATE},
					{Path: "dist/b.md", State: MODIFIEDSTATE},
				},
			}},
			want: "Result\n\t* dist/a.md (created)\n\t* dist/b.md (modified)\n",
		},
		{
			name: "files are sorted by path across directories",
			result: Result{Dir: map[string]FileResults{
				"dist/changelogs": {
					{Path: "dist/changelogs/v0.2.0.md", State: CREATEDSTATE},
					{Path: "dist/changelogs/v0.1.0.md", State: UNMODIFIEDSTATE},
				},
				"dist": {
					{Path: "dist/index.md", State: MODIFIEDSTATE},
				},
				"docs": {
					{Path: "docs/CHANGELOG.md", State: CREATEDSTATE},
				},
			}},
			want: "Result\n" +
				"\t* dist/changelogs/v0.1.0.md (unmodified)\n" +
				"\t* dist/changelogs/v0.2.0.md (created)\n" +
				"\t* dist/index.md (modified)\n" +
				"\t* docs/CHANGELOG.md (created)\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.result.String(); got != tc.want {
				t.Errorf("String() = %q, want %q", got, tc.want)
			}
		})
	}
}

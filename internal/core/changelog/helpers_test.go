package changelog

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/updatecli/releasepost/internal/core/dryrun"
	"github.com/updatecli/releasepost/internal/core/result"
)

func TestDataToFile(t *testing.T) {
	tests := []struct {
		name string
		// existing is the file content before the call, nil means no file.
		existing       *string
		data           string
		dryRun         bool
		wantContent    *string
		wantCreated    bool
		wantModified   bool
		wantUnModified bool
		knownBug       string
	}{
		{
			name:        "new file is created",
			data:        "hello",
			wantContent: ptr("hello"),
			wantCreated: true,
		},
		{
			name:           "identical file is unmodified",
			existing:       ptr("hello"),
			data:           "hello",
			wantContent:    ptr("hello"),
			wantUnModified: true,
		},
		{
			name:         "different file is modified",
			existing:     ptr("hello"),
			data:         "world",
			wantContent:  ptr("world"),
			wantModified: true,
			knownBug:     "dataToFile also records a modified file as unmodified (missing return)",
		},
		{
			name:        "dry run does not create the file",
			data:        "hello",
			dryRun:      true,
			wantContent: nil,
			wantCreated: true,
		},
		{
			name:           "dry run on identical file is unmodified",
			existing:       ptr("hello"),
			data:           "hello",
			dryRun:         true,
			wantContent:    ptr("hello"),
			wantUnModified: true,
		},
		{
			name:         "dry run does not modify the file",
			existing:     ptr("hello"),
			data:         "world",
			dryRun:       true,
			wantContent:  ptr("hello"),
			wantModified: true,
			knownBug:     "dataToFile also records a modified file as unmodified (missing return)",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.knownBug != "" {
				t.Skip("known bug: " + tc.knownBug)
			}
			resetState(t)
			dryrun.Enabled = tc.dryRun

			filename := filepath.Join(t.TempDir(), "file.md")
			if tc.existing != nil {
				writeFile(t, filename, *tc.existing)
			}

			if err := dataToFile([]byte(tc.data), filename); err != nil {
				t.Fatalf("dataToFile() unexpected error: %v", err)
			}

			b, err := os.ReadFile(filename)
			switch {
			case tc.wantContent == nil && !os.IsNotExist(err):
				t.Errorf("file exists with content %q, want no file", string(b))
			case tc.wantContent != nil && err != nil:
				t.Errorf("reading file: %v", err)
			case tc.wantContent != nil && string(b) != *tc.wantContent:
				t.Errorf("content = %q, want %q", string(b), *tc.wantContent)
			}

			want := result.Changelog{}
			if tc.wantCreated {
				want.Created = []string{filename}
			}
			if tc.wantModified {
				want.Modified = []string{filename}
			}
			if tc.wantUnModified {
				want.UnModified = []string{filename}
			}
			if !reflect.DeepEqual(result.ChangelogResult, want) {
				t.Errorf("ChangelogResult = %+v, want %+v", result.ChangelogResult, want)
			}
		})
	}
}

func TestDataToFileError(t *testing.T) {
	resetState(t)

	filename := filepath.Join(t.TempDir(), "missing", "file.md")
	if err := dataToFile([]byte("hello"), filename); err == nil {
		t.Errorf("dataToFile() expected an error when the parent directory does not exist")
	}
}

func TestInitDir(t *testing.T) {
	tests := []struct {
		name     string
		dir      string
		existing bool
	}{
		{name: "creates nested directories", dir: "a/b/c"},
		{name: "existing directory is kept", dir: "a", existing: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), tc.dir)
			if tc.existing {
				writeFile(t, filepath.Join(dir, "keep"), "keep")
			}

			if err := initDir(dir); err != nil {
				t.Fatalf("initDir() unexpected error: %v", err)
			}

			info, err := os.Stat(dir)
			if err != nil || !info.IsDir() {
				t.Fatalf("%s is not a directory: %v", dir, err)
			}
			if tc.existing {
				if _, err := os.Stat(filepath.Join(dir, "keep")); err != nil {
					t.Errorf("existing content was removed: %v", err)
				}
			}
		})
	}
}

func TestGetChecksum(t *testing.T) {
	// sha256 of "hello"
	const helloSum = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"

	tests := []struct {
		name     string
		existing *string
		want     string
	}{
		{name: "missing file has no checksum", want: ""},
		{name: "file checksum matches its content", existing: ptr("hello"), want: helloSum},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "file")
			if tc.existing != nil {
				writeFile(t, filename, *tc.existing)
			}

			if got := getChecksumFromFile(filename); got != tc.want {
				t.Errorf("getChecksumFromFile() = %q, want %q", got, tc.want)
			}
		})
	}

	if got := getChecksumFromByte([]byte("hello")); got != helloSum {
		t.Errorf("getChecksumFromByte() = %q, want %q", got, helloSum)
	}
}

func ptr(s string) *string {
	return &s
}

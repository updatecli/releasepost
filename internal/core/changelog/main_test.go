package changelog

import (
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/updatecli/releasepost/internal/core/dryrun"
	"github.com/updatecli/releasepost/internal/core/result"
)

var (
	// update regenerates the golden files under testdata/golden.
	update = flag.Bool("update", false, "update golden files")

	fixedTime = time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)

	// testChangelogs is ordered from newest to oldest, as returned by runners.
	testChangelogs = []Spec{
		{
			Author:      "Jane Doe (jdoe)",
			Description: "Second release",
			URL:         "https://github.com/acme/app/releases/tag/v0.2.0",
			PublishedAt: "2024-02-01 00:00:00 +0000 UTC",
			UpdatedAt:   "2024-02-01 00:00:00 +0000 UTC",
			Tag:         "v0.2.0",
			Name:        "Release 0.2.0",
			Assets: []AssetSpec{
				{
					CreatedAt:   fixedTime,
					ContentType: "application/gzip",
					DownloadURL: "https://github.com/acme/app/releases/download/v0.2.0/app.tar.gz",
					Name:        "app.tar.gz",
					UpdatedAt:   "2024-02-01T00:00:00Z",
					Size:        42,
				},
			},
		},
		{
			Author:          "John Doe (johnd)",
			DescriptionHTML: "<p>First release</p>",
			URL:             "https://github.com/acme/app/releases/tag/v0.1.0",
			PublishedAt:     "2024-01-01 00:00:00 +0000 UTC",
			UpdatedAt:       "2024-01-01 00:00:00 +0000 UTC",
			Tag:             "v0.1.0",
			Name:            "Release 0.1.0",
		},
	}
)

// resetState resets the package-level state shared between tests.
func resetState(t *testing.T) {
	t.Helper()
	result.ChangelogResult = result.Changelog{}
	dryrun.Enabled = false
	t.Cleanup(func() {
		result.ChangelogResult = result.Changelog{}
		dryrun.Enabled = false
	})
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(b)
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

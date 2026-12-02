package version

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestIsGreaterThan(t *testing.T) {

	type data struct {
		updatecliBinaryVersion           string
		updatecliManifestRequiredVersion string
		expectedResult                   bool
	}

	dataset := []data{
		{
			updatecliBinaryVersion:           "1.0.0",
			updatecliManifestRequiredVersion: "1.2.0",
			expectedResult:                   false,
		},
		{
			updatecliBinaryVersion:           "",
			updatecliManifestRequiredVersion: "1.2.0",
			expectedResult:                   true,
		},
		{
			updatecliBinaryVersion:           "1.0.0",
			updatecliManifestRequiredVersion: "",
			expectedResult:                   true,
		},
		{
			updatecliBinaryVersion:           "1.2.0",
			updatecliManifestRequiredVersion: "1.0.0",
			expectedResult:                   true,
		},
		{
			updatecliBinaryVersion:           "",
			updatecliManifestRequiredVersion: "",
			expectedResult:                   true,
		},
	}

	for _, d := range dataset {

		result, err := IsGreaterThan(d.updatecliBinaryVersion, d.updatecliManifestRequiredVersion)

		if err != nil {
			fmt.Println(err)
			t.Error()
		}

		if result != d.expectedResult {
			t.Errorf("Unexpected result for %v, got %v", d, result)
		}

	}
}

// captureStdout returns what fn writes to os.Stdout.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	previous := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = previous })

	fn()

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}

	return string(out)
}

// Show must describe the platform running the binary, not the one that built it.
func TestShow(t *testing.T) {
	Version = "1.2.3"
	BuildTime = "2026-12-02T00:00:00Z"
	t.Cleanup(func() {
		Version = ""
		BuildTime = ""
	})

	out := captureStdout(t, Show)

	testCases := []struct {
		name string
		want string
	}{
		{
			name: "application version",
			want: "Application:\t1.2.3",
		},
		{
			name: "runtime go version and platform",
			want: "Golang     :\t" + strings.TrimPrefix(runtime.Version(), "go") + " " + runtime.GOOS + "/" + runtime.GOARCH,
		},
		{
			name: "build time",
			want: "Build Time :\t2026-12-02T00:00:00Z",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(out, tc.want) {
				t.Errorf("want output containing %q, got:\n%s", tc.want, out)
			}
		})
	}
}

func TestUserAgent(t *testing.T) {
	tests := []struct {
		name    string
		version string
		want    string
	}{
		{name: "release", version: "0.7.0", want: "releasepost/0.7.0"},
		{name: "development build", version: "", want: "releasepost/dev"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := Version
			Version = tc.version
			t.Cleanup(func() { Version = v })

			if got := UserAgent(); got != tc.want {
				t.Errorf("UserAgent() = %q, want %q", got, tc.want)
			}
		})
	}
}

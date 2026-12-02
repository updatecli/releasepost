package release

import (
	"strings"
	"testing"

	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

func TestTypeInit(t *testing.T) {
	tests := []struct {
		name string
		in   Type
		want Type
	}{
		{name: "zero value defaults to stable releases", in: Type{}, want: Type{Release: true}},
		{name: "draft is kept", in: Type{Draft: true}, want: Type{Draft: true}},
		{name: "latest is kept", in: Type{Latest: true}, want: Type{Latest: true}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := tc.in
			r.Init()
			if r != tc.want {
				t.Errorf("Init() = %+v, want %+v", r, tc.want)
			}
		})
	}
}

func TestNewFilter(t *testing.T) {
	tests := []struct {
		name          string
		releaseType   *Type
		versionFilter version.Filter
		wantType      Type
		wantErr       string
	}{
		{
			name:     "nil release type accepts stable releases",
			wantType: Type{Release: true},
		},
		{
			name:        "empty release type accepts stable releases",
			releaseType: &Type{},
			wantType:    Type{Release: true},
		},
		{
			name:        "release type is kept",
			releaseType: &Type{Draft: true, PreRelease: true},
			wantType:    Type{Draft: true, PreRelease: true},
		},
		{
			name:          "invalid version filter",
			versionFilter: version.Filter{Kind: "unknown"},
			wantErr:       "initializing version filter",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f, err := NewFilter(tc.releaseType, tc.versionFilter)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("NewFilter() error = %v, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("NewFilter() unexpected error: %v", err)
			}
			if f.Type != tc.wantType {
				t.Errorf("Type = %+v, want %+v", f.Type, tc.wantType)
			}
		})
	}
}

func TestFilterMatch(t *testing.T) {
	type release struct {
		tag                       string
		draft, prerelease, latest bool
	}

	var (
		stable     = release{tag: "v1.0.0"}
		latest     = release{tag: "v1.1.0", latest: true}
		draft      = release{tag: "v1.2.0", draft: true}
		prerelease = release{tag: "v1.2.0-rc.1", prerelease: true}
	)

	tests := []struct {
		name          string
		releaseType   Type
		versionFilter version.Filter
		release       release
		want          bool
	}{
		{name: "stable release with stable type", releaseType: Type{Release: true}, release: stable, want: true},
		{name: "stable release without stable type", releaseType: Type{Draft: true}, release: stable, want: false},
		{name: "draft with draft type", releaseType: Type{Draft: true}, release: draft, want: true},
		{name: "draft with stable type", releaseType: Type{Release: true}, release: draft, want: false},
		{name: "pre-release with pre-release type", releaseType: Type{PreRelease: true}, release: prerelease, want: true},
		{name: "pre-release with stable type", releaseType: Type{Release: true}, release: prerelease, want: false},
		{name: "latest type keeps the latest release", releaseType: Type{Latest: true}, release: latest, want: true},
		{name: "latest type drops other releases", releaseType: Type{Latest: true, Release: true}, release: stable, want: false},
		{
			name:          "version filter keeps matching tags",
			releaseType:   Type{Release: true},
			versionFilter: version.Filter{Kind: "semver", Pattern: "~1.0"},
			release:       stable,
			want:          true,
		},
		{
			name:          "version filter drops other tags",
			releaseType:   Type{Release: true},
			versionFilter: version.Filter{Kind: "semver", Pattern: "~1.0"},
			release:       latest,
			want:          false,
		},
		{
			name:          "semver filter drops tags that are not versions",
			releaseType:   Type{Release: true},
			versionFilter: version.Filter{Kind: "semver"},
			release:       release{tag: "nightly"},
			want:          false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v, err := tc.versionFilter.Init()
			if err != nil {
				t.Fatalf("initializing version filter: %v", err)
			}
			f := Filter{Type: tc.releaseType, Version: v}

			r := tc.release
			if got := f.Match(r.tag, r.draft, r.prerelease, r.latest); got != tc.want {
				t.Errorf("Match(%q) = %v, want %v", r.tag, got, tc.want)
			}
		})
	}
}

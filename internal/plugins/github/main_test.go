package github

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	releasepostversion "github.com/updatecli/releasepost/internal/core/version"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

var (
	// envVars lists every environment variable read by mergeFromEnv.
	envVars = []string{
		"GITHUB_TOKEN", "GITHUB_URL", "GITHUB_REPOSITORY", "GITHUB_OWNER",
		"RELEASEPOST_GITHUB_TOKEN", "RELEASEPOST_GITHUB_URL", "RELEASEPOST_GITHUB_REPOSITORY",
		"RELEASEPOST_GITHUB_OWNER",
	}
)

// clearEnv unsets every environment variable read by mergeFromEnv for the test duration.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, e := range envVars {
		t.Setenv(e, "")
	}
}

func TestNew(t *testing.T) {
	tests := []struct {
		name            string
		spec            any
		env             map[string]string
		wantErr         string
		wantSpec        Spec
		wantReleaseType ReleaseType
	}{
		{
			name:    "owner and repository are required",
			spec:    map[string]any{},
			wantErr: "github parameter(s) required: [owner,repository]",
		},
		{
			name:    "repository is required",
			spec:    map[string]any{"owner": "acme"},
			wantErr: "github parameter(s) required: [repository]",
		},
		{
			name:    "invalid spec type",
			spec:    "not a map",
			wantErr: "expected a map",
		},
		{
			name: "token is optional",
			spec: map[string]any{"owner": "acme", "repository": "app"},
			wantSpec: Spec{
				Owner:      "acme",
				Repository: "app",
				URL:        "https://github.com",
			},
			wantReleaseType: ReleaseType{Release: true},
		},
		{
			name: "draft releases require a token",
			spec: map[string]any{
				"owner":      "acme",
				"repository": "app",
				"typefilter": map[string]any{"draft": true},
			},
			wantErr: "github token required to retrieve draft releases",
		},
		{
			name: "invalid version filter",
			spec: map[string]any{
				"owner":         "acme",
				"repository":    "app",
				"token":         "secret",
				"versionfilter": map[string]any{"kind": "unknown"},
			},
			wantErr: "initializing version filter",
		},
		{
			name: "defaults",
			spec: map[string]any{"owner": "acme", "repository": "app", "token": "secret"},
			wantSpec: Spec{
				Owner:         "acme",
				Repository:    "app",
				Token:         "secret",
				URL:           "https://github.com",
				VersionFilter: version.Filter{},
			},
			wantReleaseType: ReleaseType{Release: true},
		},
		{
			name: "enterprise url gets an https scheme",
			spec: map[string]any{"owner": "acme", "repository": "app", "token": "secret", "url": "github.example.com"},
			wantSpec: Spec{
				Owner:      "acme",
				Repository: "app",
				Token:      "secret",
				URL:        "https://github.example.com",
			},
			wantReleaseType: ReleaseType{Release: true},
		},
		{
			name: "trailing slash is removed",
			spec: map[string]any{"owner": "acme", "repository": "app", "token": "secret", "url": "https://github.com/"},
			wantSpec: Spec{
				Owner:      "acme",
				Repository: "app",
				Token:      "secret",
				URL:        "https://github.com",
			},
			wantReleaseType: ReleaseType{Release: true},
		},
		{
			name: "http url is kept",
			spec: map[string]any{"owner": "acme", "repository": "app", "token": "secret", "url": "http://ghe.local"},
			wantSpec: Spec{
				Owner:      "acme",
				Repository: "app",
				Token:      "secret",
				URL:        "http://ghe.local",
			},
			wantReleaseType: ReleaseType{Release: true},
		},
		{
			name: "type filter is used",
			spec: map[string]any{
				"owner":      "acme",
				"repository": "app",
				"token":      "secret",
				"typefilter": map[string]any{"draft": true, "prerelease": true},
			},
			wantSpec: Spec{
				Owner:      "acme",
				Repository: "app",
				Token:      "secret",
				URL:        "https://github.com",
				TypeFilter: &ReleaseType{Draft: true, PreRelease: true},
			},
			wantReleaseType: ReleaseType{Draft: true, PreRelease: true},
		},
		{
			name: "token and url come from the environment",
			spec: map[string]any{"owner": "acme", "repository": "app"},
			env:  map[string]string{"GITHUB_TOKEN": "gh-token", "GITHUB_URL": "ghe.example.com"},
			wantSpec: Spec{
				Owner:      "acme",
				Repository: "app",
				Token:      "gh-token",
				URL:        "https://ghe.example.com",
			},
			wantReleaseType: ReleaseType{Release: true},
		},
		{
			name: "owner and repository come from GITHUB_REPOSITORY",
			spec: map[string]any{},
			env:  map[string]string{"GITHUB_REPOSITORY": "acme/app", "GITHUB_TOKEN": "gh-token"},
			wantSpec: Spec{
				Owner:      "acme",
				Repository: "app",
				Token:      "gh-token",
				URL:        "https://github.com",
			},
			wantReleaseType: ReleaseType{Release: true},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}

			g, err := New(tc.spec)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("New() error = %v, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("New() unexpected error: %v", err)
			}

			if !reflect.DeepEqual(g.Spec, tc.wantSpec) {
				t.Errorf("Spec = %+v, want %+v", g.Spec, tc.wantSpec)
			}
			if g.filter.Type != tc.wantReleaseType {
				t.Errorf("release type = %+v, want %+v", g.filter.Type, tc.wantReleaseType)
			}
			if g.client == nil {
				t.Errorf("client is nil")
			}
		})
	}
}

func TestNewClient(t *testing.T) {
	tests := []struct {
		name              string
		token             string
		path              string
		wantAuthorization string
		wantAccept        string
	}{
		{
			name:              "releases are requested with a token and the full media type",
			token:             "secret",
			path:              "repos/acme/app/releases",
			wantAuthorization: "Bearer secret",
			wantAccept:        fullMediaType,
		},
		{
			name:       "anonymous requests have no authorization",
			path:       "repos/acme/app/releases",
			wantAccept: fullMediaType,
		},
		{
			name:              "other endpoints keep the default media type",
			token:             "secret",
			path:              "users/octocat",
			wantAuthorization: "Bearer secret",
			wantAccept:        "application/vnd.github.v3+json",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath, gotAuthorization, gotAccept, gotUserAgent string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				gotAuthorization = r.Header.Get("Authorization")
				gotAccept = r.Header.Get("Accept")
				gotUserAgent = r.Header.Get("User-Agent")
				_, _ = w.Write([]byte("{}"))
			}))
			defer server.Close()

			// The test server isn't github.com, so it is used as a GitHub Enterprise Server.
			client, err := newClient(server.URL, tc.token)
			if err != nil {
				t.Fatalf("newClient() unexpected error: %v", err)
			}

			req, err := client.NewRequest(t.Context(), http.MethodGet, tc.path, nil)
			if err != nil {
				t.Fatalf("NewRequest() unexpected error: %v", err)
			}
			if _, err := client.Do(req, nil); err != nil {
				t.Fatalf("Do() unexpected error: %v", err)
			}

			if want := "/api/v3/" + tc.path; gotPath != want {
				t.Errorf("path = %q, want %q", gotPath, want)
			}
			if gotAuthorization != tc.wantAuthorization {
				t.Errorf("Authorization = %q, want %q", gotAuthorization, tc.wantAuthorization)
			}
			if gotAccept != tc.wantAccept {
				t.Errorf("Accept = %q, want %q", gotAccept, tc.wantAccept)
			}
			if want := releasepostversion.UserAgent(); gotUserAgent != want {
				t.Errorf("User-Agent = %q, want %q", gotUserAgent, want)
			}
		})
	}
}

func TestIsEnterprise(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want bool
	}{
		{name: "github.com", url: "https://github.com"},
		{name: "github.com with a trailing slash", url: "https://github.com/"},
		{name: "github.com in upper case", url: "https://GitHub.com"},
		{name: "github.com api", url: "https://api.github.com"},
		{name: "enterprise", url: "https://ghe.example.com", want: true},
		{name: "enterprise ending with github.com", url: "https://notgithub.com", want: true},
		{name: "enterprise on http", url: "http://ghe.local:8080", want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := isEnterprise(tc.url)
			if err != nil {
				t.Fatalf("isEnterprise(%q) unexpected error: %v", tc.url, err)
			}
			if got != tc.want {
				t.Errorf("isEnterprise(%q) = %v, want %v", tc.url, got, tc.want)
			}
		})
	}
}

func TestMergeFromEnv(t *testing.T) {
	tests := []struct {
		name string
		spec Spec
		env  map[string]string
		want Spec
	}{
		{
			name: "no environment variable",
			spec: Spec{Owner: "acme"},
			want: Spec{Owner: "acme"},
		},
		{
			name: "token and url are set when empty",
			env:  map[string]string{"GITHUB_TOKEN": "token", "GITHUB_URL": "ghe.local"},
			want: Spec{Token: "token", URL: "ghe.local"},
		},
		{
			name: "explicit token and url are kept",
			spec: Spec{Token: "explicit", URL: "github.com"},
			env:  map[string]string{"GITHUB_TOKEN": "token", "GITHUB_URL": "ghe.local"},
			want: Spec{Token: "explicit", URL: "github.com"},
		},
		{
			name: "repository is split into owner and repository",
			env:  map[string]string{"GITHUB_REPOSITORY": "acme/app"},
			want: Spec{Owner: "acme", Repository: "app"},
		},
		{
			name: "explicit owner and repository are kept",
			spec: Spec{Owner: "explicit", Repository: "repo"},
			env:  map[string]string{"GITHUB_REPOSITORY": "acme/app"},
			want: Spec{Owner: "explicit", Repository: "repo"},
		},
		{
			name: "repository without owner is ignored",
			env:  map[string]string{"GITHUB_REPOSITORY": "app"},
			want: Spec{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}

			s := tc.spec
			s.mergeFromEnv("GITHUB")
			if !reflect.DeepEqual(s, tc.want) {
				t.Errorf("mergeFromEnv() = %+v, want %+v", s, tc.want)
			}
		})
	}
}

func TestSpecValidate(t *testing.T) {
	tests := []struct {
		name    string
		spec    Spec
		wantErr string
	}{
		{name: "valid", spec: Spec{Owner: "acme", Repository: "app", Token: "secret"}},
		{name: "missing owner", spec: Spec{Repository: "app", Token: "secret"}, wantErr: "github parameter(s) required: [owner]"},
		{name: "missing repository", spec: Spec{Owner: "acme", Token: "secret"}, wantErr: "github parameter(s) required: [repository]"},
		{name: "missing both", spec: Spec{Token: "secret"}, wantErr: "github parameter(s) required: [owner,repository]"},
		{name: "token is optional", spec: Spec{Owner: "acme", Repository: "app"}},
		{
			name: "draft releases without token",
			spec: Spec{Owner: "acme", Repository: "app", TypeFilter: &ReleaseType{Draft: true}},
			wantErr: "github token required to retrieve draft releases: " +
				"set token or the GITHUB_TOKEN environment variable",
		},
		{
			name: "draft releases with token",
			spec: Spec{Owner: "acme", Repository: "app", Token: "secret", TypeFilter: &ReleaseType{Draft: true}},
		},
		{
			name: "missing everything",
			spec: Spec{TypeFilter: &ReleaseType{Draft: true}},
			wantErr: "github parameter(s) required: [owner,repository]\n" +
				"github token required to retrieve draft releases: " +
				"set token or the GITHUB_TOKEN environment variable",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			errs := tc.spec.validate()
			if tc.wantErr == "" {
				if len(errs) != 0 {
					t.Errorf("validate() = %v, want no error", errs)
				}
				return
			}
			if got := errors.Join(errs...); got == nil || got.Error() != tc.wantErr {
				t.Errorf("validate() = %v, want %q", got, tc.wantErr)
			}
		})
	}
}

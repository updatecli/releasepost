package github

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/shurcooL/githubv4"
	"github.com/updatecli/releasepost/internal/plugins/release"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

var (
	// envVars lists every environment variable read by mergeFromEnv.
	envVars = []string{
		"GITHUB_TOKEN", "GITHUB_URL", "GITHUB_REPOSITORY", "GITHUB_OWNER",
		"RELEASEPOST_GITHUB_TOKEN", "RELEASEPOST_GITHUB_URL", "RELEASEPOST_GITHUB_REPOSITORY",
		"RELEASEPOST_GITHUB_OWNER",
	}

	errQuery = errors.New("query failed")
)

// fakeClient implements gitHubClient by returning scripted responses for each query type.
type fakeClient struct {
	// releasePages is returned page by page to releasesQuery.
	releasePages []repositoryRelease
	releasesErr  error

	// releases maps a release ID to the release returned to changelogQuery.
	releases     map[string]queriedRelease
	changelogErr error

	// assetPages maps a release ID to the pages returned to releaseAssetsQuery.
	assetPages map[string][]releaseAssetsConnection
	assetsErr  error

	// calls records a copy of the variables of every query, per query type.
	calls map[string][]map[string]any
}

func (f *fakeClient) Query(_ context.Context, q any, variables map[string]any) error {
	if f.calls == nil {
		f.calls = map[string][]map[string]any{}
	}

	switch query := q.(type) {
	case *releasesQuery:
		n := len(f.calls["releases"])
		f.calls["releases"] = append(f.calls["releases"], maps.Clone(variables))
		if f.releasesErr != nil {
			return f.releasesErr
		}
		if n >= len(f.releasePages) {
			return fmt.Errorf("unexpected releases query #%d", n+1)
		}
		query.Repository.Releases = f.releasePages[n]

	case *changelogQuery:
		f.calls["changelog"] = append(f.calls["changelog"], maps.Clone(variables))
		if f.changelogErr != nil {
			return f.changelogErr
		}
		query.Node.Release = f.releases[idOf(variables)]

	case *releaseAssetsQuery:
		id := idOf(variables)
		n := 0
		for _, c := range f.calls["assets"] {
			if idOf(c) == id {
				n++
			}
		}
		f.calls["assets"] = append(f.calls["assets"], maps.Clone(variables))
		if f.assetsErr != nil {
			return f.assetsErr
		}
		pages := f.assetPages[id]
		if len(pages) == 0 {
			query.Node.Release.ReleaseAssets = releaseAssetsConnection{}
			return nil
		}
		if n >= len(pages) {
			return fmt.Errorf("unexpected assets query #%d for %s", n+1, id)
		}
		query.Node.Release.ReleaseAssets = pages[n]

	default:
		return fmt.Errorf("unexpected query type %T", q)
	}

	return nil
}

// beforeCursors returns the "before" variable of every recorded call of a query type.
func (f *fakeClient) beforeCursors(kind string) []string {
	var cursors []string
	for _, c := range f.calls[kind] {
		switch b := c["before"].(type) {
		case *githubv4.String:
			if b == nil {
				cursors = append(cursors, "")
			} else {
				cursors = append(cursors, string(*b))
			}
		default:
			cursors = append(cursors, fmt.Sprintf("unexpected %T", b))
		}
	}
	return cursors
}

// idOf returns the release ID variable of a query.
// githubv4 declares a string variable with the GraphQL ID type.
func idOf(variables map[string]any) string {
	id, _ := variables["id"].(string)
	return id
}

// clearEnv unsets every environment variable read by mergeFromEnv for the test duration.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, e := range envVars {
		t.Setenv(e, "")
	}
}

// newTestGithub returns a Github using the fake client and a filter accepting every version.
func newTestGithub(t *testing.T, client *fakeClient, releaseType ReleaseType, filter version.Filter) *Github {
	t.Helper()

	f, err := filter.Init()
	if err != nil {
		t.Fatalf("initializing version filter: %v", err)
	}

	return &Github{
		Spec: Spec{
			Owner:      "acme",
			Repository: "app",
			URL:        "https://github.com",
		},
		client: client,
		filter: release.Filter{Type: releaseType, Version: f},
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
			name:    "token is required",
			spec:    map[string]any{"owner": "acme", "repository": "app"},
			wantErr: "github token required: set token or the GITHUB_TOKEN environment variable",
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

func TestNewHTTPClient(t *testing.T) {
	var gotAuthorization string
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		gotAuthorization = r.Header.Get("Authorization")
	}))
	defer server.Close()

	client := newHTTPClient("secret")
	if client.Timeout != requestTimeout {
		t.Errorf("Timeout = %v, want %v", client.Timeout, requestTimeout)
	}

	resp, err := client.Get(server.URL)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	_ = resp.Body.Close()

	if gotAuthorization != "Bearer secret" {
		t.Errorf("Authorization = %q, want %q", gotAuthorization, "Bearer secret")
	}
}

func TestGraphqlEndpoint(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want string
	}{
		{name: "github.com", url: "https://github.com", want: githubComGraphQLEndpoint},
		{name: "github.com with a trailing slash", url: "https://github.com/", want: githubComGraphQLEndpoint},
		{name: "github.com in upper case", url: "https://GitHub.com", want: githubComGraphQLEndpoint},
		{name: "github.com api", url: "https://api.github.com", want: githubComGraphQLEndpoint},
		{name: "enterprise", url: "https://ghe.example.com", want: "https://ghe.example.com/api/graphql"},
		{name: "enterprise with a trailing slash", url: "https://ghe.example.com/", want: "https://ghe.example.com/api/graphql"},
		{name: "enterprise ending with github.com", url: "https://notgithub.com", want: "https://notgithub.com/api/graphql"},
		{name: "enterprise on http", url: "http://ghe.local:8080", want: "http://ghe.local:8080/api/graphql"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := graphqlEndpoint(tc.url)
			if err != nil {
				t.Fatalf("graphqlEndpoint(%q) unexpected error: %v", tc.url, err)
			}
			if got != tc.want {
				t.Errorf("graphqlEndpoint(%q) = %q, want %q", tc.url, got, tc.want)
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
		{
			name:    "missing token",
			spec:    Spec{Owner: "acme", Repository: "app"},
			wantErr: "github token required: set token or the GITHUB_TOKEN environment variable",
		},
		{
			name: "missing everything",
			wantErr: "github parameter(s) required: [owner,repository]\n" +
				"github token required: set token or the GITHUB_TOKEN environment variable",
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

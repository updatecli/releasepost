package gitlab

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/updatecli/releasepost/internal/core/changelog"
	releasepostversion "github.com/updatecli/releasepost/internal/core/version"
	"github.com/updatecli/releasepost/internal/plugins/release"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
	gitlab "gitlab.com/gitlab-org/api/client-go"
)

var (
	errList = errors.New("list failed")

	releasedAt = time.Date(2024, 2, 1, 10, 0, 0, 0, time.UTC)

	// fullRelease has every field releasepost maps.
	fullRelease = &gitlab.Release{
		TagName:         "v1.1.0",
		Name:            "Release 1.1.0",
		Description:     "Second release",
		DescriptionHTML: "<p>Second release</p>",
		ReleasedAt:      &releasedAt,
		Author:          gitlab.BasicUser{Name: "Jane Doe", Username: "jdoe"},
		Links:           gitlab.ReleaseLinks{Self: "https://gitlab.com/acme/app/-/releases/v1.1.0"},
		Assets: gitlab.ReleaseAssets{
			Links: []*gitlab.ReleaseLink{
				{Name: "app.tar.gz", URL: "https://example.com/app.tar.gz", DirectAssetURL: "https://gitlab.com/acme/app/-/releases/v1.1.0/downloads/app.tar.gz"},
				{Name: "docs", URL: "https://example.com/docs"},
				nil,
			},
		},
	}

	// mixedReleases is sorted newest first, as GitLab returns it.
	mixedReleases = [][]*gitlab.Release{{
		{TagName: "v1.2.0", UpcomingRelease: true},
		{TagName: "v1.1.0"},
		{TagName: "v1.0.0"},
		{TagName: "nightly"},
	}}
)

// fakeLister returns scripted pages of releases and records the requested pages.
type fakeLister struct {
	pages [][]*gitlab.Release
	// nextPages overrides the next page returned for each page, defaults to the following page.
	nextPages []int64
	err       error

	gotPID   any
	gotPages []int64
}

func (f *fakeLister) ListReleases(pid any, opt *gitlab.ListReleasesOptions, _ ...gitlab.RequestOptionFunc) ([]*gitlab.Release, *gitlab.Response, error) {
	f.gotPID = pid
	f.gotPages = append(f.gotPages, opt.Page)

	if f.err != nil {
		return nil, nil, f.err
	}

	i := int(opt.Page) - 1
	if i < 0 || i >= len(f.pages) {
		return nil, &gitlab.Response{}, nil
	}

	resp := &gitlab.Response{}
	if i+1 < len(f.pages) {
		resp.NextPage = opt.Page + 1
	}
	if i < len(f.nextPages) {
		resp.NextPage = f.nextPages[i]
	}

	return f.pages[i], resp, nil
}

func TestRun(t *testing.T) {
	tests := []struct {
		name        string
		lister      *fakeLister
		releaseType release.Type
		filter      version.Filter
		wantTags    []string
		wantPages   []int64
		wantErr     string
	}{
		{
			name:        "stable releases only, newest first",
			lister:      &fakeLister{pages: mixedReleases},
			releaseType: release.Type{Release: true},
			wantTags:    []string{"v1.1.0", "v1.0.0", "nightly"},
			wantPages:   []int64{1},
		},
		{
			name:        "upcoming releases are pre-releases",
			lister:      &fakeLister{pages: mixedReleases},
			releaseType: release.Type{PreRelease: true},
			wantTags:    []string{"v1.2.0"},
			wantPages:   []int64{1},
		},
		{
			name:        "latest is the newest release that is not upcoming",
			lister:      &fakeLister{pages: mixedReleases},
			releaseType: release.Type{Latest: true},
			wantTags:    []string{"v1.1.0"},
			wantPages:   []int64{1},
		},
		{
			name:        "version filter excludes non matching tags",
			lister:      &fakeLister{pages: mixedReleases},
			releaseType: release.Type{Release: true},
			filter:      version.Filter{Kind: "semver", Pattern: "~1.0"},
			wantTags:    []string{"v1.0.0"},
			wantPages:   []int64{1},
		},
		{
			name: "pages are followed",
			lister: &fakeLister{pages: [][]*gitlab.Release{
				{{TagName: "v3"}, {TagName: "v2"}},
				{{TagName: "v1"}},
			}},
			releaseType: release.Type{Release: true},
			wantTags:    []string{"v3", "v2", "v1"},
			wantPages:   []int64{1, 2},
		},
		{
			name:        "no release",
			lister:      &fakeLister{pages: [][]*gitlab.Release{{}}},
			releaseType: release.Type{Release: true},
			wantPages:   []int64{1},
		},
		{
			name:        "list error",
			lister:      &fakeLister{err: errList},
			releaseType: release.Type{Release: true},
			wantErr:     "unable to retrieve GitLab releases: list failed",
			wantPages:   []int64{1},
		},
		{
			name: "pagination that does not advance is an error",
			lister: &fakeLister{
				pages:     [][]*gitlab.Release{{{TagName: "v1"}}},
				nextPages: []int64{1},
			},
			releaseType: release.Type{Release: true},
			wantErr:     "pagination did not advance",
			wantPages:   []int64{1},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v, err := tc.filter.Init()
			if err != nil {
				t.Fatalf("initializing version filter: %v", err)
			}

			g := Gitlab{
				Spec:   Spec{Owner: "group/sub", Repository: "app", URL: "https://gitlab.com"},
				client: tc.lister,
				filter: release.Filter{Type: tc.releaseType, Version: v},
			}

			got, err := g.Run()
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("Run() error = %v, want it to contain %q", err, tc.wantErr)
				}
			} else if err != nil {
				t.Fatalf("Run() unexpected error: %v", err)
			}

			var gotTags []string
			for _, c := range got {
				gotTags = append(gotTags, c.Tag)
			}
			if !reflect.DeepEqual(gotTags, tc.wantTags) {
				t.Errorf("tags = %v, want %v", gotTags, tc.wantTags)
			}
			if !reflect.DeepEqual(tc.lister.gotPages, tc.wantPages) {
				t.Errorf("requested pages = %v, want %v", tc.lister.gotPages, tc.wantPages)
			}
			if tc.lister.gotPID != "group/sub/app" {
				t.Errorf("project = %v, want %q", tc.lister.gotPID, "group/sub/app")
			}
		})
	}
}

func TestToSpec(t *testing.T) {
	tests := []struct {
		name    string
		release *gitlab.Release
		want    changelog.Spec
	}{
		{
			name:    "every field is mapped",
			release: fullRelease,
			want: changelog.Spec{
				Assets: []changelog.AssetSpec{
					{Name: "app.tar.gz", DownloadURL: "https://gitlab.com/acme/app/-/releases/v1.1.0/downloads/app.tar.gz"},
					{Name: "docs", DownloadURL: "https://example.com/docs"},
				},
				Author:          "Jane Doe (jdoe)",
				Description:     "Second release",
				DescriptionHTML: "<p>Second release</p>",
				Name:            "Release 1.1.0",
				Tag:             "v1.1.0",
				URL:             "https://gitlab.com/acme/app/-/releases/v1.1.0",
				PublishedAt:     "2024-02-01 10:00:00 +0000 UTC",
			},
		},
		{
			name:    "minimal release",
			release: &gitlab.Release{TagName: "v1.0.0"},
			want:    changelog.Spec{Tag: "v1.0.0"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := toSpec(tc.release); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("toSpec() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestNew(t *testing.T) {
	tests := []struct {
		name     string
		spec     any
		env      map[string]string
		wantSpec Spec
		wantType release.Type
		wantErr  string
	}{
		{
			name:    "missing owner and repository",
			spec:    map[string]any{},
			wantErr: "gitlab parameter(s) required: [owner,repository]",
		},
		{
			name:    "invalid spec",
			spec:    "not a map",
			wantErr: "expected a map",
		},
		{
			name: "invalid version filter",
			spec: map[string]any{
				"owner":         "acme",
				"repository":    "app",
				"versionfilter": map[string]any{"kind": "unknown"},
			},
			wantErr: "initializing version filter",
		},
		{
			name:     "defaults to gitlab.com and stable releases",
			spec:     map[string]any{"owner": "acme", "repository": "app"},
			wantSpec: Spec{Owner: "acme", Repository: "app", URL: "https://gitlab.com"},
			wantType: release.Type{Release: true},
		},
		{
			name: "explicit values are kept",
			spec: map[string]any{
				"owner":      "group/sub",
				"repository": "app",
				"url":        "gitlab.example.com",
				"token":      "secret",
				"typefilter": map[string]any{"prerelease": true},
			},
			env:      map[string]string{"GITLAB_TOKEN": "env-token", "CI_SERVER_URL": "https://ci.example.com"},
			wantSpec: Spec{Owner: "group/sub", Repository: "app", URL: "https://gitlab.example.com", Token: "secret", TypeFilter: &release.Type{PreRelease: true}},
			wantType: release.Type{PreRelease: true},
		},
		{
			name: "GitLab CI variables are used as fallback",
			spec: map[string]any{},
			env: map[string]string{
				"GITLAB_TOKEN":    "env-token",
				"CI_SERVER_URL":   "https://gitlab.example.com",
				"CI_PROJECT_PATH": "group/sub/app",
			},
			wantSpec: Spec{Owner: "group/sub", Repository: "app", URL: "https://gitlab.example.com", Token: "env-token"},
			wantType: release.Type{Release: true},
		},
		{
			name:    "a project path without namespace is ignored",
			spec:    map[string]any{},
			env:     map[string]string{"CI_PROJECT_PATH": "app"},
			wantErr: "gitlab parameter(s) required: [owner,repository]",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, e := range []string{"GITLAB_TOKEN", "CI_SERVER_URL", "CI_PROJECT_PATH"} {
				t.Setenv(e, tc.env[e])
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
			if g.filter.Type != tc.wantType {
				t.Errorf("release type = %+v, want %+v", g.filter.Type, tc.wantType)
			}
		})
	}
}

// TestRunWithServer checks the wiring with the real GitLab client:
// base URL, project path encoding, authentication and pagination.
func TestRunWithServer(t *testing.T) {
	tests := []struct {
		name      string
		token     string
		wantToken string
	}{
		{name: "authenticated", token: "secret", wantToken: "secret"},
		{name: "anonymous", token: "", wantToken: ""},
	}

	pages := []string{
		`[{"tag_name": "v1.1.0", "name": "Release 1.1.0", "released_at": "2024-02-01T10:00:00Z", "_links": {"self": "https://gitlab.example.com/group/sub/app/-/releases/v1.1.0"}}]`,
		`[{"tag_name": "v1.0.0", "name": "Release 1.0.0", "released_at": "2024-01-01T10:00:00Z"}]`,
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotPaths, gotTokens, gotUserAgents []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPaths = append(gotPaths, r.URL.EscapedPath())
				gotUserAgents = append(gotUserAgents, r.Header.Get("User-Agent"))
				gotTokens = append(gotTokens, r.Header.Get("PRIVATE-TOKEN"))

				if r.URL.Query().Get("include_html_description") != "true" {
					t.Errorf("include_html_description = %q, want true", r.URL.Query().Get("include_html_description"))
				}

				page, _ := strconv.Atoi(r.URL.Query().Get("page"))
				if page < 1 || page > len(pages) {
					t.Errorf("unexpected page %d", page)
					w.WriteHeader(http.StatusNotFound)
					return
				}
				if page < len(pages) {
					w.Header().Set("X-Next-Page", strconv.Itoa(page+1))
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(pages[page-1]))
			}))
			defer server.Close()

			for _, e := range []string{"GITLAB_TOKEN", "CI_SERVER_URL", "CI_PROJECT_PATH"} {
				t.Setenv(e, "")
			}

			g, err := New(map[string]any{
				"owner":      "group/sub",
				"repository": "app",
				"url":        server.URL,
				"token":      tc.token,
			})
			if err != nil {
				t.Fatalf("New() unexpected error: %v", err)
			}

			got, err := g.Run()
			if err != nil {
				t.Fatalf("Run() unexpected error: %v", err)
			}

			var gotTags []string
			for _, c := range got {
				gotTags = append(gotTags, c.Tag)
			}
			if want := []string{"v1.1.0", "v1.0.0"}; !reflect.DeepEqual(gotTags, want) {
				t.Errorf("tags = %v, want %v", gotTags, want)
			}

			wantPath := "/api/v4/projects/group%2Fsub%2Fapp/releases"
			for _, p := range gotPaths {
				if p != wantPath {
					t.Errorf("path = %q, want %q", p, wantPath)
				}
			}
			for _, token := range gotTokens {
				if token != tc.wantToken {
					t.Errorf("PRIVATE-TOKEN = %q, want %q", token, tc.wantToken)
				}
			}
			for _, ua := range gotUserAgents {
				if want := releasepostversion.UserAgent(); ua != want {
					t.Errorf("User-Agent = %q, want %q", ua, want)
				}
			}
		})
	}
}

// TestRunTimeout checks that a GitLab API request which never gets an answer
// fails once the request timeout is reached instead of blocking forever.
func TestRunTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	for _, e := range []string{"GITLAB_TOKEN", "CI_SERVER_URL", "CI_PROJECT_PATH"} {
		t.Setenv(e, "")
	}

	g, err := New(map[string]any{"owner": "group", "repository": "app", "url": server.URL})
	if err != nil {
		t.Fatalf("New() unexpected error: %v", err)
	}
	if g.timeout != requestTimeout {
		t.Errorf("timeout = %v, want %v", g.timeout, requestTimeout)
	}
	g.timeout = 50 * time.Millisecond

	done := make(chan error, 1)
	go func() {
		_, err := g.Run()
		done <- err
	}()

	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Run() error = %v, want %v", err, context.DeadlineExceeded)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run() didn't return once the request timed out")
	}
}

package gitea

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

	gitea "gitea.dev/sdk"
	"github.com/updatecli/releasepost/internal/core/changelog"
	releasepostversion "github.com/updatecli/releasepost/internal/core/version"
	"github.com/updatecli/releasepost/internal/plugins/release"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

var (
	errList = errors.New("list failed")

	day1 = time.Date(2024, 1, 1, 10, 0, 0, 0, time.UTC)
	day2 = time.Date(2024, 1, 2, 10, 0, 0, 0, time.UTC)
	day3 = time.Date(2024, 1, 3, 10, 0, 0, 0, time.UTC)
	day4 = time.Date(2024, 1, 4, 10, 0, 0, 0, time.UTC)

	// mixedReleases is deliberately not sorted, Run sorts it newest first.
	mixedReleases = [][]*gitea.Release{{
		{TagName: "v1.0.0", PublishedAt: day1},
		{TagName: "v1.2.0", PublishedAt: day4, IsDraft: true},
		{TagName: "v1.1.0", PublishedAt: day2},
		{TagName: "v1.2.0-rc.1", PublishedAt: day3, IsPrerelease: true},
	}}
)

// fakeLister returns scripted pages of releases and records the requested pages.
type fakeLister struct {
	pages [][]*gitea.Release
	// nextPages overrides the next page returned for each page, defaults to the following page.
	nextPages []int
	err       error

	gotOwner, gotRepo string
	gotPages          []int
}

func (f *fakeLister) ListReleases(_ context.Context, owner, repo string, opt gitea.ListReleasesOptions) ([]*gitea.Release, *gitea.Response, error) {
	f.gotOwner, f.gotRepo = owner, repo
	f.gotPages = append(f.gotPages, opt.Page)

	if f.err != nil {
		return nil, nil, f.err
	}

	i := opt.Page - 1
	if i < 0 || i >= len(f.pages) {
		return nil, &gitea.Response{}, nil
	}

	resp := &gitea.Response{}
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
		wantPages   []int
		wantErr     string
	}{
		{
			name:        "stable releases only, newest first",
			lister:      &fakeLister{pages: mixedReleases},
			releaseType: release.Type{Release: true},
			wantTags:    []string{"v1.1.0", "v1.0.0"},
			wantPages:   []int{1},
		},
		{
			name:        "every release type, newest first",
			lister:      &fakeLister{pages: mixedReleases},
			releaseType: release.Type{Release: true, Draft: true, PreRelease: true},
			wantTags:    []string{"v1.2.0", "v1.2.0-rc.1", "v1.1.0", "v1.0.0"},
			wantPages:   []int{1},
		},
		{
			name:        "drafts only",
			lister:      &fakeLister{pages: mixedReleases},
			releaseType: release.Type{Draft: true},
			wantTags:    []string{"v1.2.0"},
			wantPages:   []int{1},
		},
		{
			name:        "latest is the newest stable release",
			lister:      &fakeLister{pages: mixedReleases},
			releaseType: release.Type{Latest: true},
			wantTags:    []string{"v1.1.0"},
			wantPages:   []int{1},
		},
		{
			name:        "version filter excludes non matching tags",
			lister:      &fakeLister{pages: mixedReleases},
			releaseType: release.Type{Release: true},
			filter:      version.Filter{Kind: "semver", Pattern: "~1.0"},
			wantTags:    []string{"v1.0.0"},
			wantPages:   []int{1},
		},
		{
			name: "creation date is used when the publication date is unknown",
			lister: &fakeLister{pages: [][]*gitea.Release{{
				{TagName: "v1", PublishedAt: day1},
				{TagName: "v2", CreatedAt: day2},
			}}},
			releaseType: release.Type{Release: true},
			wantTags:    []string{"v2", "v1"},
			wantPages:   []int{1},
		},
		{
			name: "pages are followed",
			lister: &fakeLister{pages: [][]*gitea.Release{
				{{TagName: "v3", PublishedAt: day3}, {TagName: "v2", PublishedAt: day2}},
				{{TagName: "v1", PublishedAt: day1}},
			}},
			releaseType: release.Type{Release: true},
			wantTags:    []string{"v3", "v2", "v1"},
			wantPages:   []int{1, 2},
		},
		{
			name:        "no release",
			lister:      &fakeLister{pages: [][]*gitea.Release{{}}},
			releaseType: release.Type{Release: true},
			wantPages:   []int{1},
		},
		{
			name:        "list error",
			lister:      &fakeLister{err: errList},
			releaseType: release.Type{Release: true},
			wantErr:     "unable to retrieve Gitea releases: list failed",
			wantPages:   []int{1},
		},
		{
			name: "pagination that does not advance is an error",
			lister: &fakeLister{
				pages:     [][]*gitea.Release{{{TagName: "v1"}}},
				nextPages: []int{1},
			},
			releaseType: release.Type{Release: true},
			wantErr:     "pagination did not advance",
			wantPages:   []int{1},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v, err := tc.filter.Init()
			if err != nil {
				t.Fatalf("initializing version filter: %v", err)
			}

			g := Gitea{
				Spec:   Spec{URL: "https://codeberg.org", Owner: "acme", Repository: "app"},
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
			if tc.lister.gotOwner != "acme" || tc.lister.gotRepo != "app" {
				t.Errorf("repository = %s/%s, want acme/app", tc.lister.gotOwner, tc.lister.gotRepo)
			}
		})
	}
}

func TestToSpec(t *testing.T) {
	tests := []struct {
		name    string
		release *gitea.Release
		want    changelog.Spec
	}{
		{
			name: "every field is mapped",
			release: &gitea.Release{
				TagName:     "v1.1.0",
				Title:       "Release 1.1.0",
				Note:        "Second release",
				HTMLURL:     "https://codeberg.org/acme/app/releases/tag/v1.1.0",
				PublishedAt: day2,
				CreatedAt:   day1,
				Publisher:   &gitea.User{FullName: "Jane Doe", UserName: "jdoe"},
				Attachments: []*gitea.Attachment{
					{Name: "app.tar.gz", Size: 42, Created: day2, DownloadURL: "https://codeberg.org/acme/app/releases/download/v1.1.0/app.tar.gz"},
					nil,
				},
			},
			want: changelog.Spec{
				Assets: []changelog.AssetSpec{
					{Name: "app.tar.gz", Size: 42, CreatedAt: day2, DownloadURL: "https://codeberg.org/acme/app/releases/download/v1.1.0/app.tar.gz"},
				},
				Author:      "Jane Doe (jdoe)",
				Description: "Second release",
				Name:        "Release 1.1.0",
				Tag:         "v1.1.0",
				URL:         "https://codeberg.org/acme/app/releases/tag/v1.1.0",
				PublishedAt: "2024-01-02 10:00:00 +0000 UTC",
			},
		},
		{
			name:    "minimal release",
			release: &gitea.Release{TagName: "v1.0.0"},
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
			name:    "missing url, owner and repository",
			spec:    map[string]any{},
			wantErr: "gitea parameter(s) required: [url,owner,repository]",
		},
		{
			name:    "invalid spec",
			spec:    "not a map",
			wantErr: "expected a map",
		},
		{
			name: "invalid version filter",
			spec: map[string]any{
				"url":           "codeberg.org",
				"owner":         "acme",
				"repository":    "app",
				"versionfilter": map[string]any{"kind": "unknown"},
			},
			wantErr: "initializing version filter",
		},
		{
			name:     "url is normalized and stable releases are the default",
			spec:     map[string]any{"url": "codeberg.org/", "owner": "acme", "repository": "app"},
			wantSpec: Spec{URL: "https://codeberg.org", Owner: "acme", Repository: "app"},
			wantType: release.Type{Release: true},
		},
		{
			name: "explicit values are kept",
			spec: map[string]any{
				"url":        "http://gitea.example.com",
				"owner":      "acme",
				"repository": "app",
				"token":      "secret",
				"typefilter": map[string]any{"draft": true},
			},
			env:      map[string]string{"GITEA_TOKEN": "env-token", "GITEA_URL": "https://env.example.com"},
			wantSpec: Spec{URL: "http://gitea.example.com", Owner: "acme", Repository: "app", Token: "secret", TypeFilter: &release.Type{Draft: true}},
			wantType: release.Type{Draft: true},
		},
		{
			name:     "environment variables are used as fallback",
			spec:     map[string]any{"owner": "acme", "repository": "app"},
			env:      map[string]string{"GITEA_TOKEN": "env-token", "GITEA_URL": "gitea.example.com"},
			wantSpec: Spec{URL: "https://gitea.example.com", Owner: "acme", Repository: "app", Token: "env-token"},
			wantType: release.Type{Release: true},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, e := range []string{"GITEA_TOKEN", "GITEA_URL"} {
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

// TestRunWithServer checks the wiring with the real Gitea client:
// base URL, authentication and pagination.
func TestRunWithServer(t *testing.T) {
	tests := []struct {
		name     string
		token    string
		wantAuth string
	}{
		{name: "authenticated", token: "secret", wantAuth: "token secret"},
		{name: "anonymous", token: "", wantAuth: ""},
	}

	pages := []string{
		`[{"tag_name": "v1.1.0", "name": "Release 1.1.0", "published_at": "2024-01-02T10:00:00Z"}]`,
		`[{"tag_name": "v1.0.0", "name": "Release 1.0.0", "published_at": "2024-01-01T10:00:00Z"}]`,
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotAuths, gotUserAgents []string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotUserAgents = append(gotUserAgents, r.Header.Get("User-Agent"))
				if r.URL.Path == "/api/v1/version" {
					_, _ = w.Write([]byte(`{"version": "1.22.0"}`))
					return
				}
				if r.URL.Path != "/api/v1/repos/acme/app/releases" {
					t.Errorf("unexpected path %q", r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
					return
				}
				gotAuths = append(gotAuths, r.Header.Get("Authorization"))

				page, _ := strconv.Atoi(r.URL.Query().Get("page"))
				if page < 1 || page > len(pages) {
					t.Errorf("unexpected page %d", page)
					w.WriteHeader(http.StatusNotFound)
					return
				}
				if page < len(pages) {
					w.Header().Set("Link", `<`+"http://"+r.Host+r.URL.Path+`?page=`+strconv.Itoa(page+1)+`>; rel="next"`)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(pages[page-1]))
			}))
			defer server.Close()

			for _, e := range []string{"GITEA_TOKEN", "GITEA_URL"} {
				t.Setenv(e, "")
			}

			g, err := New(map[string]any{
				"url":        server.URL,
				"owner":      "acme",
				"repository": "app",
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
			if len(gotAuths) != len(pages) {
				t.Errorf("requests = %d, want %d", len(gotAuths), len(pages))
			}
			for _, auth := range gotAuths {
				if auth != tc.wantAuth {
					t.Errorf("Authorization = %q, want %q", auth, tc.wantAuth)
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

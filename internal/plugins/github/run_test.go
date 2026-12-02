package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	gh "github.com/google/go-github/v93/github"
	"github.com/updatecli/releasepost/internal/core/changelog"
	"github.com/updatecli/releasepost/internal/plugins/release"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

const (
	// releasesPath is the path of the list releases endpoint of the test repository.
	releasesPath = "repos/acme/app/releases"
	// latestPath is the path of the latest release endpoint of the test repository.
	latestPath = releasesPath + "/latest"
)

var (
	// mixedReleases isn't ordered by creation time, as GitHub doesn't document the order.
	mixedReleases = []*gh.RepositoryRelease{
		{TagName: "v1.1.0", CreatedAt: day(3)},
		{TagName: "v1.0.0", CreatedAt: day(1)},
		{TagName: "nightly", CreatedAt: day(5)},
		{TagName: "v1.1.0-rc.1", CreatedAt: day(2), Prerelease: true},
		{TagName: "v1.2.0-draft", CreatedAt: day(4), Draft: true},
	}

	octocat = &gh.User{Login: new("octocat"), Type: new("User")}
	bot     = &gh.User{Login: new("github-actions[bot]"), Type: new("Bot")}
)

// day returns a timestamp on the given day of January 2024.
func day(d int) gh.Timestamp {
	return gh.Timestamp{Time: time.Date(2024, 1, d, 3, 4, 5, 0, time.UTC)}
}

// fakeAPI serves the GitHub REST API endpoints used by releasepost,
// as a GitHub Enterprise Server so the client can target it.
type fakeAPI struct {
	// releases is served by the list releases endpoint.
	releases []*gh.RepositoryRelease
	// pageSize overrides the page size requested by the client, like a server cap.
	pageSize int
	// latest is served by the latest release endpoint, which returns 404 when nil.
	latest *gh.RepositoryRelease
	// users maps a login to its name, an unknown login returns 404.
	users map[string]string
	// listFailures are the status codes returned by the list releases endpoint before it succeeds.
	listFailures []int
	// rateLimited answers every request with a rate limit error.
	rateLimited bool

	mu sync.Mutex
	// requests records the path, relative to the API root, of every request.
	requests []string
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	path := strings.TrimPrefix(r.URL.Path, "/api/v3/")
	f.requests = append(f.requests, path)

	w.Header().Set("X-RateLimit-Limit", "5000")
	w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(day(10).Unix(), 10))

	if f.rateLimited {
		w.Header().Set("X-RateLimit-Remaining", "0")
		writeJSON(w, http.StatusForbidden, map[string]string{"message": "API rate limit exceeded"})
		return
	}
	w.Header().Set("X-RateLimit-Remaining", "4999")

	switch {
	case path == releasesPath:
		if len(f.listFailures) > 0 {
			code := f.listFailures[0]
			f.listFailures = f.listFailures[1:]
			writeJSON(w, code, map[string]string{"message": http.StatusText(code)})
			return
		}
		f.serveReleases(w, r)

	case path == latestPath:
		if f.latest == nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
			return
		}
		writeJSON(w, http.StatusOK, f.latest)

	case strings.HasPrefix(path, "users/"):
		login := strings.TrimPrefix(path, "users/")
		name, ok := f.users[login]
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
			return
		}
		writeJSON(w, http.StatusOK, gh.User{Login: new(login), Name: new(name)})

	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
	}
}

// serveReleases serves a page of releases, with a Link header to the next one.
func (f *fakeAPI) serveReleases(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page == 0 {
		page = 1
	}
	size, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if f.pageSize > 0 {
		size = f.pageSize
	}

	start := min((page-1)*size, len(f.releases))
	end := min(start+size, len(f.releases))
	if end < len(f.releases) {
		w.Header().Set("Link", fmt.Sprintf(`<http://%s%s?page=%d>; rel="next"`, r.Host, r.URL.Path, page+1))
	}

	writeJSON(w, http.StatusOK, f.releases[start:end])
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// count returns the number of requests made to path.
func (f *fakeAPI) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	n := 0
	for _, p := range f.requests {
		if p == path {
			n++
		}
	}
	return n
}

// newTestGithub returns a Github using the fake API.
func newTestGithub(t *testing.T, api *fakeAPI, token string, releaseType ReleaseType, filter version.Filter) *Github {
	t.Helper()

	server := httptest.NewServer(api)
	t.Cleanup(server.Close)

	client, err := newClient(server.URL, token)
	if err != nil {
		t.Fatalf("newClient() unexpected error: %v", err)
	}

	f, err := filter.Init()
	if err != nil {
		t.Fatalf("initializing version filter: %v", err)
	}

	return &Github{
		Spec: Spec{
			Owner:      "acme",
			Repository: "app",
			URL:        server.URL,
			Token:      token,
		},
		client:      client,
		filter:      release.Filter{Type: releaseType, Version: f},
		authorNames: map[string]string{},
	}
}

// noRetryDelay removes the delay between retries for the test duration.
func noRetryDelay(t *testing.T) {
	t.Helper()
	delay := retryDelay
	retryDelay = 0
	t.Cleanup(func() { retryDelay = delay })
}

func tags(releases []*gh.RepositoryRelease) []string {
	got := []string{}
	for _, r := range releases {
		got = append(got, r.TagName)
	}
	return got
}

func TestSearchReleases(t *testing.T) {
	tests := []struct {
		name        string
		api         *fakeAPI
		token       string
		releaseType ReleaseType
		filter      version.Filter
		want        []string
		// wantRequests maps an endpoint path to its expected number of requests.
		wantRequests map[string]int
		wantErr      string
	}{
		{
			name:         "stable releases only, newest first",
			api:          &fakeAPI{releases: mixedReleases},
			releaseType:  ReleaseType{Release: true},
			want:         []string{"nightly", "v1.1.0", "v1.0.0"},
			wantRequests: map[string]int{releasesPath: 1, latestPath: 0},
		},
		{
			name:        "drafts only",
			api:         &fakeAPI{releases: mixedReleases},
			releaseType: ReleaseType{Draft: true},
			want:        []string{"v1.2.0-draft"},
		},
		{
			name:        "pre-releases only",
			api:         &fakeAPI{releases: mixedReleases},
			releaseType: ReleaseType{PreRelease: true},
			want:        []string{"v1.1.0-rc.1"},
		},
		{
			name:        "every release type",
			api:         &fakeAPI{releases: mixedReleases},
			releaseType: ReleaseType{Release: true, Draft: true, PreRelease: true},
			want:        []string{"nightly", "v1.2.0-draft", "v1.1.0", "v1.1.0-rc.1", "v1.0.0"},
		},
		{
			name:        "version filter",
			api:         &fakeAPI{releases: mixedReleases},
			releaseType: ReleaseType{Release: true},
			filter:      version.Filter{Kind: "semver"},
			want:        []string{"v1.1.0", "v1.0.0"},
		},
		{
			name:         "releases are retrieved page by page",
			api:          &fakeAPI{releases: mixedReleases, pageSize: 2},
			releaseType:  ReleaseType{Release: true, Draft: true, PreRelease: true},
			want:         []string{"nightly", "v1.2.0-draft", "v1.1.0", "v1.1.0-rc.1", "v1.0.0"},
			wantRequests: map[string]int{releasesPath: 3},
		},
		{
			name:         "no release",
			api:          &fakeAPI{},
			releaseType:  ReleaseType{Release: true},
			want:         []string{},
			wantRequests: map[string]int{releasesPath: 1},
		},
		{
			name:         "latest release only",
			api:          &fakeAPI{releases: mixedReleases, latest: mixedReleases[0]},
			releaseType:  ReleaseType{Latest: true},
			want:         []string{"v1.1.0"},
			wantRequests: map[string]int{releasesPath: 0, latestPath: 1},
		},
		{
			name:        "latest release not matching the version filter",
			api:         &fakeAPI{latest: mixedReleases[2]},
			releaseType: ReleaseType{Latest: true},
			filter:      version.Filter{Kind: "semver"},
			want:        []string{},
		},
		{
			name:         "no latest release",
			api:          &fakeAPI{},
			releaseType:  ReleaseType{Latest: true},
			want:         []string{},
			wantRequests: map[string]int{latestPath: 1},
		},
		{
			name:         "transient errors are retried",
			api:          &fakeAPI{releases: mixedReleases, listFailures: []int{http.StatusBadGateway, http.StatusGatewayTimeout}},
			releaseType:  ReleaseType{Release: true},
			want:         []string{"nightly", "v1.1.0", "v1.0.0"},
			wantRequests: map[string]int{releasesPath: 3},
		},
		{
			name: "transient errors are retried a limited number of times",
			api: &fakeAPI{releases: mixedReleases, listFailures: []int{
				http.StatusBadGateway, http.StatusBadGateway, http.StatusServiceUnavailable,
			}},
			releaseType:  ReleaseType{Release: true},
			wantRequests: map[string]int{releasesPath: 3},
			wantErr:      "503",
		},
		{
			name:         "other errors are not retried",
			api:          &fakeAPI{releases: mixedReleases, listFailures: []int{http.StatusInternalServerError}},
			releaseType:  ReleaseType{Release: true},
			wantRequests: map[string]int{releasesPath: 1},
			wantErr:      "500",
		},
		{
			name:        "anonymous rate limit errors suggest a token",
			api:         &fakeAPI{rateLimited: true},
			releaseType: ReleaseType{Release: true},
			wantErr:     "set the GITHUB_TOKEN environment variable",
		},
		{
			name:        "latest release rate limit errors suggest a token",
			api:         &fakeAPI{rateLimited: true},
			releaseType: ReleaseType{Latest: true},
			wantErr:     "set the GITHUB_TOKEN environment variable",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			noRetryDelay(t)

			api := tc.api
			g := newTestGithub(t, api, tc.token, tc.releaseType, tc.filter)

			got, err := g.searchReleases(t.Context())
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("searchReleases() error = %v, want it to contain %q", err, tc.wantErr)
				}
			} else {
				if err != nil {
					t.Fatalf("searchReleases() unexpected error: %v", err)
				}
				if !reflect.DeepEqual(tags(got), tc.want) {
					t.Errorf("searchReleases() = %v, want %v", tags(got), tc.want)
				}
			}

			for path, want := range tc.wantRequests {
				if got := api.count(path); got != want {
					t.Errorf("requests to %s = %d, want %d", path, got, want)
				}
			}
		})
	}
}

func TestAPIError(t *testing.T) {
	tests := []struct {
		name     string
		token    string
		wantHint bool
	}{
		{name: "anonymous", wantHint: true},
		{name: "with a token", token: "secret"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := newTestGithub(t, &fakeAPI{rateLimited: true}, tc.token, ReleaseType{Release: true}, version.Filter{})

			_, err := g.searchReleases(t.Context())
			if err == nil {
				t.Fatal("searchReleases() error = nil, want a rate limit error")
			}
			if got := strings.Contains(err.Error(), "GITHUB_TOKEN"); got != tc.wantHint {
				t.Errorf("searchReleases() error = %q, hint = %v, want %v", err, got, tc.wantHint)
			}
		})
	}
}

func TestRun(t *testing.T) {
	published := day(6)
	updated := day(7)

	withNotes := &gh.RepositoryRelease{
		TagName:     "v1.1.0",
		Name:        new("Release 1.1.0"),
		Body:        new("notes"),
		BodyHTML:    new("<p>notes</p>"),
		CreatedAt:   day(3),
		PublishedAt: &published,
		UpdatedAt:   &updated,
		HTMLURL:     "https://github.com/acme/app/releases/tag/v1.1.0",
		Author:      octocat,
		Assets: []*gh.ReleaseAsset{
			{
				ID:                 new(int64(1)),
				Name:               new("app.tar.gz"),
				ContentType:        new("application/gzip"),
				BrowserDownloadURL: new("https://github.com/acme/app/releases/download/v1.1.0/app.tar.gz"),
				Size:               new(42),
				CreatedAt:          new(day(3)),
				UpdatedAt:          new(day(4)),
			},
			{
				ID:                 new(int64(2)),
				Name:               new("checksums.txt"),
				ContentType:        new("text/plain"),
				BrowserDownloadURL: new("https://github.com/acme/app/releases/download/v1.1.0/checksums.txt"),
				Size:               new(7),
				CreatedAt:          new(day(3)),
				UpdatedAt:          new(day(3)),
			},
		},
	}
	sameAuthor := &gh.RepositoryRelease{TagName: "v1.0.0", CreatedAt: day(2), Author: octocat}
	byBot := &gh.RepositoryRelease{TagName: "v0.9.0", CreatedAt: day(1), Author: bot}
	noAuthor := &gh.RepositoryRelease{TagName: "v0.8.0", CreatedAt: day(0)}

	wantWithNotes := changelog.Spec{
		Author: "The Octocat (octocat)",
		Assets: []changelog.AssetSpec{
			{
				CreatedAt:   day(3).Time,
				ContentType: "text/plain",
				DownloadURL: "https://github.com/acme/app/releases/download/v1.1.0/checksums.txt",
				Name:        "checksums.txt",
				UpdatedAt:   "2024-01-03T03:04:05Z",
				Size:        7,
			},
			{
				CreatedAt:   day(3).Time,
				ContentType: "application/gzip",
				DownloadURL: "https://github.com/acme/app/releases/download/v1.1.0/app.tar.gz",
				Name:        "app.tar.gz",
				UpdatedAt:   "2024-01-04T03:04:05Z",
				Size:        42,
			},
		},
		Description:     "notes",
		DescriptionHTML: "<p>notes</p>",
		PublishedAt:     "2024-01-06 03:04:05 +0000 UTC",
		Name:            "Release 1.1.0",
		Tag:             "v1.1.0",
		UpdatedAt:       "2024-01-07 03:04:05 +0000 UTC",
		URL:             "https://github.com/acme/app/releases/tag/v1.1.0",
	}

	tests := []struct {
		name string
		api  *fakeAPI
		want []changelog.Spec
		// wantUserRequests is the expected number of requests to the users endpoint.
		wantUserRequests int
	}{
		{
			name: "releases are converted, author names are retrieved once",
			api: &fakeAPI{
				releases: []*gh.RepositoryRelease{byBot, withNotes, noAuthor, sameAuthor},
				users:    map[string]string{"octocat": "The Octocat"},
			},
			want: []changelog.Spec{
				wantWithNotes,
				{Author: "The Octocat (octocat)", Assets: []changelog.AssetSpec{}, Tag: "v1.0.0"},
				{Author: "github-actions[bot]", Assets: []changelog.AssetSpec{}, Tag: "v0.9.0"},
				{Assets: []changelog.AssetSpec{}, Tag: "v0.8.0"},
			},
			wantUserRequests: 1,
		},
		{
			name: "the login is used when the user name can't be retrieved",
			api:  &fakeAPI{releases: []*gh.RepositoryRelease{sameAuthor}},
			want: []changelog.Spec{
				{Author: "octocat", Assets: []changelog.AssetSpec{}, Tag: "v1.0.0"},
			},
			wantUserRequests: 1,
		},
		{
			name: "no release",
			api:  &fakeAPI{},
			want: []changelog.Spec{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			api := tc.api
			g := newTestGithub(t, api, "secret", ReleaseType{Release: true}, version.Filter{})

			got, err := g.Run()
			if err != nil {
				t.Fatalf("Run() unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Run() =\n%+v\nwant\n%+v", got, tc.want)
			}

			users := 0
			for _, p := range api.requests {
				if strings.HasPrefix(p, "users/") {
					users++
				}
			}
			if users != tc.wantUserRequests {
				t.Errorf("requests to users = %d, want %d", users, tc.wantUserRequests)
			}
		})
	}
}

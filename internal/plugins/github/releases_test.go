package github

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/updatecli/releasepost/internal/core/changelog"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

var (
	publishedAt = time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	updatedAt   = time.Date(2024, 1, 3, 3, 4, 5, 0, time.UTC)

	// mixedReleases is a single page, ordered from oldest to newest as GitHub returns it.
	mixedReleases = []repositoryRelease{{
		Edges: []releaseEdge{
			{Node: releaseNode{ID: "id-v1.0.0", TagName: "v1.0.0"}},
			{Node: releaseNode{ID: "id-v1.1.0-rc.1", TagName: "v1.1.0-rc.1", IsPrerelease: true}},
			{Node: releaseNode{ID: "id-v1.1.0", TagName: "v1.1.0", IsLatest: true}},
			{Node: releaseNode{ID: "id-v1.2.0-draft", TagName: "v1.2.0-draft", IsDraft: true}},
			{Node: releaseNode{ID: "id-nightly", TagName: "nightly"}},
		},
	}}
)

func TestSearchReleases(t *testing.T) {
	tests := []struct {
		name        string
		pages       []repositoryRelease
		queryErr    error
		releaseType ReleaseType
		filter      version.Filter
		want        []string
		wantBefore  []string
		wantErr     bool
	}{
		{
			name:        "stable releases only, newest first",
			pages:       mixedReleases,
			releaseType: ReleaseType{Release: true},
			want:        []string{"nightly", "v1.1.0", "v1.0.0"},
			wantBefore:  []string{""},
		},
		{
			name:        "drafts only",
			pages:       mixedReleases,
			releaseType: ReleaseType{Draft: true},
			want:        []string{"v1.2.0-draft"},
			wantBefore:  []string{""},
		},
		{
			name:        "pre-releases only",
			pages:       mixedReleases,
			releaseType: ReleaseType{PreRelease: true},
			want:        []string{"v1.1.0-rc.1"},
			wantBefore:  []string{""},
		},
		{
			name:        "every release type",
			pages:       mixedReleases,
			releaseType: ReleaseType{Release: true, Draft: true, PreRelease: true},
			want:        []string{"nightly", "v1.2.0-draft", "v1.1.0", "v1.1.0-rc.1", "v1.0.0"},
			wantBefore:  []string{""},
		},
		{
			name:        "latest release only",
			pages:       mixedReleases,
			releaseType: ReleaseType{Latest: true, Release: true, Draft: true},
			want:        []string{"v1.1.0"},
			wantBefore:  []string{""},
		},
		{
			name: "older pages aren't retrieved once the latest release is found",
			pages: []repositoryRelease{
				{
					PageInfo: PageInfo{HasPreviousPage: true, StartCursor: "cursor-1"},
					Edges: []releaseEdge{
						{Node: releaseNode{ID: "id-v3", TagName: "v3", IsLatest: true}},
						{Node: releaseNode{ID: "id-v4-rc.1", TagName: "v4-rc.1", IsPrerelease: true}},
					},
				},
				{
					Edges: []releaseEdge{{Node: releaseNode{ID: "id-v2", TagName: "v2"}}},
				},
			},
			releaseType: ReleaseType{Latest: true},
			want:        []string{"v3"},
			wantBefore:  []string{""},
		},
		{
			name: "pages are followed until the latest release is found",
			pages: []repositoryRelease{
				{
					PageInfo: PageInfo{HasPreviousPage: true, StartCursor: "cursor-1"},
					Edges:    []releaseEdge{{Node: releaseNode{ID: "id-v4-rc.1", TagName: "v4-rc.1", IsPrerelease: true}}},
				},
				{
					Edges: []releaseEdge{{Node: releaseNode{ID: "id-v3", TagName: "v3", IsLatest: true}}},
				},
			},
			releaseType: ReleaseType{Latest: true},
			want:        []string{"v3"},
			wantBefore:  []string{"", "cursor-1"},
		},
		{
			name:        "version filter excludes non matching tags",
			pages:       mixedReleases,
			releaseType: ReleaseType{Release: true},
			filter:      version.Filter{Kind: "semver", Pattern: "~1.0"},
			want:        []string{"v1.0.0"},
			wantBefore:  []string{""},
		},
		{
			name: "pages are followed with the start cursor",
			pages: []repositoryRelease{
				{
					PageInfo: PageInfo{HasPreviousPage: true, StartCursor: "cursor-1"},
					Edges: []releaseEdge{
						{Node: releaseNode{ID: "id-v3", TagName: "v3"}},
						{Node: releaseNode{ID: "id-v4", TagName: "v4"}},
					},
				},
				{
					PageInfo: PageInfo{HasPreviousPage: true, StartCursor: "cursor-2"},
					Edges:    []releaseEdge{{Node: releaseNode{ID: "id-v2", TagName: "v2"}}},
				},
				{
					Edges: []releaseEdge{{Node: releaseNode{ID: "id-v1", TagName: "v1"}}},
				},
			},
			releaseType: ReleaseType{Release: true},
			want:        []string{"v4", "v3", "v2", "v1"},
			wantBefore:  []string{"", "cursor-1", "cursor-2"},
		},
		{
			name:        "no release",
			pages:       []repositoryRelease{{}},
			releaseType: ReleaseType{Release: true},
			want:        nil,
			wantBefore:  []string{""},
		},
		{
			name:        "query error",
			queryErr:    errQuery,
			releaseType: ReleaseType{Release: true},
			wantErr:     true,
			wantBefore:  []string{""},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeClient{releasePages: tc.pages, releasesErr: tc.queryErr}
			g := newTestGithub(t, client, tc.releaseType, tc.filter)

			releases, err := g.searchReleases()
			if (err != nil) != tc.wantErr {
				t.Fatalf("searchReleases() error = %v, wantErr %v", err, tc.wantErr)
			}
			var got []string
			for _, r := range releases {
				got = append(got, r.TagName)
			}
			if !tc.wantErr && !reflect.DeepEqual(got, tc.want) {
				t.Errorf("searchReleases() = %v, want %v", got, tc.want)
			}
			if gotBefore := client.beforeCursors("releases"); !reflect.DeepEqual(gotBefore, tc.wantBefore) {
				t.Errorf("before cursors = %q, want %q", gotBefore, tc.wantBefore)
			}
		})
	}
}

func TestGetReleaseAssets(t *testing.T) {
	asset := func(name string) releaseAssetEdge {
		return releaseAssetEdge{Node: releaseAssetNode{Name: name}}
	}

	tests := []struct {
		name       string
		pages      []releaseAssetsConnection
		queryErr   error
		want       []string
		wantBefore []string
		wantErr    bool
	}{
		{
			name:       "no asset",
			want:       []string{},
			wantBefore: []string{""},
		},
		{
			name: "assets are returned in reverse order across pages",
			pages: []releaseAssetsConnection{
				{
					PageInfo: PageInfo{HasPreviousPage: true, StartCursor: "cursor-1"},
					Edges:    []releaseAssetEdge{asset("c"), asset("d")},
				},
				{
					Edges: []releaseAssetEdge{asset("a"), asset("b")},
				},
			},
			want:       []string{"d", "c", "b", "a"},
			wantBefore: []string{"", "cursor-1"},
		},
		{
			name:       "query error",
			queryErr:   errQuery,
			wantErr:    true,
			wantBefore: []string{""},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeClient{
				assetPages: map[string][]releaseAssetsConnection{"id-v1.0.0": tc.pages},
				assetsErr:  tc.queryErr,
			}
			g := newTestGithub(t, client, ReleaseType{Release: true}, version.Filter{})

			assets, err := g.getReleaseAssets(releaseNode{ID: "id-v1.0.0", TagName: "v1.0.0"})
			if (err != nil) != tc.wantErr {
				t.Fatalf("getReleaseAssets() error = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr {
				got := []string{}
				for _, a := range assets {
					got = append(got, a.Name)
				}
				if !reflect.DeepEqual(got, tc.want) {
					t.Errorf("getReleaseAssets() = %v, want %v", got, tc.want)
				}
			}
			if gotBefore := client.beforeCursors("assets"); !reflect.DeepEqual(gotBefore, tc.wantBefore) {
				t.Errorf("before cursors = %q, want %q", gotBefore, tc.wantBefore)
			}
		})
	}
}

func TestChangelog(t *testing.T) {
	release := queriedRelease{
		Author:          user{Name: "Jane Doe", Login: "jdoe"},
		Description:     "description",
		DescriptionHTML: "<p>description</p>",
		PublishedAt:     publishedAt,
		Name:            "Release 1.0.0",
		TagName:         "v1.0.0",
		Url:             "https://github.com/acme/app/releases/tag/v1.0.0",
		UpdatedAt:       updatedAt,
	}

	assetNode := releaseAssetNode{
		CreatedAt:   publishedAt,
		ContentType: "application/gzip",
		DownloadURL: "https://github.com/acme/app/releases/download/v1.0.0/app.tar.gz",
		Name:        "app.tar.gz",
		UpdatedAt:   "2024-01-03T03:04:05Z",
		Size:        42,
	}

	tests := []struct {
		name         string
		releases     map[string]queriedRelease
		assets       []releaseAssetsConnection
		changelogErr error
		assetsErr    error
		want         *changelog.Spec
		wantErr      string
	}{
		{
			name:     "release with assets",
			releases: map[string]queriedRelease{"id-v1.0.0": release},
			assets:   []releaseAssetsConnection{{Edges: []releaseAssetEdge{{Node: assetNode}}}},
			want: &changelog.Spec{
				Author: "Jane Doe (jdoe)",
				Assets: []changelog.AssetSpec{{
					CreatedAt:   assetNode.CreatedAt,
					ContentType: assetNode.ContentType,
					DownloadURL: assetNode.DownloadURL,
					Name:        assetNode.Name,
					UpdatedAt:   assetNode.UpdatedAt,
					Size:        assetNode.Size,
				}},
				Description:     "description",
				DescriptionHTML: "<p>description</p>",
				PublishedAt:     publishedAt.String(),
				Name:            "Release 1.0.0",
				Tag:             "v1.0.0",
				UpdatedAt:       updatedAt.String(),
				URL:             "https://github.com/acme/app/releases/tag/v1.0.0",
			},
		},
		{
			name:     "release without asset",
			releases: map[string]queriedRelease{"id-v1.0.0": release},
			want: &changelog.Spec{
				Author:          "Jane Doe (jdoe)",
				Assets:          []changelog.AssetSpec{},
				Description:     "description",
				DescriptionHTML: "<p>description</p>",
				PublishedAt:     publishedAt.String(),
				Name:            "Release 1.0.0",
				Tag:             "v1.0.0",
				UpdatedAt:       updatedAt.String(),
				URL:             "https://github.com/acme/app/releases/tag/v1.0.0",
			},
		},
		{
			name:     "missing release",
			releases: map[string]queriedRelease{},
			wantErr:  `no GitHub Release found for v1.0.0 on "https://github.com/acme/app"`,
		},
		{
			name:         "release query error",
			changelogErr: errQuery,
			wantErr:      errQuery.Error(),
		},
		{
			name:      "assets query error",
			releases:  map[string]queriedRelease{"id-v1.0.0": release},
			assetsErr: errQuery,
			wantErr:   `unable to retrieve assets for v1.0.0 on "https://github.com/acme/app": ` + errQuery.Error(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeClient{
				releases:     tc.releases,
				changelogErr: tc.changelogErr,
				assetPages:   map[string][]releaseAssetsConnection{"id-v1.0.0": tc.assets},
				assetsErr:    tc.assetsErr,
			}
			g := newTestGithub(t, client, ReleaseType{Release: true}, version.Filter{})

			got, err := g.changelog(releaseNode{ID: "id-v1.0.0", TagName: "v1.0.0"})
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("changelog() error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("changelog() unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("changelog() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestRun(t *testing.T) {
	release := func(tag string) queriedRelease {
		return queriedRelease{
			Name:    "Release " + tag,
			TagName: tag,
			Url:     "https://github.com/acme/app/releases/tag/" + tag,
		}
	}

	tests := []struct {
		name        string
		pages       []repositoryRelease
		releasesErr error
		releases    map[string]queriedRelease
		wantTags    []string
		wantErr     bool
	}{
		{
			name:     "every release has a changelog",
			pages:    mixedReleases,
			releases: map[string]queriedRelease{"id-nightly": release("nightly"), "id-v1.1.0": release("v1.1.0"), "id-v1.0.0": release("v1.0.0")},
			wantTags: []string{"nightly", "v1.1.0", "v1.0.0"},
		},
		{
			name:     "release without changelog is skipped",
			pages:    mixedReleases,
			releases: map[string]queriedRelease{"id-v1.1.0": release("v1.1.0")},
			wantTags: []string{"v1.1.0"},
		},
		{
			name:     "no release",
			pages:    []repositoryRelease{{}},
			wantTags: nil,
		},
		{
			name:        "search error",
			releasesErr: errors.New("boom"),
			wantErr:     true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := &fakeClient{
				releasePages: tc.pages,
				releasesErr:  tc.releasesErr,
				releases:     tc.releases,
			}
			g := newTestGithub(t, client, ReleaseType{Release: true}, version.Filter{})

			got, err := g.Run()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Run() error = %v, wantErr %v", err, tc.wantErr)
			}

			var gotTags []string
			for _, c := range got {
				gotTags = append(gotTags, c.Tag)
			}
			if !reflect.DeepEqual(gotTags, tc.wantTags) {
				t.Errorf("Run() tags = %v, want %v", gotTags, tc.wantTags)
			}
		})
	}
}

// GitHub rejects a query declaring a variable it doesn't use,
// so the queries retrieving a release by ID must only send the variables they use.
func TestReleaseQueryVariables(t *testing.T) {
	client := &fakeClient{
		releases: map[string]queriedRelease{"id-v1.0.0": {TagName: "v1.0.0", Url: "https://github.com/acme/app/releases/tag/v1.0.0"}},
	}
	g := newTestGithub(t, client, ReleaseType{Release: true}, version.Filter{})

	if _, err := g.changelog(releaseNode{ID: "id-v1.0.0", TagName: "v1.0.0"}); err != nil {
		t.Fatalf("changelog() unexpected error: %v", err)
	}

	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{name: "release", query: "changelog", want: []string{"id"}},
		{name: "release assets", query: "assets", want: []string{"before", "id"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			calls := client.calls[tc.query]
			if len(calls) != 1 {
				t.Fatalf("got %d %s queries, want 1", len(calls), tc.query)
			}
			got := slices.Sorted(maps.Keys(calls[0]))
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("variables = %v, want %v", got, tc.want)
			}
			if id := idOf(calls[0]); id != "id-v1.0.0" {
				t.Errorf("id = %q, want %q", id, "id-v1.0.0")
			}
		})
	}
}

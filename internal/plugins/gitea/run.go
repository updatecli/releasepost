package gitea

import (
	"context"
	"fmt"
	"sort"
	"time"

	gitea "gitea.dev/sdk"
	"github.com/updatecli/releasepost/internal/core/changelog"
	"github.com/updatecli/releasepost/internal/plugins/release"
)

const (
	// pageSize is the number of releases requested per page.
	// Servers cap it with their MAX_RESPONSE_ITEMS setting, 50 by default.
	pageSize = 50
	// pageTimeout is the maximum duration of a single page request.
	pageTimeout = 30 * time.Second
)

/*
Run retrieves the changelogs from the repository releases, newest first.
*/
func (g Gitea) Run() ([]changelog.Spec, error) {
	releases, err := g.listReleases()
	if err != nil {
		return nil, fmt.Errorf("unable to retrieve Gitea releases: %w", err)
	}

	sort.SliceStable(releases, func(i, j int) bool {
		return releaseDate(releases[i]).After(releaseDate(releases[j]))
	})

	// The latest release is the newest one that is neither a draft nor a pre-release,
	// like the Gitea "latest release" API endpoint.
	latest := ""
	for _, r := range releases {
		if !r.IsDraft && !r.IsPrerelease {
			latest = r.TagName
			break
		}
	}

	var changelogs []changelog.Spec
	for _, r := range releases {
		if !g.filter.Match(r.TagName, r.IsDraft, r.IsPrerelease, r.TagName == latest) {
			continue
		}

		fmt.Printf("Release found: %s\n", r.TagName)
		changelogs = append(changelogs, toSpec(r))
	}

	fmt.Printf("%d releases found\n", len(changelogs))

	return changelogs, nil
}

/*
listReleases returns every release of the repository.
*/
func (g Gitea) listReleases() ([]*gitea.Release, error) {
	fmt.Printf("Searching releases from %s/%s on %s\n", g.Spec.Owner, g.Spec.Repository, g.Spec.URL)

	opt := gitea.ListReleasesOptions{
		ListOptions: gitea.ListOptions{Page: 1, PageSize: pageSize},
	}

	var releases []*gitea.Release
	for {
		ctx, cancel := context.WithTimeout(context.Background(), pageTimeout)
		page, resp, err := g.client.ListReleases(ctx, g.Spec.Owner, g.Spec.Repository, opt)
		cancel()
		if err != nil {
			return nil, err
		}

		releases = append(releases, page...)

		// An empty page means there is nothing left, whatever the Link header says.
		if resp == nil || resp.NextPage == 0 || len(page) == 0 {
			return releases, nil
		}
		// A next page that doesn't move forward would loop forever.
		if resp.NextPage <= opt.Page {
			return nil, fmt.Errorf("gitea release pagination did not advance: page %d links to next page %d", opt.Page, resp.NextPage)
		}
		opt.Page = resp.NextPage
	}
}

/*
releaseDate returns the date at which a release became public.
Gitea leaves the publication date empty for releases created without one,
so it falls back to the creation date.
*/
func releaseDate(r *gitea.Release) time.Time {
	if !r.PublishedAt.IsZero() {
		return r.PublishedAt
	}
	return r.CreatedAt
}

/*
toSpec converts a Gitea release into a changelog.
*/
func toSpec(r *gitea.Release) changelog.Spec {
	var assets []changelog.AssetSpec
	for _, a := range r.Attachments {
		if a == nil {
			continue
		}

		assets = append(assets, changelog.AssetSpec{
			CreatedAt:   a.Created,
			DownloadURL: a.DownloadURL,
			Name:        a.Name,
			Size:        int(a.Size),
		})
	}

	spec := changelog.Spec{
		Assets:      assets,
		Description: r.Note,
		Name:        r.Title,
		PublishedAt: release.Date(releaseDate(r)),
		Tag:         r.TagName,
		URL:         r.HTMLURL,
	}

	if r.Publisher != nil {
		spec.Author = release.Author(r.Publisher.FullName, r.Publisher.UserName)
	}

	return spec
}

package gitlab

import (
	"context"
	"fmt"
	"time"

	"github.com/updatecli/releasepost/internal/core/changelog"
	"github.com/updatecli/releasepost/internal/plugins/release"
	gitlab "gitlab.com/gitlab-org/api/client-go"
)

const (
	// pageSize is the number of releases requested per page, the GitLab maximum.
	pageSize = 100
	// requestTimeout is the maximum duration of a GitLab API request,
	// so a stalled connection doesn't block releasepost forever.
	requestTimeout = 60 * time.Second
)

/*
Run retrieves the changelogs from GitLab releases, newest first.
*/
func (g Gitlab) Run() ([]changelog.Spec, error) {
	releases, err := g.listReleases()
	if err != nil {
		return nil, fmt.Errorf("unable to retrieve GitLab releases: %w", err)
	}

	// GitLab doesn't flag a release as latest: it is the newest release
	// that isn't upcoming. Releases are sorted newest first.
	latest := ""
	for _, r := range releases {
		if !r.UpcomingRelease {
			latest = r.TagName
			break
		}
	}

	var changelogs []changelog.Spec
	for _, r := range releases {
		if !g.filter.Match(r.TagName, false, r.UpcomingRelease, r.TagName == latest) {
			continue
		}

		fmt.Printf("Release found: %s\n", r.TagName)
		changelogs = append(changelogs, toSpec(r))
	}

	fmt.Printf("%d releases found\n", len(changelogs))

	return changelogs, nil
}

/*
listReleases returns every release of the project, newest first.
*/
func (g Gitlab) listReleases() ([]*gitlab.Release, error) {
	fmt.Printf("Searching releases from %s/%s on %s\n", g.Spec.Owner, g.Spec.Repository, g.Spec.URL)

	opt := &gitlab.ListReleasesOptions{
		ListOptions:            gitlab.ListOptions{Page: 1, PerPage: pageSize},
		OrderBy:                gitlab.Ptr("released_at"),
		Sort:                   gitlab.Ptr("desc"),
		IncludeHTMLDescription: gitlab.Ptr(true),
	}

	var releases []*gitlab.Release
	for {
		page, resp, err := g.listPage(opt)
		if err != nil {
			return nil, err
		}

		releases = append(releases, page...)

		if resp == nil || resp.NextPage == 0 || len(page) == 0 {
			return releases, nil
		}
		// A next page that doesn't move forward would loop forever.
		if resp.NextPage <= opt.Page {
			return nil, fmt.Errorf("gitlab release pagination did not advance: page %d links to next page %d", opt.Page, resp.NextPage)
		}
		opt.Page = resp.NextPage
	}
}

/*
listPage returns one page of releases, giving up once the request timeout is reached.
*/
func (g Gitlab) listPage(opt *gitlab.ListReleasesOptions) ([]*gitlab.Release, *gitlab.Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), g.timeout)
	defer cancel()

	return g.client.ListReleases(g.Spec.Owner+"/"+g.Spec.Repository, opt, gitlab.WithContext(ctx))
}

/*
toSpec converts a GitLab release into a changelog.
*/
func toSpec(r *gitlab.Release) changelog.Spec {
	var assets []changelog.AssetSpec
	for _, link := range r.Assets.Links {
		if link == nil {
			continue
		}

		downloadURL := link.DirectAssetURL
		if downloadURL == "" {
			downloadURL = link.URL
		}

		assets = append(assets, changelog.AssetSpec{
			Name:        link.Name,
			DownloadURL: downloadURL,
		})
	}

	spec := changelog.Spec{
		Assets:          assets,
		Author:          release.Author(r.Author.Name, r.Author.Username),
		Description:     r.Description,
		DescriptionHTML: r.DescriptionHTML,
		Name:            r.Name,
		Tag:             r.TagName,
		URL:             r.Links.Self,
	}

	if r.ReleasedAt != nil {
		spec.PublishedAt = release.Date(*r.ReleasedAt)
	}

	return spec
}

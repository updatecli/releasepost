package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"

	gh "github.com/google/go-github/v93/github"
	"github.com/updatecli/releasepost/internal/core/changelog"
	"github.com/updatecli/releasepost/internal/plugins/release"
)

const (
	// perPage is the number of releases requested per page.
	// GitHub renders the HTML release notes of every release in a page,
	// so pages of 100 releases, the maximum, take long enough to time out.
	perPage = 50

	// maxRetries is the number of times a request failing with a transient server error is retried.
	maxRetries = 2
)

var (
	// retryDelay is the delay before retrying a request, multiplied by the attempt number.
	retryDelay = 2 * time.Second
)

/*
Run retrieves the changelog from GitHub, newest release first.
*/
func (g Github) Run() ([]changelog.Spec, error) {

	defer func() {
		if g.rateLimit.cost > 0 {
			fmt.Println(g.rateLimit)
		}
	}()

	if g.Spec.Token == "" {
		fmt.Println("No GitHub token: using anonymous access, limited to public repositories and 60 requests per hour")
	}

	ctx := context.Background()

	releases, err := g.searchReleases(ctx)
	if err != nil {
		return nil, fmt.Errorf("unable to retrieve GitHub releases: %w", err)
	}

	changelogs := make([]changelog.Spec, 0, len(releases))
	for _, r := range releases {
		fmt.Printf("Release found: %s\n", r.TagName)
		changelogs = append(changelogs, g.toSpec(ctx, r))
	}

	return changelogs, nil
}

/*
searchReleases returns the releases matching the filter,
ordered by reverse order of created time.
*/
func (g *Github) searchReleases(ctx context.Context) ([]*gh.RepositoryRelease, error) {

	fmt.Printf("Searching releases from %s/%s\n", g.Spec.Owner, g.Spec.Repository)

	// Only one release is flagged as latest, so the other releases aren't needed.
	if g.filter.Type.Latest {
		latest, err := g.latestRelease(ctx)
		if err != nil || latest == nil {
			return nil, err
		}
		if !g.filter.Match(latest.TagName, latest.Draft, latest.Prerelease, true) {
			fmt.Println("0 releases found")
			return nil, nil
		}
		fmt.Println("1 releases found")
		return []*gh.RepositoryRelease{latest}, nil
	}

	var all []*gh.RepositoryRelease
	opts := &gh.ListOptions{PerPage: perPage}
	for {
		page, resp, err := g.listReleases(ctx, opts)
		if err != nil {
			return nil, g.apiError(err)
		}

		all = append(all, page...)

		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}

	// GitHub doesn't document the order of the releases list.
	sort.SliceStable(all, func(i, j int) bool {
		return all[i].CreatedAt.After(all[j].CreatedAt.Time)
	})

	var releases []*gh.RepositoryRelease
	for _, r := range all {
		// The latest flag only matters when the filter retrieves the latest release, handled above.
		if g.filter.Match(r.TagName, r.Draft, r.Prerelease, false) {
			releases = append(releases, r)
		}
	}

	fmt.Printf("%d releases found\n", len(releases))
	return releases, nil
}

/*
listReleases returns a page of releases, retrying transient server errors.
*/
func (g *Github) listReleases(ctx context.Context, opts *gh.ListOptions) ([]*gh.RepositoryRelease, *gh.Response, error) {
	for attempt := 0; ; attempt++ {
		page, resp, err := g.client.Repositories.ListReleases(ctx, g.Spec.Owner, g.Spec.Repository, opts)
		g.rateLimit.addResponse(resp)

		if err == nil || attempt == maxRetries || !isTransient(resp) {
			return page, resp, err
		}

		fmt.Printf("GitHub API request failed, retrying: %v\n", err)
		select {
		case <-ctx.Done():
			return nil, resp, ctx.Err()
		case <-time.After(retryDelay * time.Duration(attempt+1)):
		}
	}
}

/*
isTransient reports whether a response is a server error worth retrying.
*/
func isTransient(resp *gh.Response) bool {
	if resp == nil || resp.Response == nil {
		return false
	}
	switch resp.StatusCode {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

/*
latestRelease returns the release flagged as latest, or nil if there is none.
*/
func (g *Github) latestRelease(ctx context.Context) (*gh.RepositoryRelease, error) {
	latest, resp, err := g.client.Repositories.GetLatestRelease(ctx, g.Spec.Owner, g.Spec.Repository)
	g.rateLimit.addResponse(resp)

	var errResp *gh.ErrorResponse
	if errors.As(err, &errResp) && errResp.Response != nil && errResp.Response.StatusCode == http.StatusNotFound {
		fmt.Println("0 releases found")
		return nil, nil
	}
	if err != nil {
		return nil, g.apiError(err)
	}

	return latest, nil
}

/*
toSpec converts a GitHub release to a changelog.
*/
func (g *Github) toSpec(ctx context.Context, r *gh.RepositoryRelease) changelog.Spec {
	// Newest asset first.
	assets := make([]*gh.ReleaseAsset, len(r.Assets))
	copy(assets, r.Assets)
	sort.SliceStable(assets, func(i, j int) bool {
		return assets[i].GetID() > assets[j].GetID()
	})

	specAssets := make([]changelog.AssetSpec, len(assets))
	for i, a := range assets {
		specAssets[i] = changelog.AssetSpec{
			CreatedAt:   a.GetCreatedAt().UTC(),
			ContentType: a.GetContentType(),
			DownloadURL: a.GetBrowserDownloadURL(),
			Name:        a.GetName(),
			UpdatedAt:   rfc3339(a.UpdatedAt),
			Size:        a.GetSize(),
		}
	}

	return changelog.Spec{
		Author:          g.author(ctx, r.Author),
		Assets:          specAssets,
		Description:     r.GetBody(),
		DescriptionHTML: r.GetBodyHTML(),
		PublishedAt:     release.Date(r.GetPublishedAt().Time),
		Name:            r.GetName(),
		Tag:             r.TagName,
		UpdatedAt:       release.Date(r.GetUpdatedAt().Time),
		URL:             r.HTMLURL,
	}
}

/*
author returns the author of a release formatted with release.Author.
The REST API only returns the login of a user, so the user name is retrieved once per login.
*/
func (g *Github) author(ctx context.Context, u *gh.User) string {
	if u == nil {
		return ""
	}

	login := u.GetLogin()

	// Bots, like github-actions[bot], have no user name.
	if u.GetType() == "Bot" || login == "" {
		return release.Author("", login)
	}

	name, ok := g.authorNames[login]
	if !ok {
		user, resp, err := g.client.Users.Get(ctx, login)
		g.rateLimit.addResponse(resp)
		if err != nil {
			fmt.Printf("unable to retrieve the name of the GitHub user %q: %v\n", login, err)
		} else {
			name = user.GetName()
		}
		g.authorNames[login] = name
	}

	return release.Author(name, login)
}

/*
apiError adds a hint to rate limit errors of anonymous requests.
*/
func (g *Github) apiError(err error) error {
	var rateLimitErr *gh.RateLimitError
	var abuseErr *gh.AbuseRateLimitError
	if g.Spec.Token == "" && (errors.As(err, &rateLimitErr) || errors.As(err, &abuseErr)) {
		return fmt.Errorf("%w: anonymous access is limited to 60 requests per hour, set the GITHUB_TOKEN environment variable to raise the limit", err)
	}
	return err
}

/*
rfc3339 formats a GitHub timestamp like the GitHub API does, or returns an empty string when unknown.
*/
func rfc3339(t *gh.Timestamp) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

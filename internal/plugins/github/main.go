package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"os"

	"github.com/mitchellh/mapstructure"
	"github.com/shurcooL/githubv4"
	"github.com/updatecli/releasepost/internal/plugins/release"
	"golang.org/x/oauth2"
)

const (
	// Names of the variables passed to the GitHub GraphQL queries
	varOwner      = "owner"
	varRepository = "repository"
	varTagName    = "tagName"
	varBefore     = "before"

	// githubComGraphQLEndpoint is the GraphQL API endpoint of github.com
	githubComGraphQLEndpoint = "https://api.github.com/graphql"

	// requestTimeout is the maximum duration of a GitHub API request
	requestTimeout = 60 * time.Second
)

/*
GitHub contains settings to interact with GitHub
*/
type Github struct {
	// Spec contains inputs coming from updatecli configuration
	Spec   Spec
	client gitHubClient
	filter release.Filter
	// rateLimit tracks the GitHub API credits used by the queries of a run
	rateLimit rateLimitUsage
}

/*
gitHubClient must be implemented by any GitHub query client (v4 API)
*/
type gitHubClient interface {
	Query(ctx context.Context, q interface{}, variables map[string]interface{}) error
}

/*
New returns a new valid GitHub object.
*/
func New(s interface{}) (*Github, error) {

	newSpec := Spec{}

	err := mapstructure.Decode(s, &newSpec)
	if err != nil {
		return nil, err
	}

	// Environment variables only fill the settings missing from the configuration,
	// so they are merged before checking that the required settings are set.
	newSpec.mergeFromEnv("RELEASEPOST_GITHUB")
	newSpec.mergeFromEnv("GITHUB")

	errs := newSpec.validate()

	if len(errs) > 0 {
		strErrs := []string{}
		for _, err := range errs {
			strErrs = append(strErrs, err.Error())
		}
		return &Github{}, fmt.Errorf("%s", strings.Join(strErrs, "\n"))
	}

	if newSpec.URL == "" {
		newSpec.URL = "github.com"
	}

	if !strings.HasPrefix(newSpec.URL, "https://") && !strings.HasPrefix(newSpec.URL, "http://") {
		newSpec.URL = "https://" + newSpec.URL
	}
	newSpec.URL = strings.TrimSuffix(newSpec.URL, "/")

	endpoint, err := graphqlEndpoint(newSpec.URL)
	if err != nil {
		return &Github{}, err
	}

	filter, err := release.NewFilter(newSpec.TypeFilter, newSpec.VersionFilter)
	if err != nil {
		return &Github{}, err
	}

	g := Github{
		Spec:   newSpec,
		filter: filter,
	}

	g.client = githubv4.NewEnterpriseClient(endpoint, newHTTPClient(newSpec.Token))

	return &g, nil
}

/*
newHTTPClient returns an HTTP client authenticating with token.
Requests time out so a stalled connection doesn't block releasepost forever.
*/
func newHTTPClient(token string) *http.Client {
	httpClient := oauth2.NewClient(
		context.Background(),
		oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token}),
	)
	httpClient.Timeout = requestTimeout

	return httpClient
}

/*
graphqlEndpoint returns the GraphQL API endpoint of the GitHub instance at instanceURL.
*/
func graphqlEndpoint(instanceURL string) (string, error) {
	u, err := url.Parse(instanceURL)
	if err != nil {
		return "", fmt.Errorf("parsing GitHub url %q: %w", instanceURL, err)
	}

	switch strings.ToLower(u.Hostname()) {
	case "github.com", "api.github.com":
		return githubComGraphQLEndpoint, nil
	}

	// For GH enterprise the GraphQL API path is /api/graphql
	// Cf https://docs.github.com/en/enterprise-cloud@latest/graphql/guides/managing-enterprise-accounts#3-setting-up-insomnia-to-use-the-github-graphql-api-with-enterprise-accounts
	return url.JoinPath(instanceURL, "/api/graphql")
}

/*
mergeFromEnv updates the target receiver with the "non zero-ed" environment variables
*/
func (gs *Spec) mergeFromEnv(envPrefix string) {
	prefix := fmt.Sprintf("%s_", envPrefix)

	// REPOSITORY uses the "owner/repository" format, like GITHUB_REPOSITORY in GitHub Actions.
	if owner, repository, ok := strings.Cut(os.Getenv(prefix+"REPOSITORY"), "/"); ok {
		if owner != "" && gs.Owner == "" {
			gs.Owner = owner
		}
		if repository != "" && gs.Repository == "" {
			gs.Repository = repository
		}
	}

	if os.Getenv(fmt.Sprintf("%s%s", prefix, "TOKEN")) != "" && gs.Token == "" {
		gs.Token = os.Getenv(fmt.Sprintf("%s%s", prefix, "TOKEN"))
	}
	if os.Getenv(fmt.Sprintf("%s%s", prefix, "URL")) != "" && gs.URL == "" {
		gs.URL = os.Getenv(fmt.Sprintf("%s%s", prefix, "URL"))
	}
}

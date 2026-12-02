package github

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	gh "github.com/google/go-github/v93/github"
	"github.com/mitchellh/mapstructure"
	"github.com/updatecli/releasepost/internal/plugins/release"
)

const (
	// requestTimeout is the maximum duration of a GitHub API request
	requestTimeout = 60 * time.Second

	// fullMediaType asks the GitHub API to return release notes both as markdown and as HTML.
	fullMediaType = "application/vnd.github.full+json"

	// userAgent identifies releasepost in GitHub API requests.
	userAgent = "releasepost"
)

/*
GitHub contains settings to interact with GitHub
*/
type Github struct {
	// Spec contains inputs coming from updatecli configuration
	Spec   Spec
	client *gh.Client
	filter release.Filter
	// rateLimit tracks the GitHub API requests made during a run
	rateLimit rateLimitUsage
	// authorNames caches the display name of release authors, by login.
	authorNames map[string]string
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

	filter, err := release.NewFilter(newSpec.TypeFilter, newSpec.VersionFilter)
	if err != nil {
		return &Github{}, err
	}

	client, err := newClient(newSpec.URL, newSpec.Token)
	if err != nil {
		return &Github{}, err
	}

	return &Github{
		Spec:        newSpec,
		client:      client,
		filter:      filter,
		authorNames: map[string]string{},
	}, nil
}

/*
newClient returns a GitHub REST API client for the GitHub instance at instanceURL.
Without token, the client makes anonymous requests.
*/
func newClient(instanceURL, token string) (*gh.Client, error) {
	opts := []gh.ClientOptionsFunc{
		gh.WithTimeout(requestTimeout),
		gh.WithTransport(acceptTransport{base: http.DefaultTransport}),
		gh.WithUserAgent(userAgent),
	}

	if token != "" {
		opts = append(opts, gh.WithAuthToken(token))
	}

	enterprise, err := isEnterprise(instanceURL)
	if err != nil {
		return nil, err
	}
	if enterprise {
		// The API of a GitHub Enterprise Server is served under /api/v3/.
		opts = append(opts, gh.WithEnterpriseURLs(instanceURL+"/", instanceURL+"/"))
	}

	return gh.NewClient(opts...)
}

/*
isEnterprise reports whether instanceURL is a GitHub Enterprise Server
rather than github.com.
*/
func isEnterprise(instanceURL string) (bool, error) {
	u, err := url.Parse(instanceURL)
	if err != nil {
		return false, fmt.Errorf("parsing GitHub url %q: %w", instanceURL, err)
	}

	switch strings.ToLower(u.Hostname()) {
	case "github.com", "api.github.com":
		return false, nil
	}
	return true, nil
}

/*
acceptTransport requests the full media type for release endpoints,
so release notes are returned both as markdown and as HTML.
*/
type acceptTransport struct {
	base http.RoundTripper
}

func (t acceptTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.Contains(r.URL.Path, "/releases") {
		r = r.Clone(r.Context())
		r.Header.Set("Accept", fullMediaType)
	}
	return t.base.RoundTrip(r)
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

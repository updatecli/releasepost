package github

import (
	"fmt"
	"time"

	gh "github.com/google/go-github/v93/github"
)

const (
	// lowRateLimitPercent is the percentage of remaining requests under which
	// releasepost warns that it is running out of GitHub API requests.
	lowRateLimitPercent = 10
)

/*
RateLimit is a struct that contains GitHub Api limit information
*/
type RateLimit struct {
	Cost      int
	Limit     int
	Remaining int
	ResetAt   string
}

// isLow returns true when less than lowRateLimitPercent of the requests remain.
func (r RateLimit) isLow() bool {
	return r.Limit > 0 && r.Remaining*100 < r.Limit*lowRateLimitPercent
}

/*
rateLimitUsage keeps track of the GitHub API requests made during a run,
so they can be reported once instead of after every request.
*/
type rateLimitUsage struct {
	cost   int
	last   RateLimit
	warned bool
}

// add records the rate limit returned by a request and warns once when requests run low.
func (u *rateLimitUsage) add(r RateLimit) {
	u.cost += r.Cost
	u.last = r

	if !u.warned && r.isLow() {
		u.warned = true
		fmt.Printf("Running out of GitHub API requests: %d remaining out of %d (reset at %s)\n",
			r.Remaining, r.Limit, r.ResetAt)
	}
}

// addResponse records the rate limit of a REST API response, if any.
func (u *rateLimitUsage) addResponse(resp *gh.Response) {
	if resp == nil {
		return
	}

	r := RateLimit{
		Cost:      1,
		Limit:     resp.Rate.Limit,
		Remaining: resp.Rate.Remaining,
	}
	if !resp.Rate.Reset.IsZero() {
		r.ResetAt = resp.Rate.Reset.UTC().Format(time.RFC3339)
	}

	u.add(r)
}

func (u rateLimitUsage) String() string {
	return fmt.Sprintf("GitHub API requests used %d, remaining %d (reset at %s)",
		u.cost, u.last.Remaining, u.last.ResetAt)
}

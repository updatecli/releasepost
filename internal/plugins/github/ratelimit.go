package github

import (
	"fmt"
)

const (
	// lowRateLimitPercent is the percentage of remaining credits under which
	// releasepost warns that it is running out of GitHub API credits.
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

// isLow returns true when less than lowRateLimitPercent of the credits remain.
func (r RateLimit) isLow() bool {
	return r.Limit > 0 && r.Remaining*100 < r.Limit*lowRateLimitPercent
}

/*
rateLimitUsage keeps track of the GitHub API credits used during a run,
so they can be reported once instead of after every query.
*/
type rateLimitUsage struct {
	cost   int
	last   RateLimit
	warned bool
}

// add records the rate limit returned by a query and warns once when credits run low.
func (u *rateLimitUsage) add(r RateLimit) {
	u.cost += r.Cost
	u.last = r

	if !u.warned && r.isLow() {
		u.warned = true
		fmt.Printf("Running out of GitHub API credits: %d remaining out of %d (reset at %s)\n",
			r.Remaining, r.Limit, r.ResetAt)
	}
}

func (u rateLimitUsage) String() string {
	return fmt.Sprintf("GitHub API credits used %d, remaining %d (reset at %s)",
		u.cost, u.last.Remaining, u.last.ResetAt)
}

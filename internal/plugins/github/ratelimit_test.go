package github

import (
	"net/http"
	"testing"
	"time"

	gh "github.com/google/go-github/v93/github"
)

func TestRateLimitIsLow(t *testing.T) {
	tests := []struct {
		name      string
		rateLimit RateLimit
		want      bool
	}{
		{name: "plenty of credits", rateLimit: RateLimit{Limit: 5000, Remaining: 4000}, want: false},
		{name: "exactly at the threshold", rateLimit: RateLimit{Limit: 5000, Remaining: 500}, want: false},
		{name: "under the threshold", rateLimit: RateLimit{Limit: 5000, Remaining: 499}, want: true},
		{name: "no credit left", rateLimit: RateLimit{Limit: 5000, Remaining: 0}, want: true},
		{name: "unknown limit", rateLimit: RateLimit{}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.rateLimit.isLow(); got != tc.want {
				t.Errorf("isLow() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRateLimitUsage(t *testing.T) {
	tests := []struct {
		name       string
		rateLimits []RateLimit
		wantCost   int
		wantWarned bool
		wantString string
	}{
		{
			name:       "no query",
			wantString: "GitHub API requests used 0, remaining 0 (reset at )",
		},
		{
			name: "costs add up and the last remaining credits are reported",
			rateLimits: []RateLimit{
				{Cost: 1, Limit: 5000, Remaining: 4999, ResetAt: "10:00"},
				{Cost: 2, Limit: 5000, Remaining: 4997, ResetAt: "10:00"},
			},
			wantCost:   3,
			wantString: "GitHub API requests used 3, remaining 4997 (reset at 10:00)",
		},
		{
			name: "running low is flagged",
			rateLimits: []RateLimit{
				{Cost: 1, Limit: 5000, Remaining: 501, ResetAt: "10:00"},
				{Cost: 1, Limit: 5000, Remaining: 100, ResetAt: "10:00"},
				{Cost: 1, Limit: 5000, Remaining: 99, ResetAt: "10:00"},
			},
			wantCost:   3,
			wantWarned: true,
			wantString: "GitHub API requests used 3, remaining 99 (reset at 10:00)",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := rateLimitUsage{}
			for _, r := range tc.rateLimits {
				u.add(r)
			}

			if u.cost != tc.wantCost {
				t.Errorf("cost = %d, want %d", u.cost, tc.wantCost)
			}
			if u.warned != tc.wantWarned {
				t.Errorf("warned = %v, want %v", u.warned, tc.wantWarned)
			}
			if got := u.String(); got != tc.wantString {
				t.Errorf("String() = %q, want %q", got, tc.wantString)
			}
		})
	}
}

func TestRateLimitUsageAddResponse(t *testing.T) {
	reset := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)

	tests := []struct {
		name     string
		resp     *gh.Response
		wantCost int
		wantLast RateLimit
	}{
		{
			name: "no response",
		},
		{
			name: "the rate limit of the response is recorded",
			resp: &gh.Response{
				Response: &http.Response{},
				Rate:     gh.Rate{Limit: 60, Remaining: 59, Reset: gh.Timestamp{Time: reset}},
			},
			wantCost: 1,
			wantLast: RateLimit{Cost: 1, Limit: 60, Remaining: 59, ResetAt: "2024-01-02T03:04:05Z"},
		},
		{
			name:     "unknown reset time",
			resp:     &gh.Response{Response: &http.Response{}, Rate: gh.Rate{Limit: 60, Remaining: 59}},
			wantCost: 1,
			wantLast: RateLimit{Cost: 1, Limit: 60, Remaining: 59},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u := rateLimitUsage{}
			u.addResponse(tc.resp)

			if u.cost != tc.wantCost {
				t.Errorf("cost = %d, want %d", u.cost, tc.wantCost)
			}
			if u.last != tc.wantLast {
				t.Errorf("last = %+v, want %+v", u.last, tc.wantLast)
			}
		})
	}
}

package github

import "testing"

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
			wantString: "GitHub API credits used 0, remaining 0 (reset at )",
		},
		{
			name: "costs add up and the last remaining credits are reported",
			rateLimits: []RateLimit{
				{Cost: 1, Limit: 5000, Remaining: 4999, ResetAt: "10:00"},
				{Cost: 2, Limit: 5000, Remaining: 4997, ResetAt: "10:00"},
			},
			wantCost:   3,
			wantString: "GitHub API credits used 3, remaining 4997 (reset at 10:00)",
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
			wantString: "GitHub API credits used 3, remaining 99 (reset at 10:00)",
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

package release

import (
	"testing"
	"time"
)

func TestAuthor(t *testing.T) {
	tests := []struct {
		name  string
		user  string
		login string
		want  string
	}{
		{name: "name and login", user: "Jane Doe", login: "jdoe", want: "Jane Doe (jdoe)"},
		{name: "login only", login: "jdoe", want: "jdoe"},
		{name: "name only", user: "Jane Doe", want: "Jane Doe"},
		{name: "unknown author", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Author(tc.user, tc.login); got != tc.want {
				t.Errorf("Author() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDate(t *testing.T) {
	tests := []struct {
		name string
		time time.Time
		want string
	}{
		{name: "UTC time", time: time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC), want: "2024-02-01 00:00:00 +0000 UTC"},
		{name: "time with offset is converted to UTC", time: time.Date(2024, 2, 1, 2, 0, 0, 0, time.FixedZone("CEST", 2*3600)), want: "2024-02-01 00:00:00 +0000 UTC"},
		{name: "zero time", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Date(tc.time); got != tc.want {
				t.Errorf("Date() = %q, want %q", got, tc.want)
			}
		})
	}
}

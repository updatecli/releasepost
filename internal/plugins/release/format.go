package release

import "time"

/*
Author returns the author of a release, formatted as "name (login)"
like the GitHub provider, without empty parts.
*/
func Author(name, login string) string {
	switch {
	case name == "":
		return login
	case login == "":
		return name
	default:
		return name + " (" + login + ")"
	}
}

/*
Date returns a release date in the format used by the GitHub provider,
such as "2024-02-01 00:00:00 +0000 UTC", or an empty string when unknown.
*/
func Date(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().String()
}

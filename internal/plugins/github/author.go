package github

/*
author returns the author of a release as "Name (login)",
or only the part that is set, such as for bots which have no name.
*/
func author(name, login string) string {
	switch {
	case name == "":
		return login
	case login == "":
		return name
	default:
		return name + " (" + login + ")"
	}
}

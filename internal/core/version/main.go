package version

import (
	"fmt"
	"runtime"
	"strings"

	sv "github.com/Masterminds/semver/v3"
)

const (
	// userAgentName identifies releasepost in the user agent of its HTTP requests.
	userAgentName = "releasepost"
	// devVersion is the version reported by a binary built without a version, like a development build.
	devVersion = "dev"
)

var (
	// Version contains application version
	Version string

	// BuildTime contains application build time
	BuildTime string

	// DisableDevWarning is used to identify if we already notify that we use a dev version
	isDevWarningDisabled bool
)

// Show displays various version information
func Show() {
	fmt.Printf("Application:\t%s\n", Version)
	// runtime describes the binary that is running, whereas a build time value
	// would describe the host that cross compiled it.
	fmt.Printf("Golang     :\t%s %s/%s\n", strings.TrimPrefix(runtime.Version(), "go"), runtime.GOOS, runtime.GOARCH)
	fmt.Printf("Build Time :\t%s\n", BuildTime)
}

// UserAgent returns the user agent of the HTTP requests made by releasepost,
// such as "releasepost/0.7.0", or "releasepost/dev" for a development build.
func UserAgent() string {
	v := Version
	if v == "" {
		v = devVersion
	}
	return userAgentName + "/" + v
}

// IsGreaterThan test if an updatecli manifest required version is greater or equal to the current updatecli binary version
// Please not that empty version are set to 0.0.0
func IsGreaterThan(binaryVersion, manifestVersion string) (bool, error) {

	if len(manifestVersion) == 0 {
		manifestVersion = "0.0.0"
	}

	if len(binaryVersion) == 0 {
		if !isDevWarningDisabled {
			fmt.Printf("Updatecli binary version is unset. This means you are using a development version that ignores manifest version constraint.\n")
			isDevWarningDisabled = true
		}

		return true, nil
	}

	mv, err := sv.NewVersion(manifestVersion)

	if err != nil {
		return false, fmt.Errorf("can't parse Updatecli manifest version %q - %q", manifestVersion, err)
	}

	bv, err := sv.NewVersion(binaryVersion)
	if err != nil {
		return false, fmt.Errorf("can't parse Updatecli binary version %q - %q", binaryVersion, err)
	}

	return bv.GreaterThan(mv) || bv.Equal(mv), nil
}

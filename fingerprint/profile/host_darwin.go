package profile

import "golang.org/x/sys/unix"

// Match Apple's minimum OS version even when no platform override is set.
// Without a usable version, leave graphics native instead of guessing.
func hostVersion() string {
	version, err := unix.Sysctl("kern.osproductversion")
	if err != nil || version == "" {
		return "0"
	}
	return version
}

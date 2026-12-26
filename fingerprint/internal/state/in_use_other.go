//go:build !windows

package state

// inUse is always false elsewhere: replacing a file never makes an open fail.
func inUse(error) bool { return false }

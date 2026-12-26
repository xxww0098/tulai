//go:build !darwin

package profile

// Only Apple Silicon presets currently specify minimum system versions.
func hostVersion() string { return "0" }

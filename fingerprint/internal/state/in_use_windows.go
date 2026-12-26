//go:build windows

package state

import (
	"errors"

	"golang.org/x/sys/windows"
)

// inUse reports a sharing violation: another handle, such as the one a
// concurrent replacement holds, denies read access for the moment.
func inUse(err error) bool { return errors.Is(err, windows.ERROR_SHARING_VIOLATION) }

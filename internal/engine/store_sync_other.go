//go:build !unix

package engine

import (
	"errors"
	"syscall"
)

// isIgnorableSyncErr reports whether an fsync error indicates an unsupported flush
// operation on the underlying filesystem rather than a write failure.
func isIgnorableSyncErr(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, syscall.EINVAL) || errors.Is(err, errors.ErrUnsupported)
}

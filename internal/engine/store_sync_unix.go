//go:build unix

package engine

import (
	"errors"
	"syscall"
)

// isIgnorableSyncErr reports whether an fsync error is an expected unsupported-operation
// condition on virtual or mounted filesystems (such as WSL DrvFs / 9P mounts).
func isIgnorableSyncErr(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, syscall.EINVAL) ||
		errors.Is(err, syscall.ENOTSUP) ||
		errors.Is(err, syscall.EOPNOTSUPP) ||
		errors.Is(err, errors.ErrUnsupported)
}

//go:build !windows

package clipboard

import "errors"

var errPersistenceUnsupported = errors.New("clipboard persistence requires Windows DPAPI")

func protect([]byte) ([]byte, error) {
	return nil, errPersistenceUnsupported
}

func unprotect([]byte) ([]byte, error) {
	return nil, errPersistenceUnsupported
}

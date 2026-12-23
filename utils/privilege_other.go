//go:build !linux

package utils

func PreparePrivileges() error {
	return nil
}

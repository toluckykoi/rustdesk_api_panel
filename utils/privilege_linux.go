//go:build linux

package utils

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func PreparePrivileges() error {
	runUser := os.Getenv("RUSTDESK_API_RUN_USER")
	if runUser == "" || os.Geteuid() != 0 {
		return nil
	}
	uid, gid, err := lookupUser(runUser)
	if err != nil {
		return err
	}
	dataDir := "./data"
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return err
	}
	if err := filepath.Walk(dataDir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		return os.Chown(path, uid, gid)
	}); err != nil {
		return err
	}
	if err := syscall.Setgroups([]int{gid}); err != nil {
		return err
	}
	if err := syscall.Setgid(gid); err != nil {
		return err
	}
	return syscall.Setuid(uid)
}

func lookupUser(name string) (int, int, error) {
	f, err := os.Open("/etc/passwd")
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		parts := strings.Split(scanner.Text(), ":")
		if len(parts) < 4 || parts[0] != name {
			continue
		}
		uid, err := strconv.Atoi(parts[2])
		if err != nil {
			return 0, 0, err
		}
		gid, err := strconv.Atoi(parts[3])
		if err != nil {
			return 0, 0, err
		}
		return uid, gid, nil
	}
	if err := scanner.Err(); err != nil {
		return 0, 0, err
	}
	return 0, 0, fmt.Errorf("user %q not found", name)
}

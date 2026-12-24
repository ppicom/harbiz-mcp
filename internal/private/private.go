package private

import (
	"errors"
	"os"
)

var restrict = func(path string, info os.FileInfo, mode os.FileMode) error {
	if info.Mode().Perm() == mode {
		return nil
	}
	return os.Chmod(path, mode)
}

func Directory(path string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		return os.ErrPermission
	}
	return restrict(path, info, 0700)
}

func File(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return os.ErrPermission
	}
	return restrict(path, info, 0600)
}

func EnsureFile(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err == nil {
		if err := f.Close(); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrExist) {
		return err
	}
	return File(path)
}

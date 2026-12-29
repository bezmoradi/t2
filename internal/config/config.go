package config

import (
	"os"
	"os/user"
	"path/filepath"
)

const (
	configDirName  = "t2"
	privateDirMode = 0o700
)

func Dir() (string, error) {
	usr, err := user.Current()
	if err != nil {
		return "", err
	}
	return filepath.Join(usr.HomeDir, ".config", configDirName), nil
}

func EnsureConfigDir() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, privateDirMode); err != nil {
		return "", err
	}
	if err := os.Chmod(dir, privateDirMode); err != nil {
		return "", err
	}
	return dir, nil
}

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

func configDir() (string, error) {
	usr, err := user.Current()
	if err != nil {
		return "", err
	}
	return filepath.Join(usr.HomeDir, ".config", configDirName), nil
}

func EnsureConfigDir() (string, error) {
	dir, err := configDir()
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

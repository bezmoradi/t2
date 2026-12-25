package speechfiles

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"

	"github.com/bezmoradi/t2/internal/transcription"
)

const (
	privateDirMode = 0o700
	bytesPerMB     = 1_000_000

	DownloadCommand = "t2 --download-model"
)

func Folder() (string, error) {
	usr, err := user.Current()
	if err != nil {
		return "", err
	}
	return filepath.Join(usr.HomeDir, ".local", "share", "t2"), nil
}

func (s Set) Installed() (model transcription.Model, installed bool, err error) {
	folder, err := Folder()
	if err != nil {
		return transcription.Model{}, false, err
	}
	model = s.transcriptionModel(folder)
	for _, name := range s.folderNames() {
		if _, err := os.Stat(filepath.Join(folder, name)); errors.Is(err, os.ErrNotExist) {
			return model, false, nil
		} else if err != nil {
			return model, false, err
		}
	}
	return model, true, nil
}

func (s Set) DownloadMB() int64 { return s.totalBytes() / bytesPerMB }

func (s Set) Download(ctx context.Context, progress io.Writer) error {
	folder, err := Folder()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, privateDirMode); err != nil {
		return err
	}
	staging := filepath.Join(folder, ".unfinished-download")
	if err := os.RemoveAll(staging); err != nil {
		return err
	}
	defer os.RemoveAll(staging)

	f := &fetcher{progress: newPercentages(progress, s.totalBytes())}
	if s.needsEngine() {
		if err := s.downloadEngine(ctx, f, staging); err != nil {
			return err
		}
	}
	for path, file := range s.modelFiles {
		to := filepath.Join(staging, s.modelName, path)
		if err := os.MkdirAll(filepath.Dir(to), privateDirMode); err != nil {
			return err
		}
		if err := f.fetch(ctx, download{s.modelBaseURL + path, file.sha256, file.bytes}, to); err != nil {
			return err
		}
	}

	for _, name := range s.folderNames() {
		if err := replaceFolder(filepath.Join(staging, name), filepath.Join(folder, name)); err != nil {
			return err
		}
	}
	return nil
}

func (s Set) downloadEngine(ctx context.Context, f *fetcher, staging string) error {
	engineFolder := filepath.Join(staging, engineName)
	if err := os.MkdirAll(engineFolder, privateDirMode); err != nil {
		return err
	}
	archive := filepath.Join(staging, "engine.tar.bz2")
	if err := f.fetch(ctx, s.archive, archive); err != nil {
		return err
	}
	if err := extractLibraries(archive, s.libraries, engineFolder); err != nil {
		return fmt.Errorf("unpacking the speech engine: %w", err)
	}
	return nil
}

func replaceFolder(from, to string) error {
	if err := os.RemoveAll(to); err != nil {
		return err
	}
	return os.Rename(from, to)
}

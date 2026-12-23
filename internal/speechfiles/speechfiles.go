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

func Installed() (files transcription.Files, installed bool, err error) {
	folder, err := Folder()
	if err != nil {
		return transcription.Files{}, false, err
	}
	build, supported := engineBuilds[platform()]
	if !supported {
		return transcription.Files{}, false, fmt.Errorf("t2 can't transcribe on %s", platform())
	}

	engine := filepath.Join(folder, engineName)
	model := filepath.Join(folder, modelName)
	files = transcription.Files{
		Library: filepath.Join(engine, build.libraries[0]),
		Encoder: filepath.Join(model, encoderFile),
		Decoder: filepath.Join(model, decoderFile),
		Joiner:  filepath.Join(model, joinerFile),
		Tokens:  filepath.Join(model, tokensFile),
	}
	for _, path := range []string{engine, model} {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return files, false, nil
		} else if err != nil {
			return files, false, err
		}
	}
	return files, true, nil
}

func DownloadMB() int64 {
	return totalBytes() / bytesPerMB
}

func totalBytes() int64 {
	total := engineBuilds[platform()].archive.bytes
	for _, file := range modelFiles {
		total += file.bytes
	}
	return total
}

func Download(ctx context.Context, progress io.Writer) error {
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

	f := &fetcher{progress: newPercentages(progress, totalBytes())}
	engine := filepath.Join(staging, engineName)
	model := filepath.Join(staging, modelName)
	for _, dir := range []string{engine, model} {
		if err := os.MkdirAll(dir, privateDirMode); err != nil {
			return err
		}
	}

	build := engineBuilds[platform()]
	archive := filepath.Join(staging, "engine.tar.bz2")
	if err := f.fetch(ctx, build.archive, archive); err != nil {
		return err
	}
	if err := extractLibraries(archive, build.libraries, engine); err != nil {
		return fmt.Errorf("unpacking the speech engine: %w", err)
	}
	for name, file := range modelFiles {
		if err := f.fetch(ctx, file, filepath.Join(model, name)); err != nil {
			return err
		}
	}

	for _, dir := range []string{engine, model} {
		if err := replaceFolder(dir, filepath.Join(folder, filepath.Base(dir))); err != nil {
			return err
		}
	}
	return nil
}

func replaceFolder(from, to string) error {
	if err := os.RemoveAll(to); err != nil {
		return err
	}
	return os.Rename(from, to)
}

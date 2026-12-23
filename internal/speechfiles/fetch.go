package speechfiles

import (
	"archive/tar"
	"compress/bzip2"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"time"
)

const (
	stallTimeout    = 30 * time.Second
	percentStep     = 10
	maxLibraryBytes = 200 << 20
)

var errStalled = fmt.Errorf("no data for %v", stallTimeout)

type fetcher struct {
	progress *percentages
}

func (f *fetcher) fetch(ctx context.Context, file download, to string) error {
	if err := f.fetchVerified(ctx, file, to); err != nil {
		return fmt.Errorf("downloading %s: %w", file.url, err)
	}
	return nil
}

func (f *fetcher) fetchVerified(ctx context.Context, file download, to string) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stalled := time.AfterFunc(stallTimeout, func() { cancel(errStalled) })
	defer stalled.Stop()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, file.url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "t2")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return stallOr(ctx, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the server answered %d", res.StatusCode)
	}

	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	hash := sha256.New()
	arrived := writerFunc(func(b []byte) (int, error) {
		stalled.Reset(stallTimeout)
		f.progress.add(len(b))
		return len(b), nil
	})
	oneByteTooMany := io.LimitReader(res.Body, file.bytes+1)
	received, err := io.Copy(io.MultiWriter(out, hash, arrived), oneByteTooMany)
	if err != nil {
		return stallOr(ctx, err)
	}
	if received != file.bytes || hex.EncodeToString(hash.Sum(nil)) != file.sha256 {
		return errors.New("the file isn't the one t2 expects (its SHA-256 differs), so it was thrown away")
	}
	if err := out.Sync(); err != nil {
		return err
	}
	return out.Close()
}

func stallOr(ctx context.Context, err error) error {
	if cause := context.Cause(ctx); cause != nil {
		return cause
	}
	return err
}

type writerFunc func([]byte) (int, error)

func (w writerFunc) Write(b []byte) (int, error) { return w(b) }

type percentages struct {
	to          io.Writer
	total       int64
	received    int64
	nextPercent int64
}

func newPercentages(to io.Writer, total int64) *percentages {
	return &percentages{to: to, total: total, nextPercent: percentStep}
}

func (p *percentages) add(n int) {
	p.received += int64(n)
	reached := p.received * 100 / p.total
	if reached < p.nextPercent {
		return
	}
	fmt.Fprintf(p.to, "   %d%% of %d MB\n", reached, p.total/bytesPerMB)
	p.nextPercent = reached - reached%percentStep + percentStep
}

func extractLibraries(archive string, libraries []string, into string) error {
	in, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer in.Close()

	missing := slices.Clone(libraries)
	entries := tar.NewReader(bzip2.NewReader(in))
	for len(missing) > 0 {
		entry, err := entries.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("the archive has no %s", missing[0])
		}
		if err != nil {
			return err
		}
		name := path.Base(entry.Name)
		wanted := slices.Index(missing, name)
		if wanted < 0 || entry.Typeflag != tar.TypeReg {
			continue
		}
		if err := writeLibrary(filepath.Join(into, name), entries, entry.Size); err != nil {
			return err
		}
		missing = slices.Delete(missing, wanted, wanted+1)
	}
	return nil
}

func writeLibrary(to string, from io.Reader, size int64) error {
	if size > maxLibraryBytes {
		return fmt.Errorf("%s is %d bytes, more than a library should be", filepath.Base(to), size)
	}
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.CopyN(out, from, size); err != nil {
		return err
	}
	if err := out.Sync(); err != nil {
		return err
	}
	return out.Close()
}

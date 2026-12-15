package importer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
)

// maxRedirects is how many redirects a download follows.
const maxRedirects = 10

// tempPattern names a downloaded catalogue in the data directory.
const tempPattern = "materials-catalogue-*.zip"

// Sweep removes the downloads left in dir by a process that died during an
// import, or by a removal that failed, all but keep: the operator's own
// catalogue file may sit there under a name that matches. Call it while no
// import runs.
func Sweep(dir, keep string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	// Unset or missing, keep matches nothing.
	kept, _ := os.Stat(keep)

	for _, e := range entries {
		ok, _ := filepath.Match(tempPattern, e.Name())
		if !ok || e.IsDir() {
			continue
		}

		if info, infoErr := e.Info(); infoErr == nil && kept != nil && os.SameFile(info, kept) {
			continue
		}

		_ = os.Remove(filepath.Join(dir, e.Name()))
	}
}

// Download fetches url into a temporary file in dir, which the answer removes
// when it is closed. It refuses a body over limit bytes, and a URL or a
// redirect that is not https. The client's own timeout applies. It reports the
// bytes read, of the length the server sent, or of 0 when it sent none.
func Download(client *http.Client, rawURL string, limit int64, dir string) Fetch {
	return func(ctx context.Context, report Report) (io.ReaderAt, int64, error) {
		if u, err := url.Parse(rawURL); err != nil || u.Scheme != "https" {
			return nil, 0, fmt.Errorf("refusing %q: not an https URL", rawURL)
		}

		c := *client
		c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" {
				return fmt.Errorf("refusing redirect to %s", req.URL.Redacted())
			}

			if len(via) >= maxRedirects {
				return errors.New("too many redirects")
			}

			return nil
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, 0, err
		}

		resp, err := c.Do(req)
		if err != nil {
			return nil, 0, fmt.Errorf("download: %w", err)
		}

		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return nil, 0, fmt.Errorf("download: status %d", resp.StatusCode)
		}

		total := max(resp.ContentLength, 0)

		return kept(&counted{r: resp.Body, report: func(n int64) { report(n, total) }}, limit, dir)
	}
}

// counted reports the bytes read through it so far.
type counted struct {
	r      io.Reader
	n      int64
	report func(n int64)
}

func (c *counted) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		c.n += int64(n)
		c.report(c.n)
	}

	return n, err
}

// File opens the catalogue ZIP at path, which stays where it is once read. It
// refuses a file of more than limit bytes.
func File(path string, limit int64) Fetch {
	return func(context.Context, Report) (io.ReaderAt, int64, error) {
		return open(path, limit, func(f *os.File) catalogueFile { return f })
	}
}

// Adopt takes over a body the host staged at staged, a path relative to dir,
// before the host removes it. The file moves to a name Sweep knows, and the
// fetch answers it as a download: removed once read. discard removes it, for
// a run that never started.
func Adopt(dir, staged string) (Fetch, func(), error) {
	f, err := os.CreateTemp(dir, tempPattern)
	if err != nil {
		return nil, nil, fmt.Errorf("adopt the upload: %w", err)
	}

	path := f.Name()
	_ = f.Close()

	if err = os.Rename(filepath.Join(dir, staged), path); err != nil {
		_ = os.Remove(path)

		return nil, nil, fmt.Errorf("adopt the upload: %w", err)
	}

	fetch := func(context.Context, Report) (io.ReaderAt, int64, error) {
		return open(path, math.MaxInt64, func(f *os.File) catalogueFile { return tempFile{f} })
	}

	return fetch, func() { _ = os.Remove(path) }, nil
}

// catalogueFile is an open ZIP that the importer closes once it is read.
type catalogueFile interface {
	io.ReaderAt
	io.Closer
}

// open answers the file at path as wrap makes it, and refuses one over limit.
func open(path string, limit int64, wrap func(*os.File) catalogueFile) (io.ReaderAt, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, fmt.Errorf("open the catalogue: %w", err)
	}

	r := wrap(f)

	info, err := f.Stat()
	if err == nil && info.Size() > limit {
		err = fmt.Errorf("the catalogue is more than %d bytes", limit)
	}

	if err != nil {
		_ = r.Close()

		return nil, 0, err
	}

	return r, info.Size(), nil
}

// kept writes body to a temporary file, and removes it again when the body is
// more than limit bytes or cannot be read whole.
func kept(body io.Reader, limit int64, dir string) (io.ReaderAt, int64, error) {
	f, err := os.CreateTemp(dir, tempPattern)
	if err != nil {
		return nil, 0, fmt.Errorf("download: %w", err)
	}

	file := tempFile{f}

	n, err := io.Copy(f, io.LimitReader(body, limit+1))
	switch {
	case err != nil:
		err = fmt.Errorf("download: %w", err)
	case n > limit:
		err = fmt.Errorf("download: more than %d bytes", limit)
	}

	if err != nil {
		_ = file.Close()

		return nil, 0, err
	}

	return file, n, nil
}

// tempFile is a downloaded catalogue, removed when it is closed.
type tempFile struct{ *os.File }

func (t tempFile) Close() error {
	return errors.Join(t.File.Close(), os.Remove(t.Name()))
}

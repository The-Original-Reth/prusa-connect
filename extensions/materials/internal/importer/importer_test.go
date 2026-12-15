package importer

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/prusa3d/materials/internal/dbtest"
	"github.com/prusa3d/materials/internal/stock"
)

func newImporter(t *testing.T) (*Importer, *stock.Store) {
	t.Helper()

	db, grant := dbtest.SQLite(t)
	store := stock.New(db, grant.Engine)

	return New(store, time.Now), store
}

func wait(t *testing.T, i *Importer) Status {
	t.Helper()

	for range 500 {
		if st := i.Status(); st.Phase != Running {
			return st
		}

		time.Sleep(10 * time.Millisecond)
	}

	t.Fatal("import never finished")

	return Status{}
}

// none is a report nobody reads.
func none(int64, int64) {}

// catalogueBytes is a ZIP holding one brand and one material.
func catalogueBytes(t *testing.T) []byte {
	t.Helper()

	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, _ := w.Create("r-main/data/brands/b.yaml")
	_, _ = f.Write([]byte("uuid: 863c5f0c-04a5-50c9-b5a2-5a8e81d5821f\nslug: b\nname: B\n"))
	mat, _ := w.Create("r-main/data/materials/b/m.yaml")
	_, _ = mat.Write([]byte("uuid: 1b4e28ba-2fa1-11d2-883f-0016d3cca427\nslug: m\nname: M\nbrand:\n  slug: b\n"))
	m, _ := w.Create("r-main/data/manifest.yaml")
	_, _ = m.Write([]byte("data_hash: h1\n"))
	_ = w.Close()

	return buf.Bytes()
}

func catalogueZip(t *testing.T) Fetch {
	t.Helper()

	b := catalogueBytes(t)

	return func(context.Context, Report) (io.ReaderAt, int64, error) {
		return bytes.NewReader(b), int64(len(b)), nil
	}
}

func TestTheImporterRunsOneAtATime(t *testing.T) {
	i, _ := newImporter(t)
	release := make(chan struct{})

	err := i.Start(func(context.Context, Report) (io.ReaderAt, int64, error) {
		<-release

		return nil, 0, errors.New("stop")
	}, StepDownload)
	if err != nil {
		t.Fatal(err)
	}

	if err = i.Start(nil, StepDownload); !errors.Is(err, ErrRunning) {
		t.Fatalf("got %v", err)
	}

	close(release)
	wait(t, i)
}

func TestClosingTheImporterCancelsTheRunAndWaitsForIt(t *testing.T) {
	i, _ := newImporter(t)
	started := make(chan struct{})

	err := i.Start(func(ctx context.Context, _ Report) (io.ReaderAt, int64, error) {
		close(started)
		<-ctx.Done()

		return nil, 0, ctx.Err()
	}, StepDownload)
	if err != nil {
		t.Fatal(err)
	}

	<-started
	i.Close()

	if st := i.Status(); st.Phase != Failed || st.Reason != ReasonDownload {
		t.Fatalf("status %+v", st)
	}
}

func TestAClosedImporterStartsNothing(t *testing.T) {
	i, _ := newImporter(t)
	i.Close()

	if err := i.Start(catalogueZip(t), StepDownload); !errors.Is(err, ErrClosed) {
		t.Fatalf("got %v", err)
	}

	if st := i.Status(); st.Phase != Idle {
		t.Fatalf("status %+v", st)
	}
}

func TestTheImporterLoadsTheCatalogue(t *testing.T) {
	i, store := newImporter(t)

	if err := i.Start(catalogueZip(t), StepDownload); err != nil {
		t.Fatal(err)
	}

	st := wait(t, i)
	meta, ok, err := store.Catalogue(context.Background())

	if st.Phase != Idle || st.Last == nil || !ok || err != nil || meta.Brands != 1 {
		t.Fatalf("status %+v meta %+v ok=%v err=%v", st, meta, ok, err)
	}
}

func TestTheImporterReportsAFailure(t *testing.T) {
	i, store := newImporter(t)

	if err := i.Start(catalogueZip(t), StepDownload); err != nil {
		t.Fatal(err)
	}

	wait(t, i)

	if err := i.Start(
		func(context.Context, Report) (io.ReaderAt, int64, error) {
			return nil, 0, errors.New("dial /home/op/secret: offline")
		},
		StepDownload,
	); err != nil {
		t.Fatal(err)
	}

	st := wait(t, i)
	if st.Phase != Failed || st.Reason != ReasonDownload {
		t.Fatalf("status %+v", st)
	}

	if meta, ok, _ := store.Catalogue(context.Background()); !ok || meta.Brands != 1 {
		t.Fatalf("old catalogue lost: %+v", meta)
	}
}

func TestDownloadRefusesABodyOverTheCap(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("x"), 20))
	}))
	defer srv.Close()

	tmp := t.TempDir()

	if _, _, err := Download(srv.Client(), srv.URL, 10, tmp)(context.Background(), none); err == nil {
		t.Fatal("want an error")
	}

	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Fatalf("a refused body left %v", left)
	}

	r, n, err := Download(srv.Client(), srv.URL, 20, tmp)(context.Background(), none)
	if err != nil || n != 20 {
		t.Fatalf("n=%d err=%v", n, err)
	}

	if err = r.(io.Closer).Close(); err != nil {
		t.Fatal(err)
	}

	if left, _ := os.ReadDir(tmp); len(left) != 0 {
		t.Fatalf("a closed download left %v", left)
	}
}

func TestDownloadRefusesPlainHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()

	if _, _, err := Download(srv.Client(), srv.URL, 10, t.TempDir())(context.Background(), none); err == nil {
		t.Fatal("want an error")
	}
}

func TestDownloadRefusesARedirectToPlainHTTP(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer plain.Close()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL, http.StatusFound)
	}))
	defer srv.Close()

	if _, _, err := Download(srv.Client(), srv.URL, 10, t.TempDir())(context.Background(), none); err == nil {
		t.Fatal("want an error")
	}
}

func TestSweepRemovesOnlyTheDownloadsLeftBehind(t *testing.T) {
	dir := t.TempDir()

	for _, name := range []string{"materials-catalogue-1.zip", "materials-catalogue-2.zip", "materials.db"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	Sweep(dir, "")

	left, err := os.ReadDir(dir)
	if err != nil || len(left) != 1 || left[0].Name() != "materials.db" {
		t.Fatalf("left %v, %v", left, err)
	}
}

func TestTheImporterReportsTheStepItIsOn(t *testing.T) {
	i, _ := newImporter(t)
	release := make(chan struct{})
	zip := catalogueZip(t)

	err := i.Start(func(ctx context.Context, report Report) (io.ReaderAt, int64, error) {
		<-release

		return zip(ctx, report)
	}, StepDownload)
	if err != nil {
		t.Fatal(err)
	}

	if st := i.Status(); st.Step != StepDownload {
		t.Errorf("a run waiting for its ZIP is at step %q", st.Step)
	}

	close(release)

	if st := wait(t, i); st.Phase != Idle || st.Step != "" || st.Done != 0 || st.Total != 0 {
		t.Fatalf("a finished run reads %+v", st)
	}
}

func TestAReportFromTheFetchReachesTheStatus(t *testing.T) {
	i, _ := newImporter(t)
	reported, release := make(chan struct{}), make(chan struct{})

	err := i.Start(func(_ context.Context, report Report) (io.ReaderAt, int64, error) {
		report(7, 9)
		close(reported)
		<-release

		return nil, 0, errors.New("stop")
	}, StepDownload)
	if err != nil {
		t.Fatal(err)
	}

	<-reported

	if st := i.Status(); st.Step != StepDownload || st.Done != 7 || st.Total != 9 {
		t.Errorf("after a report of 7 of 9 the status reads %+v", st)
	}

	close(release)
	wait(t, i)
}

func TestDownloadReportsBytesWithoutALength(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// A flush before the end sends the body chunked, with no length.
		_, _ = w.Write([]byte("12345"))
		w.(http.Flusher).Flush()
		_, _ = w.Write([]byte("678"))
	}))
	defer srv.Close()

	var reports [][2]int64

	r, n, err := Download(srv.Client(), srv.URL, 100, t.TempDir())(context.Background(), func(done, total int64) {
		reports = append(reports, [2]int64{done, total})
	})
	if err != nil || n != 8 {
		t.Fatalf("n=%d err=%v", n, err)
	}

	defer r.(io.Closer).Close()

	if len(reports) == 0 || reports[len(reports)-1] != [2]int64{8, 0} {
		t.Fatalf("the download reported %v", reports)
	}

	for k := 1; k < len(reports); k++ {
		if reports[k][0] < reports[k-1][0] || reports[k][1] != 0 {
			t.Fatalf("the download reported %v", reports)
		}
	}
}

func TestFileReadsAFileAndKeepsIt(t *testing.T) {
	i, _ := newImporter(t)
	path := filepath.Join(t.TempDir(), "catalogue.zip")

	if err := os.WriteFile(path, catalogueBytes(t), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := i.Start(File(path, 1<<20), StepRead); err != nil {
		t.Fatal(err)
	}

	if st := wait(t, i); st.Phase != Idle || st.Last == nil || st.Last.Brands != 1 {
		t.Fatalf("status %+v", st)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the operator's file is gone: %v", err)
	}
}

func TestFileRefusesAMissingOrLargeFile(t *testing.T) {
	dir := t.TempDir()
	small := filepath.Join(dir, "small.zip")

	if err := os.WriteFile(small, []byte("1234"), 0o600); err != nil {
		t.Fatal(err)
	}

	for name, fetch := range map[string]Fetch{
		"missing":   File(filepath.Join(dir, "missing.zip"), 1<<20),
		"too large": File(small, 3),
	} {
		i, _ := newImporter(t)

		if err := i.Start(fetch, StepRead); err != nil {
			t.Fatal(err)
		}

		if st := wait(t, i); st.Phase != Failed || st.Reason != ReasonDownload {
			t.Errorf("a %s file ended %+v", name, st)
		}
	}
}

// staged writes the catalogue where the host stages a body, and answers the
// data directory and the path relative to it.
func staged(t *testing.T) (string, string) {
	t.Helper()

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "staged"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "staged", "BODY"), catalogueBytes(t), 0o600); err != nil {
		t.Fatal(err)
	}

	return dir, filepath.Join("staged", "BODY")
}

// adopted is the files in dir that a sweep would remove.
func adopted(t *testing.T, dir string) []string {
	t.Helper()

	left, err := filepath.Glob(filepath.Join(dir, tempPattern))
	if err != nil {
		t.Fatal(err)
	}

	return left
}

func TestAdoptMovesTheStagedFileAndTheRunRemovesIt(t *testing.T) {
	i, _ := newImporter(t)
	dir, body := staged(t)

	fetch, _, err := Adopt(dir, body)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = os.Stat(filepath.Join(dir, body)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the staged file is still there: %v", err)
	}

	if err = i.Start(fetch, StepRead); err != nil {
		t.Fatal(err)
	}

	if st := wait(t, i); st.Phase != Idle || st.Last == nil || st.Last.Brands != 1 {
		t.Fatalf("status %+v", st)
	}

	if left := adopted(t, dir); len(left) != 0 {
		t.Fatalf("the run left %v", left)
	}
}

func TestDiscardRemovesTheAdoptedFile(t *testing.T) {
	dir, body := staged(t)

	_, discard, err := Adopt(dir, body)
	if err != nil {
		t.Fatal(err)
	}

	discard()

	if left := adopted(t, dir); len(left) != 0 {
		t.Fatalf("discard left %v", left)
	}
}

// An operator may keep the catalogue_path file in the data directory under
// a name the sweep matches: it is the operator's only copy.
func TestSweepKeepsTheConfiguredFile(t *testing.T) {
	dir := t.TempDir()
	kept := filepath.Join(dir, "materials-catalogue-2026.zip")

	for _, path := range []string{kept, filepath.Join(dir, "materials-catalogue-1.zip")} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	Sweep(dir, kept)

	left, err := os.ReadDir(dir)
	if err != nil || len(left) != 1 || left[0].Name() != "materials-catalogue-2026.zip" {
		t.Fatalf("left %v, %v", left, err)
	}
}

// The log is where an operator of a server with no screen sees that the file
// at start held nothing new. Not parallel: it swaps standard error.
func TestTheImporterLogsAnUnchangedCatalogue(t *testing.T) {
	i, _ := newImporter(t)

	log, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}

	stderr := os.Stderr
	os.Stderr = log //nolint:reassign // the log under test is the process's own standard error.

	t.Cleanup(func() { os.Stderr = stderr }) //nolint:reassign // put back if the test fails early.

	for range 2 {
		if err = i.Start(catalogueZip(t), StepRead); err != nil {
			t.Fatal(err)
		}

		wait(t, i)
	}

	os.Stderr = stderr //nolint:reassign // put back before the log is read.

	written, _ := os.ReadFile(log.Name())
	if !bytes.Contains(written, []byte("imported the catalogue")) ||
		!bytes.Contains(written, []byte("catalogue is unchanged")) {
		t.Fatalf("the log reads %q", written)
	}
}

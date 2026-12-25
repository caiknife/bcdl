package bcdl

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type fakeReleaseSource struct {
	release *Release
	err     error
	calls   int
	link    BandcampLink
}

func (f *fakeReleaseSource) Fetch(ctx context.Context, link BandcampLink) (*Release, error) {
	f.calls++
	f.link = link
	return f.release, f.err
}

type fakeItemDownloader struct {
	items []*DownloadItem
	err   error
	calls int
}

func (f *fakeItemDownloader) Download(ctx context.Context, items []*DownloadItem) error {
	f.calls++
	f.items = items
	return f.err
}

func newTestTask(t *testing.T, source *fakeReleaseSource, sink *fakeItemDownloader) *Task {
	t.Helper()

	task, err := NewTask("https://artist.bandcamp.com/album/test-album", OptionLogger(testLogger()))
	if err != nil {
		t.Fatalf("NewTask() error = %v", err)
	}
	task.fetcher = source
	task.downloader = sink
	return task
}

func TestTaskDownloadOrchestratesFetchAndDownload(t *testing.T) {
	t.Parallel()

	items := []*DownloadItem{{Title: "Song", Artist: "Artist", Album: "Album", TrackNum: 1}}
	source := &fakeReleaseSource{release: &Release{
		Type: TypeAlbum, Title: "Album", Artist: "Artist", DownloadItems: items,
	}}
	sink := &fakeItemDownloader{}
	task := newTestTask(t, source, sink)

	if err := task.Download(); err != nil {
		t.Fatalf("Download() error = %v", err)
	}
	if source.calls != 1 || sink.calls != 1 {
		t.Fatalf("calls = fetch %d, download %d; want 1 and 1", source.calls, sink.calls)
	}
	if source.link.Type != TypeAlbum || source.link.URL != "https://artist.bandcamp.com/album/test-album" {
		t.Errorf("fetched link = %+v", source.link)
	}
	if len(sink.items) != 1 || sink.items[0] != items[0] {
		t.Errorf("downloaded items = %+v", sink.items)
	}
}

func TestTaskDryRunDoesNotDownload(t *testing.T) {
	t.Parallel()

	source := &fakeReleaseSource{release: &Release{Type: TypeAlbum, DownloadItems: []*DownloadItem{}}}
	sink := &fakeItemDownloader{}
	task := newTestTask(t, source, sink)
	task.DryRun = true

	if err := task.Download(); err != nil {
		t.Fatalf("Download() error = %v", err)
	}
	if source.calls != 1 {
		t.Errorf("fetch calls = %d, want 1", source.calls)
	}
	if sink.calls != 0 {
		t.Errorf("download calls = %d, want 0", sink.calls)
	}
}

func TestTaskDownloadPropagatesErrors(t *testing.T) {
	t.Parallel()

	fetchErr := errors.New("fetch failed")
	source := &fakeReleaseSource{err: fetchErr}
	sink := &fakeItemDownloader{}
	task := newTestTask(t, source, sink)
	if err := task.Download(); !errors.Is(err, fetchErr) {
		t.Errorf("Download() error = %v, want fetch error", err)
	}
	if sink.calls != 0 {
		t.Errorf("download calls = %d, want 0", sink.calls)
	}

	downloadErr := errors.New("download failed")
	source = &fakeReleaseSource{release: &Release{
		Type: TypeAlbum, DownloadItems: []*DownloadItem{{Title: "Song"}},
	}}
	sink = &fakeItemDownloader{err: downloadErr}
	task = newTestTask(t, source, sink)
	if err := task.Download(); !errors.Is(err, downloadErr) {
		t.Errorf("Download() error = %v, want download error", err)
	}
}

func TestTaskRejectsInvalidType(t *testing.T) {
	t.Parallel()

	source := &fakeReleaseSource{release: &Release{}}
	sink := &fakeItemDownloader{}
	task := newTestTask(t, source, sink)
	task.Type = 0

	if err := task.Download(); !errors.Is(err, ErrInvalidLinkType) {
		t.Fatalf("Download() error = %v, want ErrInvalidLinkType", err)
	}
	if source.calls != 0 || sink.calls != 0 {
		t.Errorf("calls = fetch %d, download %d; want 0 and 0", source.calls, sink.calls)
	}
}

func TestNewTaskOptionsAndDestination(t *testing.T) {
	t.Parallel()

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	task, err := NewTask("https://artist.bandcamp.com/track/song", OptionDryRun(true), OptionProxy("  http://127.0.0.1:7890  "))
	if err != nil {
		t.Fatalf("NewTask() error = %v", err)
	}
	if task.Type != TypeSong || !task.DryRun {
		t.Errorf("task = %+v", task)
	}
	if task.proxy != "http://127.0.0.1:7890" {
		t.Errorf("proxy = %q", task.proxy)
	}
	if task.destDir != cwd {
		t.Errorf("destDir = %q, want %q", task.destDir, cwd)
	}

	tmpTask, err := NewTask("https://artist.bandcamp.com/track/song", OptionTmp(true))
	if err != nil {
		t.Fatalf("NewTask(tmp) error = %v", err)
	}
	if want := filepath.Join(cwd, "tmp"); tmpTask.destDir != want {
		t.Errorf("tmp destDir = %q, want %q", tmpTask.destDir, want)
	}
}

func TestNewTaskRejectsBadInput(t *testing.T) {
	t.Parallel()

	if _, err := NewTask("https://example.com/album/test"); !errors.Is(err, ErrInvalidBandCampLink) {
		t.Errorf("NewTask(invalid) error = %v, want ErrInvalidBandCampLink", err)
	}
	if _, err := NewTask("https://artist.bandcamp.com/album/test", OptionPoolSize(0)); !errors.Is(err, ErrInvalidPoolSize) {
		t.Errorf("NewTask(pool 0) error = %v, want ErrInvalidPoolSize", err)
	}
}

func TestTaskRejectsInvalidProxyBeforeNetworking(t *testing.T) {
	t.Parallel()

	task, err := NewTask(
		"https://artist.bandcamp.com/album/test",
		OptionProxy("://not-a-proxy"),
		OptionLogger(testLogger()),
	)
	if err != nil {
		t.Fatalf("NewTask() error = %v", err)
	}
	if err := task.DownloadContext(context.Background()); !errors.Is(err, ErrInvalidProxy) {
		t.Fatalf("DownloadContext() error = %v, want ErrInvalidProxy", err)
	}
}

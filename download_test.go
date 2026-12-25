package bcdl

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bogem/id3v2/v2"
)

var testJPEG = []byte{0xff, 0xd8, 0xff, 0xe0, 'J', 'F', 'I', 'F', 0, 1, 1, 0, 0, 1, 0, 1, 0, 0, 0xff, 0xd9}

func TestDownloaderDownloadsAndTagsTracks(t *testing.T) {
	t.Parallel()

	var audioHits atomic.Int32
	var coverHits atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/audio/1.mp3":
			audioHits.Add(1)
			_, _ = w.Write([]byte("audio-one-payload"))
		case "/audio/2.mp3":
			audioHits.Add(1)
			_, _ = w.Write([]byte("audio-two-payload"))
		case "/cover.jpg":
			coverHits.Add(1)
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(testJPEG)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	items := []*DownloadItem{
		{
			Title: "First", Album: "Album", Artist: "Artist", TrackNum: 1,
			Link: server.URL + "/audio/1.mp3", Cover: server.URL + "/cover.jpg",
		},
		{
			Title: "Second", Album: "Album", Artist: "Artist", TrackNum: 2,
			Link: server.URL + "/audio/2.mp3", Cover: server.URL + "/cover.jpg",
		},
	}
	dest := t.TempDir()
	downloader := NewDownloader(
		dest,
		WithHTTPClient(server.Client()),
		WithPoolSize(2),
		WithLogger(testLogger()),
	)
	if err := downloader.Download(context.Background(), items); err != nil {
		t.Fatalf("Download() error = %v", err)
	}

	if got := audioHits.Load(); got != 2 {
		t.Errorf("audio requests = %d, want 2", got)
	}
	if got := coverHits.Load(); got != 1 {
		t.Errorf("cover requests = %d, want 1 shared by tracks", got)
	}

	for i, item := range items {
		path := filepath.Join(dest, item.SaveFileName())
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile(%q) error = %v", path, err)
		}
		if want := fmt.Sprintf("audio-%s", []string{"one", "two"}[i]); !bytes.Contains(data, []byte(want)) {
			t.Errorf("%q does not contain audio payload %q", path, want)
		}

		tag, err := id3v2.Open(path, id3v2.Options{Parse: true})
		if err != nil {
			t.Fatalf("open ID3 tag: %v", err)
		}
		if got := tag.GetTextFrame("TIT2").Text; got != item.Title {
			t.Errorf("TIT2 = %q, want %q", got, item.Title)
		}
		if got := tag.GetTextFrame("TPE1").Text; got != item.Artist {
			t.Errorf("TPE1 = %q, want %q", got, item.Artist)
		}
		if got := tag.GetTextFrame("TALB").Text; got != item.Album {
			t.Errorf("TALB = %q, want %q", got, item.Album)
		}
		if got := tag.GetTextFrame("TRCK").Text; got != fmt.Sprintf("%d", item.TrackNum) {
			t.Errorf("TRCK = %q, want %q", got, fmt.Sprintf("%d", item.TrackNum))
		}
		pictures := tag.AllFrames()["APIC"]
		if len(pictures) != 1 {
			t.Fatalf("APIC frame count = %d, want 1", len(pictures))
		}
		picture, ok := pictures[0].(id3v2.PictureFrame)
		if !ok {
			t.Fatalf("APIC frame has type %T", pictures[0])
		}
		if picture.MimeType != "image/jpeg" || !bytes.Equal(picture.Picture, testJPEG) {
			t.Errorf("APIC = mime %q, %d bytes", picture.MimeType, len(picture.Picture))
		}
		if err := tag.Close(); err != nil {
			t.Errorf("close ID3 tag: %v", err)
		}
	}
	assertNoDownloadTempFiles(t, dest)
}

func TestDownloaderSkipsExistingFile(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("new audio"))
	}))
	defer server.Close()

	item := &DownloadItem{
		Title: "Song", Album: "Album", Artist: "Artist", TrackNum: 1,
		Link: server.URL + "/audio.mp3", Cover: server.URL + "/cover.jpg",
	}
	dest := t.TempDir()
	path := filepath.Join(dest, item.SaveFileName())
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("existing audio"), 0o644); err != nil {
		t.Fatal(err)
	}

	downloader := NewDownloader(dest, WithHTTPClient(server.Client()), WithLogger(testLogger()))
	if err := downloader.Download(context.Background(), []*DownloadItem{item}); err != nil {
		t.Fatalf("Download() error = %v", err)
	}
	if got := hits.Load(); got != 0 {
		t.Errorf("HTTP requests = %d, want 0", got)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "existing audio" {
		t.Errorf("existing file was modified: %q", data)
	}
}

func TestDownloaderReplacesEmptyExistingFile(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("audio-payload"))
	}))
	defer server.Close()

	item := &DownloadItem{
		Title: "Song", Album: "Album", Artist: "Artist", TrackNum: 1,
		Link: server.URL + "/audio.mp3",
	}
	dest := t.TempDir()
	path := filepath.Join(dest, item.SaveFileName())
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	downloader := NewDownloader(dest, WithHTTPClient(server.Client()), WithLogger(testLogger()))
	if err := downloader.Download(context.Background(), []*DownloadItem{item}); err != nil {
		t.Fatalf("Download() error = %v", err)
	}
	if got := hits.Load(); got != 1 {
		t.Errorf("HTTP requests = %d, want 1", got)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("audio-payload")) {
		t.Errorf("empty file was not replaced with downloaded audio: %q", data)
	}
}

func TestDownloaderLeavesNoFilesOnFailures(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		audioStatus int
		coverStatus int
		truncate    bool
	}{
		{name: "audio HTTP error", audioStatus: http.StatusInternalServerError, coverStatus: http.StatusOK},
		{name: "cover HTTP error", audioStatus: http.StatusOK, coverStatus: http.StatusNotFound},
		{name: "truncated audio", audioStatus: http.StatusOK, coverStatus: http.StatusOK, truncate: true},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/audio.mp3":
					if tt.truncate {
						hijacker, ok := w.(http.Hijacker)
						if !ok {
							t.Error("ResponseWriter does not support hijacking")
							return
						}
						conn, buf, err := hijacker.Hijack()
						if err != nil {
							t.Errorf("Hijack() error = %v", err)
							return
						}
						_, _ = buf.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 1000\r\n\r\npartial")
						_ = buf.Flush()
						_ = conn.Close()
						return
					}
					w.WriteHeader(tt.audioStatus)
					_, _ = w.Write([]byte("audio"))
				case "/cover.jpg":
					w.WriteHeader(tt.coverStatus)
					if tt.coverStatus == http.StatusOK {
						_, _ = w.Write(testJPEG)
					}
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()

			item := &DownloadItem{
				Title: "Song", Album: "Album", Artist: "Artist", TrackNum: 1,
				Link: server.URL + "/audio.mp3", Cover: server.URL + "/cover.jpg",
			}
			dest := t.TempDir()
			downloader := NewDownloader(dest, WithHTTPClient(server.Client()), WithLogger(testLogger()))
			err := downloader.Download(context.Background(), []*DownloadItem{item})
			if err == nil {
				t.Fatal("Download() error = nil, want failure")
			}
			if !tt.truncate && !errors.Is(err, ErrUnexpectedHTTPStatus) {
				t.Errorf("Download() error = %v, want ErrUnexpectedHTTPStatus", err)
			}
			if _, statErr := os.Stat(filepath.Join(dest, item.SaveFileName())); !errors.Is(statErr, os.ErrNotExist) {
				t.Errorf("final file exists or stat failed: %v", statErr)
			}
			assertNoDownloadTempFiles(t, dest)
		})
	}
}

func TestDownloaderAggregatesErrorsAndKeepsSuccessfulTracks(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/audio/ok") {
			_, _ = w.Write([]byte("audio-payload"))
			return
		}
		http.Error(w, "failed", http.StatusInternalServerError)
	}))
	defer server.Close()

	okItem := &DownloadItem{
		Title: "OK", Album: "Album", Artist: "Artist", TrackNum: 1,
		Link: server.URL + "/audio/ok.mp3",
	}
	badItem := &DownloadItem{
		Title: "Bad", Album: "Album", Artist: "Artist", TrackNum: 2,
		Link: server.URL + "/audio/bad.mp3",
	}
	dest := t.TempDir()
	downloader := NewDownloader(dest, WithHTTPClient(server.Client()), WithPoolSize(2), WithLogger(testLogger()))
	err := downloader.Download(context.Background(), []*DownloadItem{okItem, badItem})
	if err == nil {
		t.Fatal("Download() error = nil, want failure")
	}
	if !strings.Contains(err.Error(), "/audio/bad.mp3") {
		t.Errorf("Download() error = %q, want failing URL", err)
	}
	if _, statErr := os.Stat(filepath.Join(dest, okItem.SaveFileName())); statErr != nil {
		t.Errorf("successful track was not saved: %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(dest, badItem.SaveFileName())); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("failed track exists or stat failed: %v", statErr)
	}
	assertNoDownloadTempFiles(t, dest)
}

func TestDownloaderRejectsDuplicateDestinations(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer server.Close()

	item := &DownloadItem{
		Title: "Song", Album: "Album", Artist: "Artist", TrackNum: 1,
		Link: server.URL + "/audio.mp3",
	}
	duplicate := *item
	downloader := NewDownloader(t.TempDir(), WithHTTPClient(server.Client()), WithLogger(testLogger()))
	err := downloader.Download(context.Background(), []*DownloadItem{item, &duplicate})
	if !errors.Is(err, ErrDuplicateDestination) {
		t.Fatalf("Download() error = %v, want ErrDuplicateDestination", err)
	}
	if got := hits.Load(); got != 0 {
		t.Errorf("HTTP requests = %d, want 0", got)
	}
}

func TestDownloaderValidatesInput(t *testing.T) {
	t.Parallel()

	dest := t.TempDir()
	downloader := NewDownloader(dest, WithLogger(testLogger()))

	if err := downloader.Download(context.Background(), nil); !errors.Is(err, ErrNoTracks) {
		t.Errorf("Download(nil) error = %v, want ErrNoTracks", err)
	}
	if err := downloader.Download(context.Background(), []*DownloadItem{nil}); err == nil {
		t.Error("Download(nil item) error = nil")
	}
	if err := downloader.Download(context.Background(), []*DownloadItem{{
		Title: "Song", Artist: "Artist", Album: "Album",
	}}); !errors.Is(err, ErrDownloadLinkIsEmpty) {
		t.Errorf("Download(empty link) error = %v, want ErrDownloadLinkIsEmpty", err)
	}
	if err := downloader.Download(context.Background(), []*DownloadItem{{
		Title: "Song", Artist: "Artist", Album: "Album", Link: "file:///tmp/song.mp3",
	}}); !errors.Is(err, ErrInvalidHTTPURL) {
		t.Errorf("Download(file URL) error = %v, want ErrInvalidHTTPURL", err)
	}

	badPool := NewDownloader(dest, WithPoolSize(0), WithLogger(testLogger()))
	if err := badPool.Download(context.Background(), []*DownloadItem{{
		Title: "Song", Artist: "Artist", Album: "Album", Link: "https://media.example/song.mp3",
	}}); !errors.Is(err, ErrInvalidPoolSize) {
		t.Errorf("Download(pool 0) error = %v, want ErrInvalidPoolSize", err)
	}
}

func TestWriteTagWithoutCoverOrTrackNumber(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "song.mp3")
	item := &DownloadItem{Title: "Song", Album: "Album", Artist: "Artist"}
	if err := os.WriteFile(path, []byte("audio-payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteTag(path, item); err != nil {
		t.Fatalf("WriteTag() error = %v", err)
	}

	tag, err := id3v2.Open(path, id3v2.Options{Parse: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tag.Close() }()

	if got := tag.GetTextFrame("TIT2").Text; got != "Song" {
		t.Errorf("TIT2 = %q, want Song", got)
	}
	if got := tag.GetTextFrame("TRCK").Text; got != "" {
		t.Errorf("TRCK = %q, want empty for standalone track", got)
	}
	if frames := tag.AllFrames()["APIC"]; len(frames) != 0 {
		t.Errorf("APIC frame count = %d, want 0 without a cover URL", len(frames))
	}
}

func TestDownloadFileAndAsyncDownloadReturnErrors(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "failed", http.StatusBadGateway)
	}))
	defer server.Close()

	item := &DownloadItem{
		Title: "Song", Album: "Album", Artist: "Artist", TrackNum: 1,
		Link: server.URL + "/audio.mp3",
	}
	if err := DownloadFile(item.Link, item, t.TempDir()); !errors.Is(err, ErrUnexpectedHTTPStatus) {
		t.Errorf("DownloadFile() error = %v, want ErrUnexpectedHTTPStatus", err)
	}
	if err := AsyncDownload([]*DownloadItem{item}, t.TempDir()); !errors.Is(err, ErrUnexpectedHTTPStatus) {
		t.Errorf("AsyncDownload() error = %v, want ErrUnexpectedHTTPStatus", err)
	}
}

func assertNoDownloadTempFiles(t *testing.T, root string) {
	t.Helper()

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(entry.Name(), ".bcdl-") {
			t.Errorf("temporary download file left behind: %s", path)
		}
		return nil
	})
	if err != nil {
		t.Errorf("WalkDir() error = %v", err)
	}
}

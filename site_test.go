package bcdl

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSiteClientFetchesAlbum(t *testing.T) {
	t.Parallel()

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/album/test-album" {
			http.NotFound(w, r)
			return
		}
		tralbum := fmt.Sprintf(`{
			"artist": "Test Artist",
			"current": {"title": "Test Album"},
			"trackinfo": [
				{
					"title": "First Track",
					"track_num": 1,
					"file": {"mp3-128": "%s/audio/1.mp3"}
				},
				{
					"title": "Second Track",
					"track_num": 2,
					"artist": "Guest Artist",
					"file": {"mp3-128": "%s/audio/2.mp3"}
				}
			]
		}`, server.URL, server.URL)
		_, _ = fmt.Fprintf(w, `<html><body>
			<div id="name-section"><h2 class="trackTitle">Ignored</h2></div>
			<div id="tralbumArt"><a href="/images/cover.jpg"></a></div>
			<script type="application/json" data-tralbum="%s"></script>
		</body></html>`, html.EscapeString(tralbum))
	}))
	defer server.Close()

	client := NewSiteClient(server.Client(), testLogger())
	got, err := client.Fetch(context.Background(), BandcampLink{
		URL:    server.URL + "/album/test-album",
		Type:   TypeAlbum,
		Artist: "test",
		Slug:   "test-album",
	})
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}

	if got.Type != TypeAlbum || got.Title != "Test Album" || got.Artist != "Test Artist" {
		t.Errorf("release metadata = %+v", got)
	}
	if got.Album != "Test Album" {
		t.Errorf("Album = %q, want Test Album", got.Album)
	}
	if want := server.URL + "/images/cover.jpg"; got.Cover != want {
		t.Errorf("Cover = %q, want %q", got.Cover, want)
	}
	if len(got.DownloadItems) != 2 {
		t.Fatalf("len(DownloadItems) = %d, want 2", len(got.DownloadItems))
	}

	first := got.DownloadItems[0]
	if first.Title != "First Track" || first.TrackNum != 1 || first.Artist != "Test Artist" {
		t.Errorf("first track = %+v", first)
	}
	if first.Album != "Test Album" || first.Cover != got.Cover {
		t.Errorf("first track album/cover = %+v", first)
	}
	if want := server.URL + "/audio/1.mp3"; first.Link != want {
		t.Errorf("first track link = %q, want %q", first.Link, want)
	}

	second := got.DownloadItems[1]
	if second.Title != "Second Track" || second.Artist != "Guest Artist" || second.TrackNum != 2 {
		t.Errorf("second track = %+v", second)
	}
}

func TestSiteClientFetchesSong(t *testing.T) {
	t.Parallel()

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tralbum := fmt.Sprintf(`{
			"artist": "Test Artist",
			"current": {"title": "Single Track"},
			"trackinfo": [
				{
					"title": "Single Track",
					"track_num": null,
					"file": {"mp3-128": "%s/audio/single.mp3"}
				}
			]
		}`, server.URL)
		_, _ = fmt.Fprintf(w, `<html><body>
			<div id="name-section">
				<h2 class="trackTitle">Single Track</h2>
				<h3 class="albumTitle"><span><a href="/album/parent"><span class="fromAlbum">Parent Album</span></a></span></h3>
			</div>
			<div id="tralbumArt"><a href="/images/song.jpg"></a></div>
			<script data-tralbum="%s"></script>
		</body></html>`, html.EscapeString(tralbum))
	}))
	defer server.Close()

	client := NewSiteClient(server.Client(), testLogger())
	got, err := client.Fetch(context.Background(), BandcampLink{
		URL:  server.URL + "/track/test-song",
		Type: TypeSong,
	})
	if err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if got.Title != "Single Track" || got.Album != "Parent Album" || got.Artist != "Test Artist" {
		t.Errorf("release metadata = %+v", got)
	}
	if len(got.DownloadItems) != 1 {
		t.Fatalf("len(DownloadItems) = %d, want 1", len(got.DownloadItems))
	}
	track := got.DownloadItems[0]
	if track.TrackNum != 0 {
		t.Errorf("TrackNum = %d, want 0 for a standalone track", track.TrackNum)
	}
	if track.Album != "Parent Album" || track.Title != "Single Track" || track.Artist != "Test Artist" {
		t.Errorf("track metadata = %+v", track)
	}
}

func TestSiteClientReportsMalformedPages(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		body    string
		wantErr error
	}{
		{
			name:    "missing metadata script",
			body:    `<html><body><h1>Not an album</h1></body></html>`,
			wantErr: ErrMetadataNotFound,
		},
		{
			name:    "invalid metadata JSON",
			body:    `<script data-tralbum="{"></script>`,
			wantErr: ErrMalformedMetadata,
		},
		{
			name:    "no tracks",
			body:    `<script data-tralbum='{"artist":"Artist","current":{"title":"Album"},"trackinfo":[]}'></script>`,
			wantErr: ErrNoTracks,
		},
		{
			name:    "missing download link",
			body:    `<script data-tralbum='{"artist":"Artist","current":{"title":"Album"},"trackinfo":[{"title":"Song","track_num":1,"file":{}}]}'></script>`,
			wantErr: ErrDownloadLinkIsEmpty,
		},
		{
			name:    "unsupported download scheme",
			body:    `<script data-tralbum='{"artist":"Artist","current":{"title":"Album"},"trackinfo":[{"title":"Song","track_num":1,"file":{"mp3-128":"file:///tmp/song.mp3"}}]}'></script>`,
			wantErr: ErrInvalidHTTPURL,
		},
		{
			name:    "missing title",
			body:    `<script data-tralbum='{"artist":"Artist","trackinfo":[{"track_num":1,"file":{"mp3-128":"https://media.example/song.mp3"}}]}'></script>`,
			wantErr: ErrIncompleteMetadata,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			client := NewSiteClient(server.Client(), testLogger())
			_, err := client.Fetch(context.Background(), BandcampLink{
				URL:  server.URL + "/album/test",
				Type: TypeAlbum,
			})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Fetch() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestSiteClientChecksHTTPStatus(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	client := NewSiteClient(server.Client(), testLogger())
	_, err := client.Fetch(context.Background(), BandcampLink{
		URL:  server.URL + "/album/test",
		Type: TypeAlbum,
	})
	if !errors.Is(err, ErrUnexpectedHTTPStatus) {
		t.Fatalf("Fetch() error = %v, want ErrUnexpectedHTTPStatus", err)
	}
	if !strings.Contains(err.Error(), "503") {
		t.Errorf("Fetch() error = %q, want status code in message", err)
	}
}

func TestSiteClientHonorsCanceledContext(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	client := NewSiteClient(server.Client(), testLogger())
	_, err := client.Fetch(ctx, BandcampLink{
		URL:  server.URL + "/album/test",
		Type: TypeAlbum,
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Fetch() error = %v, want context.Canceled", err)
	}
}

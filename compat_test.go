package bcdl

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

type rewriteToServerTransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (t *rewriteToServerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = t.target.Scheme
	clone.URL.Host = t.target.Host
	return t.base.RoundTrip(clone)
}

func TestLegacyAlbumFetchUsesUnifiedRelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `<html><body>
			<script data-tralbum='{"artist":"Artist","current":{"title":"Album"},"trackinfo":[{"title":"Song","track_num":1,"file":{"mp3-128":"https://media.example/song.mp3"}}]}'></script>
		</body></html>`)
	}))
	defer server.Close()

	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	oldClient := defaultHTTPClient
	defaultHTTPClient = &http.Client{
		Transport: &rewriteToServerTransport{target: target, base: server.Client().Transport},
	}
	defer func() { defaultHTTPClient = oldClient }()

	album := NewAlbum("https://artist.bandcamp.com/album/test-album")
	if album.Type != TypeAlbum {
		t.Fatalf("NewAlbum() Type = %v, want TypeAlbum", album.Type)
	}
	if err := album.Fetch(); err != nil {
		t.Fatalf("Fetch() error = %v", err)
	}
	if album.Title != "Album" || album.Artist != "Artist" || len(album.DownloadItems) != 1 {
		t.Fatalf("Fetch() populated album = %+v", album)
	}
	if song := NewSong("https://artist.bandcamp.com/track/song"); song.Type != TypeSong {
		t.Errorf("NewSong() Type = %v, want TypeSong", song.Type)
	}
}

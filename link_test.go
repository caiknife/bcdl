package bcdl

import (
	"errors"
	"testing"
)

func TestParseLink(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		raw        string
		wantType   LinkType
		wantURL    string
		wantArtist string
		wantSlug   string
	}{
		{
			name:       "album",
			raw:        "https://campusfive.bandcamp.com/album/hummin-to-myself",
			wantType:   TypeAlbum,
			wantURL:    "https://campusfive.bandcamp.com/album/hummin-to-myself",
			wantArtist: "campusfive",
			wantSlug:   "hummin-to-myself",
		},
		{
			name:       "song",
			raw:        "https://shirttailstompers.bandcamp.com/track/sweets",
			wantType:   TypeSong,
			wantURL:    "https://shirttailstompers.bandcamp.com/track/sweets",
			wantArtist: "shirttailstompers",
			wantSlug:   "sweets",
		},
		{
			name:       "canonicalizes host and strips query and fragment",
			raw:        "  https://Shirt-Tail.bandcamp.com/album/thats-my-kick/?from=share#top  ",
			wantType:   TypeAlbum,
			wantURL:    "https://shirt-tail.bandcamp.com/album/thats-my-kick",
			wantArtist: "shirt-tail",
			wantSlug:   "thats-my-kick",
		},
		{
			name:       "allows common slug characters",
			raw:        "https://artist.bandcamp.com/track/a_b-c.d",
			wantType:   TypeSong,
			wantURL:    "https://artist.bandcamp.com/track/a_b-c.d",
			wantArtist: "artist",
			wantSlug:   "a_b-c.d",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseLink(tt.raw)
			if err != nil {
				t.Fatalf("ParseLink() error = %v", err)
			}
			if got.Type != tt.wantType {
				t.Errorf("Type = %v, want %v", got.Type, tt.wantType)
			}
			if got.URL != tt.wantURL {
				t.Errorf("URL = %q, want %q", got.URL, tt.wantURL)
			}
			if got.Artist != tt.wantArtist {
				t.Errorf("Artist = %q, want %q", got.Artist, tt.wantArtist)
			}
			if got.Slug != tt.wantSlug {
				t.Errorf("Slug = %q, want %q", got.Slug, tt.wantSlug)
			}
		})
	}
}

func TestParseLinkRejectsInvalidURLs(t *testing.T) {
	t.Parallel()

	tests := []string{
		"",
		"not a URL",
		"http://artist.bandcamp.com/album/release",
		"https://artist.bandcamp.com.evil.example/album/release",
		"https://evilbandcamp.com/album/release",
		"https://artist.bandcamp.com/album",
		"https://artist.bandcamp.com/album/",
		"https://artist.bandcamp.com/album/release/extra",
		"https://artist.bandcamp.com/music/release",
		"https://artist.bandcamp.com/album/..",
		"https://user@artist.bandcamp.com/album/release",
		"https://artist.bandcamp.com:443/album/release",
		"https://artist.sub.bandcamp.com/album/release",
		"https://-artist.bandcamp.com/album/release",
		"https://the_artist.bandcamp.com/album/release",
	}

	for _, raw := range tests {
		raw := raw
		t.Run(raw, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseLink(raw); !errors.Is(err, ErrInvalidBandCampLink) {
				t.Fatalf("ParseLink(%q) error = %v, want ErrInvalidBandCampLink", raw, err)
			}
		})
	}
}

func TestLegacyLinkPredicates(t *testing.T) {
	t.Parallel()

	if !IsAlbumLink("https://artist.bandcamp.com/album/release") {
		t.Fatal("IsAlbumLink() = false, want true")
	}
	if !IsSongLink("https://artist.bandcamp.com/track/song") {
		t.Fatal("IsSongLink() = false, want true")
	}
	if IsAlbumLink("https://artist.bandcamp.com/track/song") {
		t.Fatal("IsAlbumLink() accepted a song link")
	}
	if IsSongLink("https://artist.bandcamp.com/album/release") {
		t.Fatal("IsSongLink() accepted an album link")
	}
}

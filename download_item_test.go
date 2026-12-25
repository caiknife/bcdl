package bcdl

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

func TestDownloadItemSanitizesPaths(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		item DownloadItem
	}{
		{
			name: "illegal characters and separators",
			item: DownloadItem{
				Artist:   `../AC/DC`,
				Album:    `../..:Live?`,
				Title:    `A/B\C|D*E"F<G>H`,
				TrackNum: 7,
			},
		},
		{
			name: "dot-only components",
			item: DownloadItem{
				Artist: "..",
				Album:  ".",
				Title:  " ... ",
			},
		},
		{
			name: "windows reserved names",
			item: DownloadItem{
				Artist: "CON",
				Album:  "lpt1.txt",
				Title:  "aux",
			},
		},
		{
			name: "control characters and trailing dots",
			item: DownloadItem{
				Artist: "Artist\x00Name\u0085...",
				Album:  "Album\nName ",
				Title:  "Track\tName. ",
			},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			item := tt.item
			dirs := strings.Split(item.SavePath(), string(filepath.Separator))
			if len(dirs) != 2 {
				t.Fatalf("SavePath() = %q, want exactly two path components", item.SavePath())
			}
			for _, dir := range dirs {
				if dir == "" || dir == "." || dir == ".." {
					t.Errorf("unsafe directory component %q in %q", dir, item.SavePath())
				}
				if strings.ContainsAny(dir, `/\`) {
					t.Errorf("directory component contains a separator: %q", dir)
				}
				if strings.HasSuffix(dir, ".") || strings.HasSuffix(dir, " ") {
					t.Errorf("directory component has a trailing dot or space: %q", dir)
				}
				if strings.IndexFunc(dir, unicode.IsControl) >= 0 {
					t.Errorf("directory component contains a control character: %q", dir)
				}
			}

			name := item.FileName()
			if strings.ContainsAny(name, `/\`) {
				t.Errorf("FileName() contains a separator: %q", name)
			}
			if !strings.HasSuffix(name, ".mp3") {
				t.Errorf("FileName() = %q, want .mp3 suffix", name)
			}
			if strings.HasPrefix(name, "00 - ") {
				t.Errorf("FileName() contains a zero-valued track number: %q", name)
			}
			if strings.IndexFunc(name, unicode.IsControl) >= 0 {
				t.Errorf("FileName() contains a control character: %q", name)
			}

			dest := t.TempDir()
			full := filepath.Join(dest, item.SaveFileName())
			rel, err := filepath.Rel(dest, full)
			if err != nil {
				t.Fatalf("Rel() error = %v", err)
			}
			if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				t.Fatalf("SaveFileName() escaped destination: %q", rel)
			}
		})
	}
}

func TestDownloadItemFallbacksAndFormatting(t *testing.T) {
	t.Parallel()

	item := DownloadItem{Artist: "Artist", Album: "Album", Title: "Song", TrackNum: 3}
	if got, want := item.SavePath(), filepath.Join("Artist", "Album"); got != want {
		t.Errorf("SavePath() = %q, want %q", got, want)
	}
	if got, want := item.FileName(), "03 - Artist - Song.mp3"; got != want {
		t.Errorf("FileName() = %q, want %q", got, want)
	}

	single := DownloadItem{Artist: "Artist", Album: "Single", Title: "Song"}
	if got, want := single.FileName(), "Artist - Song.mp3"; got != want {
		t.Errorf("FileName() without track number = %q, want %q", got, want)
	}

	empty := DownloadItem{}
	if got, want := empty.SavePath(), filepath.Join("Unknown Artist", "Unknown Album"); got != want {
		t.Errorf("SavePath() fallback = %q, want %q", got, want)
	}
	if got, want := empty.FileName(), "Unknown Artist - Unknown Track.mp3"; got != want {
		t.Errorf("FileName() fallback = %q, want %q", got, want)
	}
}

func TestDownloadItemTruncatesLongNames(t *testing.T) {
	t.Parallel()

	item := DownloadItem{
		Artist:   strings.Repeat("艺术家", 100),
		Album:    strings.Repeat("专辑", 100),
		Title:    strings.Repeat("歌曲", 100),
		TrackNum: 12,
	}
	if got := item.FileName(); len(got) > 255 || !utf8.ValidString(got) {
		t.Errorf("FileName() length = %d, valid UTF-8 = %v", len(got), utf8.ValidString(got))
	}
	for _, component := range strings.Split(item.SavePath(), string(filepath.Separator)) {
		if len(component) > 255 || !utf8.ValidString(component) {
			t.Errorf("directory component length = %d, valid UTF-8 = %v", len(component), utf8.ValidString(component))
		}
	}
}

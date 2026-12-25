package bcdl

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

type DownloadItem struct {
	Title    string `json:"title"`
	Album    string `json:"album"`
	Artist   string `json:"artist"`
	Cover    string `json:"cover"`
	TrackNum int    `json:"track_num"`
	Link     string `json:"link"`
}

func (d *DownloadItem) CoverURL() string {
	return d.Cover
}

func (d *DownloadItem) AllArtistsTag() string {
	return d.Artist
}

func (d *DownloadItem) String() string {
	data, err := json.Marshal(d)
	if err != nil {
		return fmt.Sprintf("%+v", *d)
	}
	return string(data)
}

const invalidCharacterReplacement = ", "

func sanitizePathComponent(value, fallback string) string {
	var b strings.Builder
	for _, r := range value {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteString(invalidCharacterReplacement)
			continue
		}
		b.WriteRune(r)
	}

	value = strings.Join(strings.Fields(b.String()), " ")
	for {
		replaced := strings.NewReplacer(", ,", ", ", ",,", ", ").Replace(value)
		if replaced == value {
			break
		}
		value = replaced
	}
	value = strings.Trim(value, " ,")
	value = strings.TrimRight(value, " .")
	if value == "" {
		return fallback
	}
	if isWindowsReservedName(value) {
		value = "_" + value
	}
	value = truncateUTF8(value, maxNameBytes)
	value = strings.TrimRight(value, " .")
	if value == "" {
		return fallback
	}
	return value
}

func isWindowsReservedName(value string) bool {
	base := value
	if dot := strings.IndexByte(base, '.'); dot >= 0 {
		base = base[:dot]
	}
	base = strings.ToUpper(strings.TrimSpace(base))
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) {
		return base[3] >= '1' && base[3] <= '9'
	}
	return false
}

func truncateUTF8(value string, maxBytes int) string {
	if len(value) <= maxBytes {
		return value
	}
	value = value[:maxBytes]
	for !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}

func (d *DownloadItem) SavePath() string {
	artist := sanitizePathComponent(d.Artist, "Unknown Artist")
	album := sanitizePathComponent(d.Album, "Unknown Album")
	return filepath.Join(artist, album)
}

func (d *DownloadItem) FileName() string {
	artist := sanitizePathComponent(d.Artist, "Unknown Artist")
	title := sanitizePathComponent(d.Title, "Unknown Track")
	if d.TrackNum > 0 {
		return fmt.Sprintf("%02d - %s - %s.mp3", d.TrackNum, artist, title)
	}
	return fmt.Sprintf("%s - %s.mp3", artist, title)
}

func (d *DownloadItem) SaveFileName() string {
	return filepath.Join(d.SavePath(), d.FileName())
}

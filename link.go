package bcdl

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

type LinkType int

const (
	TypeSong LinkType = iota + 1
	TypeAlbum
)

// BandcampLink is a validated and canonicalized Bandcamp release link.
type BandcampLink struct {
	URL    string
	Type   LinkType
	Artist string
	Slug   string
}

var (
	artistLabelPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	slugPattern        = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// ParseLink validates a Bandcamp album or track URL and returns its canonical
// form. Query strings and fragments are discarded.
func ParseLink(raw string) (BandcampLink, error) {
	raw = strings.TrimSpace(raw)
	invalid := func() (BandcampLink, error) {
		return BandcampLink{}, fmt.Errorf("%w: %q", ErrInvalidBandCampLink, raw)
	}

	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || !strings.EqualFold(u.Scheme, "https") || u.User != nil {
		return invalid()
	}

	host := strings.ToLower(u.Hostname())
	if host == "" || !strings.EqualFold(u.Host, host) || u.Port() != "" {
		return invalid()
	}

	artist, ok := strings.CutSuffix(host, ".bandcamp.com")
	if !ok || !artistLabelPattern.MatchString(artist) {
		return invalid()
	}

	path := strings.TrimSuffix(u.Path, "/")
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) != 2 || !slugPattern.MatchString(parts[1]) {
		return invalid()
	}

	var linkType LinkType
	switch parts[0] {
	case "track":
		linkType = TypeSong
	case "album":
		linkType = TypeAlbum
	default:
		return invalid()
	}

	return BandcampLink{
		URL:    "https://" + host + "/" + parts[0] + "/" + parts[1],
		Type:   linkType,
		Artist: artist,
		Slug:   parts[1],
	}, nil
}

func IsAlbumLink(link string) bool {
	parsed, err := ParseLink(link)
	return err == nil && parsed.Type == TypeAlbum
}

func IsSongLink(link string) bool {
	parsed, err := ParseLink(link)
	return err == nil && parsed.Type == TypeSong
}

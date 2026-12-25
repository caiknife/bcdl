package bcdl

import (
	"context"
	"log/slog"
)

// Album and Song are kept as aliases for callers of the original package API.
// New code should use Release and ParseLink directly.
type Album = Release
type Song = Release

func NewAlbum(link string) *Album {
	return &Release{
		Type:          TypeAlbum,
		URL:           link,
		DownloadItems: []*DownloadItem{},
	}
}

func NewSong(link string) *Song {
	return &Release{
		Type:          TypeSong,
		URL:           link,
		DownloadItems: []*DownloadItem{},
	}
}

// Fetch populates the release using the default HTTP client. Use SiteClient or
// Task when a custom client, logger, context, or proxy is required.
func (r *Release) Fetch() error {
	link, err := ParseLink(r.URL)
	if err != nil {
		return err
	}
	if r.Type != 0 && r.Type != link.Type {
		return ErrInvalidLinkType
	}
	release, err := NewSiteClient(defaultHTTPClient, slog.Default()).Fetch(context.Background(), link)
	if err != nil {
		return err
	}
	*r = *release
	return nil
}

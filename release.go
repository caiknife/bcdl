package bcdl

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Release is the unified metadata model for a Bandcamp album or track.
type Release struct {
	Type          LinkType        `json:"type"`
	Title         string          `json:"title"`
	Artist        string          `json:"artist"`
	Album         string          `json:"album,omitempty"`
	Cover         string          `json:"cover"`
	URL           string          `json:"url"`
	DownloadItems []*DownloadItem `json:"download_items"`
}

func (r *Release) String() string {
	data, err := json.Marshal(r)
	if err != nil {
		return fmt.Sprintf("%+v", *r)
	}
	return string(data)
}

func (r *Release) Info() string {
	tracks := make([]string, 0, len(r.DownloadItems))
	for _, item := range r.DownloadItems {
		if item == nil {
			continue
		}
		if item.TrackNum > 0 {
			tracks = append(tracks, fmt.Sprintf("%02d-%s", item.TrackNum, item.Title))
			continue
		}
		tracks = append(tracks, item.Title)
	}
	return fmt.Sprintf("艺人[%s] 专辑[%s] 曲目[%s]", r.Artist, r.AlbumTitle(), strings.Join(tracks, ", "))
}

// AlbumTitle returns the release title or the parent album name for a song.
func (r *Release) AlbumTitle() string {
	if r.Type == TypeSong && r.Album != "" {
		return r.Album
	}
	return r.Title
}

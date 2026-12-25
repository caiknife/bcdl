package bcdl

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/sirupsen/logrus"
)

// SiteClient fetches and parses public Bandcamp release pages.
type SiteClient struct {
	client HTTPDoer
	logger *logrus.Logger
}

func NewSiteClient(client HTTPDoer, logger *logrus.Logger) *SiteClient {
	if client == nil {
		client = defaultHTTPClient
	}
	if logger == nil {
		logger = defaultLogger
	}
	return &SiteClient{client: client, logger: logger}
}

type tralbumData struct {
	Artist     string `json:"artist"`
	AlbumTitle string `json:"album_title"`
	Current    struct {
		Title  string `json:"title"`
		Artist string `json:"artist"`
	} `json:"current"`
	TrackInfo []struct {
		File struct {
			MP3 string `json:"mp3-128"`
		} `json:"file"`
		Artist   string `json:"artist"`
		Title    string `json:"title"`
		TrackNum int    `json:"track_num"`
	} `json:"trackinfo"`
}

func (c *SiteClient) Fetch(ctx context.Context, link BandcampLink) (*Release, error) {
	switch link.Type {
	case TypeAlbum, TypeSong:
	default:
		return nil, ErrInvalidLinkType
	}
	if ctx == nil {
		ctx = context.Background()
	}

	kind := "专辑"
	if link.Type == TypeSong {
		kind = "单曲"
	}
	c.logger.WithField("url", link.URL).Info("正在解析" + kind)

	resp, err := get(ctx, c.client, link.URL)
	if err != nil {
		return nil, fmt.Errorf("fetch page: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := readLimited(resp.Body, maxPageBytes)
	if err != nil {
		return nil, fmt.Errorf("read page: %w", err)
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("parse page HTML: %w", err)
	}
	return parseRelease(link, doc)
}

func parseRelease(link BandcampLink, doc *goquery.Document) (*Release, error) {
	script := doc.Find("script[data-tralbum]").First()
	raw, ok := script.Attr("data-tralbum")
	if !ok || strings.TrimSpace(raw) == "" {
		return nil, ErrMetadataNotFound
	}

	var data tralbumData
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrMalformedMetadata, err)
	}
	if len(data.TrackInfo) == 0 {
		return nil, ErrNoTracks
	}

	title := firstNonEmpty(
		data.Current.Title,
		doc.Find("div#name-section h2.trackTitle").First().Text(),
	)
	if title == "" {
		return nil, fmt.Errorf("%w: release title is empty", ErrIncompleteMetadata)
	}

	artist := firstNonEmpty(
		data.Artist,
		data.Current.Artist,
		doc.Find("div#name-section h3.albumTitle > span:last-child > a").First().Text(),
		doc.Find("div#name-section h3 > span > a").First().Text(),
	)
	if artist == "" {
		artist = "Unknown Artist"
	}

	album := title
	if link.Type == TypeSong {
		album = firstNonEmpty(
			data.AlbumTitle,
			doc.Find("h3.albumTitle span.fromAlbum").First().Text(),
			title,
		)
	}

	cover := ""
	if coverRef, ok := doc.Find("div#tralbumArt a").First().Attr("href"); ok && strings.TrimSpace(coverRef) != "" {
		resolved, err := resolveHTTPURL(link.URL, coverRef)
		if err != nil {
			return nil, fmt.Errorf("resolve cover URL: %w", err)
		}
		cover = resolved
	}

	release := &Release{
		Type:          link.Type,
		Title:         title,
		Artist:        artist,
		Album:         album,
		Cover:         cover,
		URL:           link.URL,
		DownloadItems: make([]*DownloadItem, 0, len(data.TrackInfo)),
	}
	for i, track := range data.TrackInfo {
		itemTitle := strings.TrimSpace(track.Title)
		if itemTitle == "" {
			if link.Type == TypeSong && len(data.TrackInfo) == 1 {
				itemTitle = title
			} else {
				return nil, fmt.Errorf("%w: track %d title is empty", ErrIncompleteMetadata, i+1)
			}
		}

		rawLink := strings.TrimSpace(track.File.MP3)
		if rawLink == "" {
			return nil, fmt.Errorf("%w: track %q", ErrDownloadLinkIsEmpty, itemTitle)
		}
		downloadURL, err := resolveHTTPURL(link.URL, rawLink)
		if err != nil {
			return nil, fmt.Errorf("resolve download URL for track %q: %w", itemTitle, err)
		}

		trackArtist := firstNonEmpty(track.Artist, artist)
		trackNum := track.TrackNum
		if link.Type == TypeAlbum && trackNum <= 0 {
			trackNum = i + 1
		}
		release.DownloadItems = append(release.DownloadItems, &DownloadItem{
			Title:    itemTitle,
			Album:    album,
			Artist:   trackArtist,
			Cover:    cover,
			TrackNum: trackNum,
			Link:     downloadURL,
		})
	}
	return release, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

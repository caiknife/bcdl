package bcdl

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/sirupsen/logrus"
)

type releaseSource interface {
	Fetch(context.Context, BandcampLink) (*Release, error)
}

type itemDownloader interface {
	Download(context.Context, []*DownloadItem) error
}

type Task struct {
	Link string   `json:"link"`
	Type LinkType `json:"type"`

	Tmp    bool `json:"tmp"`
	DryRun bool `json:"dry_run"`

	destDir    string
	proxy      string
	poolSize   int
	logger     *logrus.Logger
	client     *http.Client
	fetcher    releaseSource
	downloader itemDownloader
}

type TaskOption func(*Task)

func NewTask(link string, opts ...TaskOption) (*Task, error) {
	parsed, err := ParseLink(link)
	if err != nil {
		return nil, err
	}
	task := &Task{
		Link:     link,
		Type:     parsed.Type,
		poolSize: DefaultPoolSize,
		logger:   defaultLogger,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(task)
		}
	}
	if task.poolSize <= 0 {
		return nil, ErrInvalidPoolSize
	}

	dir := "."
	if task.Tmp {
		dir = filepath.Join(".", "tmp")
	}
	task.destDir, err = filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve destination: %w", err)
	}
	return task, nil
}

func (t *Task) Download() error {
	return t.DownloadContext(context.Background())
}

func (t *Task) DownloadContext(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	link, err := t.resolveLink()
	if err != nil {
		return err
	}
	if err := t.ensureDependencies(); err != nil {
		return err
	}
	if t.client != nil {
		defer t.client.CloseIdleConnections()
	}

	release, err := t.fetcher.Fetch(ctx, link)
	if err != nil {
		return fmt.Errorf("fetch release: %w", err)
	}
	if release == nil {
		return fmt.Errorf("%w: fetch returned no release", ErrIncompleteMetadata)
	}
	if t.DryRun {
		t.log().Info(release.Info())
		return nil
	}
	if err := t.downloader.Download(ctx, release.DownloadItems); err != nil {
		return fmt.Errorf("download music: %w", err)
	}
	return nil
}

func (t *Task) resolveLink() (BandcampLink, error) {
	link, err := ParseLink(t.Link)
	if err != nil {
		return BandcampLink{}, err
	}
	if t.Type != TypeSong && t.Type != TypeAlbum {
		return BandcampLink{}, ErrInvalidLinkType
	}
	if link.Type != t.Type {
		return BandcampLink{}, ErrInvalidLinkType
	}
	return link, nil
}

func (t *Task) ensureDependencies() error {
	if t.fetcher != nil && t.downloader != nil {
		return nil
	}
	client, err := newHTTPClient(t.proxy)
	if err != nil {
		return err
	}
	t.client = client
	if t.fetcher == nil {
		t.fetcher = NewSiteClient(client, t.log())
	}
	if t.downloader == nil {
		t.downloader = NewDownloader(
			t.destDir,
			WithHTTPClient(client),
			WithPoolSize(t.poolSize),
			WithLogger(t.log()),
		)
	}
	return nil
}

func (t *Task) log() *logrus.Logger {
	if t.logger != nil {
		return t.logger
	}
	return defaultLogger
}

func OptionDryRun(dryRun bool) TaskOption {
	return func(t *Task) {
		t.DryRun = dryRun
	}
}

func OptionTmp(tmp bool) TaskOption {
	return func(t *Task) {
		t.Tmp = tmp
	}
}

func OptionProxy(proxy string) TaskOption {
	return func(t *Task) {
		t.proxy = strings.TrimSpace(proxy)
	}
}

func OptionPoolSize(size int) TaskOption {
	return func(t *Task) {
		t.poolSize = size
	}
}

func OptionLogger(logger *logrus.Logger) TaskOption {
	return func(t *Task) {
		if logger != nil {
			t.logger = logger
		}
	}
}

var (
	_ releaseSource  = (*SiteClient)(nil)
	_ itemDownloader = (*Downloader)(nil)
)

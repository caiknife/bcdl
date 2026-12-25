package bcdl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/bogem/id3v2/v2"
	"github.com/sirupsen/logrus"
)

type Downloader struct {
	destDir  string
	client   HTTPDoer
	logger   *logrus.Logger
	poolSize int
}

type DownloaderOption func(*Downloader)

func WithHTTPClient(client HTTPDoer) DownloaderOption {
	return func(d *Downloader) {
		if client != nil {
			d.client = client
		}
	}
}

func WithLogger(logger *logrus.Logger) DownloaderOption {
	return func(d *Downloader) {
		if logger != nil {
			d.logger = logger
		}
	}
}

func WithPoolSize(size int) DownloaderOption {
	return func(d *Downloader) {
		d.poolSize = size
	}
}

func NewDownloader(destDir string, opts ...DownloaderOption) *Downloader {
	d := &Downloader{
		destDir:  destDir,
		client:   defaultHTTPClient,
		logger:   defaultLogger,
		poolSize: DefaultPoolSize,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(d)
		}
	}
	return d
}

type downloadPlan struct {
	item *DownloadItem
	link string
	path string
}

// Download writes all items into the configured destination. Independent
// failures are aggregated, and successful tracks are kept.
func (d *Downloader) Download(ctx context.Context, items []*DownloadItem) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if d.poolSize <= 0 {
		return ErrInvalidPoolSize
	}
	if len(items) == 0 {
		return ErrNoTracks
	}
	if d.client == nil {
		d.client = defaultHTTPClient
	}
	if d.logger == nil {
		d.logger = defaultLogger
	}

	plans, err := d.prepare(items)
	if err != nil {
		return err
	}

	workers := d.poolSize
	if workers > len(plans) {
		workers = len(plans)
	}

	jobs := make(chan int)
	errs := make([]error, len(plans))
	cache := newCoverCache(d)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for index := range jobs {
				errs[index] = d.downloadOne(ctx, plans[index], cache)
			}
		}()
	}

dispatch:
	for index := range plans {
		select {
		case <-ctx.Done():
			break dispatch
		case jobs <- index:
		}
	}
	close(jobs)
	wg.Wait()

	allErrors := make([]error, 0, len(errs)+1)
	for index, err := range errs {
		if err != nil {
			allErrors = append(allErrors, fmt.Errorf("%s: %w", plans[index].item.FileName(), err))
		}
	}
	if err := ctx.Err(); err != nil {
		allErrors = append(allErrors, err)
	}
	return errors.Join(allErrors...)
}

func (d *Downloader) prepare(items []*DownloadItem) ([]downloadPlan, error) {
	destDir := d.destDir
	if destDir == "" {
		destDir = "."
	}
	destDir, err := filepath.Abs(destDir)
	if err != nil {
		return nil, fmt.Errorf("resolve destination: %w", err)
	}

	plans := make([]downloadPlan, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	for index, item := range items {
		if item == nil {
			return nil, fmt.Errorf("%w: item %d", ErrNilDownloadItem, index)
		}
		if strings.TrimSpace(item.Link) == "" {
			return nil, fmt.Errorf("%w: item %d", ErrDownloadLinkIsEmpty, index)
		}
		link, err := validateHTTPURL(item.Link)
		if err != nil {
			return nil, fmt.Errorf("item %d: %w", index, err)
		}

		relative := item.SaveFileName()
		if !filepath.IsLocal(relative) {
			return nil, fmt.Errorf("unsafe destination path %q", relative)
		}
		finalPath := filepath.Join(destDir, relative)
		key := finalPath
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateDestination, finalPath)
		}
		seen[key] = struct{}{}
		plans = append(plans, downloadPlan{item: item, link: link, path: finalPath})
	}
	return plans, nil
}

func (d *Downloader) downloadOne(ctx context.Context, plan downloadPlan, cache *coverCache) error {
	info, err := os.Stat(plan.path)
	switch {
	case err == nil:
		if info.IsDir() {
			return fmt.Errorf("destination is a directory: %s", plan.path)
		}
		if info.Size() > 0 {
			d.logger.WithField("file", plan.item.FileName()).Warn("文件已经存在")
			return nil
		}
		d.logger.WithField("file", plan.item.FileName()).Warn("发现空文件，重新下载")
	case !errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("stat destination: %w", err)
	}

	var cover *coverData
	if strings.TrimSpace(plan.item.Cover) != "" {
		cover, err = cache.get(ctx, strings.TrimSpace(plan.item.Cover))
		if err != nil {
			return fmt.Errorf("fetch cover: %w", err)
		}
	}

	if err := os.MkdirAll(filepath.Dir(plan.path), 0o755); err != nil {
		return fmt.Errorf("create destination directory: %w", err)
	}
	d.logger.WithField("file", plan.item.FileName()).Info("开始下载文件")
	tempPath, err := d.downloadToTemp(ctx, plan)
	if err != nil {
		return err
	}
	defer func() {
		if err := os.Remove(tempPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			d.logger.WithFields(logrus.Fields{
				"file":  tempPath,
				"error": err,
			}).Warn("删除临时文件失败")
		}
	}()

	d.logger.WithField("file", plan.item.FileName()).Info("正在写入标签")
	if err := writeTagFile(tempPath, plan.item, cover); err != nil {
		return fmt.Errorf("write tags: %w", err)
	}
	if err := os.Rename(tempPath, plan.path); err != nil {
		return fmt.Errorf("move downloaded file into place: %w", err)
	}
	d.logger.WithField("file", plan.item.FileName()).Info("下载完成")
	return nil
}

func (d *Downloader) downloadToTemp(ctx context.Context, plan downloadPlan) (path string, err error) {
	resp, err := get(ctx, d.client, plan.link)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	file, err := os.CreateTemp(filepath.Dir(plan.path), ".bcdl-*.part")
	if err != nil {
		return "", fmt.Errorf("create temporary file: %w", err)
	}
	tempPath := file.Name()
	completed := false
	defer func() {
		if !completed {
			_ = file.Close()
			_ = os.Remove(tempPath)
		}
	}()

	written, err := io.Copy(file, resp.Body)
	if err != nil {
		return "", fmt.Errorf("stream audio: %w", err)
	}
	if written == 0 {
		return "", ErrEmptyResponse
	}
	if err := file.Chmod(0o644); err != nil {
		return "", fmt.Errorf("set temporary file mode: %w", err)
	}
	if err := file.Sync(); err != nil {
		return "", fmt.Errorf("sync temporary file: %w", err)
	}
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("close temporary file: %w", err)
	}
	completed = true
	return tempPath, nil
}

type coverData struct {
	data []byte
	mime string
}

type coverEntry struct {
	done chan struct{}
	data *coverData
	err  error
}

// coverCache coalesces cover downloads within a single Download call.
type coverCache struct {
	downloader *Downloader
	mu         sync.Mutex
	entries    map[string]*coverEntry
}

func newCoverCache(d *Downloader) *coverCache {
	return &coverCache{downloader: d, entries: make(map[string]*coverEntry)}
}

func (c *coverCache) get(ctx context.Context, rawURL string) (*coverData, error) {
	c.mu.Lock()
	if entry, ok := c.entries[rawURL]; ok {
		c.mu.Unlock()
		select {
		case <-entry.done:
			return entry.data, entry.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	entry := &coverEntry{done: make(chan struct{})}
	c.entries[rawURL] = entry
	c.mu.Unlock()

	data, mimeType, err := c.downloader.fetchCover(ctx, rawURL)
	if err == nil {
		entry.data = &coverData{data: data, mime: mimeType}
	}
	entry.err = err
	close(entry.done)
	return entry.data, entry.err
}

func (d *Downloader) fetchCover(ctx context.Context, rawURL string) ([]byte, string, error) {
	resp, err := get(ctx, d.client, rawURL)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := readLimited(resp.Body, maxCoverBytes)
	if err != nil {
		return nil, "", fmt.Errorf("read cover: %w", err)
	}
	if len(data) == 0 {
		return nil, "", ErrEmptyResponse
	}
	mimeType := http.DetectContentType(data)
	if semicolon := strings.IndexByte(mimeType, ';'); semicolon >= 0 {
		mimeType = mimeType[:semicolon]
	}
	if !strings.HasPrefix(mimeType, "image/") {
		return nil, "", fmt.Errorf("%w: detected %s", ErrInvalidCover, mimeType)
	}
	return data, mimeType, nil
}

func writeTagFile(path string, item *DownloadItem, cover *coverData) (returnErr error) {
	tag, err := id3v2.Open(path, id3v2.Options{Parse: true})
	if err != nil {
		return fmt.Errorf("open ID3 tag: %w", err)
	}
	defer func() {
		if err := tag.Close(); returnErr == nil && err != nil {
			returnErr = fmt.Errorf("close ID3 tag: %w", err)
		}
	}()

	tag.SetDefaultEncoding(id3v2.EncodingUTF8)
	tag.SetAlbum(item.Album)
	tag.SetTitle(item.Title)
	tag.SetArtist(item.AllArtistsTag())
	if item.TrackNum > 0 {
		tag.AddTextFrame("TRCK", id3v2.EncodingUTF8, strconv.Itoa(item.TrackNum))
	}
	if cover != nil {
		tag.AddAttachedPicture(id3v2.PictureFrame{
			Encoding:    id3v2.EncodingUTF8,
			MimeType:    cover.mime,
			PictureType: id3v2.PTFrontCover,
			Description: item.Album,
			Picture:     cover.data,
		})
	}
	if err := tag.Save(); err != nil {
		return fmt.Errorf("save ID3 tag: %w", err)
	}
	return nil
}

func WriteTag(filePath string, item *DownloadItem) error {
	if item == nil {
		return ErrNilDownloadItem
	}
	d := NewDownloader(".", WithLogger(defaultLogger))
	var cover *coverData
	if strings.TrimSpace(item.Cover) != "" {
		data, mimeType, err := d.fetchCover(context.Background(), strings.TrimSpace(item.Cover))
		if err != nil {
			return fmt.Errorf("fetch cover: %w", err)
		}
		cover = &coverData{data: data, mime: mimeType}
	}
	if err := writeTagFile(filePath, item, cover); err != nil {
		return fmt.Errorf("write tags: %w", err)
	}
	return nil
}

// AsyncDownload is kept for compatibility with the original package API.
func AsyncDownload(songs []*DownloadItem, destDir string) error {
	return NewDownloader(destDir, WithPoolSize(DefaultPoolSize)).Download(context.Background(), songs)
}

// DownloadFile downloads and tags one track. It does not mutate item.
func DownloadFile(url string, item *DownloadItem, destDir string) error {
	if item == nil {
		return ErrNilDownloadItem
	}
	cloned := *item
	cloned.Link = url
	return NewDownloader(destDir, WithPoolSize(1)).Download(
		context.Background(),
		[]*DownloadItem{&cloned},
	)
}

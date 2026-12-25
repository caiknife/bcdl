package bcdl

import (
	"errors"
)

const (
	maxPageBytes  int64 = 10 << 20
	maxCoverBytes int64 = 10 << 20
	maxNameBytes        = 120
)

var (
	ErrInputLinksAreEmpty   = errors.New("请输入下载链接")
	ErrInvalidBandCampLink  = errors.New("请输入正确的BandCamp链接")
	ErrInvalidLinkType      = errors.New("该链接不能下载歌曲")
	ErrDownloadLinkIsEmpty  = errors.New("下载链接为空")
	ErrInvalidHTTPURL       = errors.New("不是有效的 HTTP(S) 地址")
	ErrUnexpectedHTTPStatus = errors.New("HTTP 请求失败")
	ErrResponseTooLarge     = errors.New("响应内容超过大小限制")
	ErrMetadataNotFound     = errors.New("页面中未找到 Bandcamp 元数据")
	ErrMalformedMetadata    = errors.New("bandcamp 元数据格式错误")
	ErrIncompleteMetadata   = errors.New("bandcamp 元数据不完整")
	ErrNoTracks             = errors.New("未找到可下载的曲目")
	ErrInvalidPoolSize      = errors.New("下载并发数 pool 必须大于 0")
	ErrDuplicateDestination = errors.New("存在重复的下载目标文件")
	ErrInvalidCover         = errors.New("封面不是受支持的图片")
	ErrEmptyResponse        = errors.New("响应内容为空")
	ErrInvalidProxy         = errors.New("代理地址无效")
	ErrNilDownloadItem      = errors.New("下载条目不能为空")
)

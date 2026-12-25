package bcdl

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
)

func TestNewConsoleLoggerUsesColoredText(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer
	logger := NewConsoleLogger(&output)

	formatter, ok := logger.Formatter.(*logrus.TextFormatter)
	if !ok {
		t.Fatalf("formatter type = %T, want *logrus.TextFormatter", logger.Formatter)
	}
	if !formatter.ForceColors || formatter.DisableColors {
		t.Fatalf("formatter color settings = ForceColors:%v DisableColors:%v", formatter.ForceColors, formatter.DisableColors)
	}

	logger.WithField("file", "song.mp3").Info("开始下载文件")
	got := output.String()
	if !strings.Contains(got, "\x1b[") {
		t.Errorf("log output has no ANSI color codes: %q", got)
	}
	plain := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(got, "")
	if !strings.Contains(plain, "开始下载文件") {
		t.Errorf("log output does not contain the message: %q", plain)
	}
	if !strings.Contains(plain, "file=song.mp3") {
		t.Errorf("log output does not contain the field: %q", plain)
	}
	if strings.HasPrefix(strings.TrimSpace(plain), "{") {
		t.Errorf("log output is JSON, want console text: %q", plain)
	}
}

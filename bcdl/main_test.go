package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestRunReturnsNonZeroWhenNoLinks(t *testing.T) {
	var stderr bytes.Buffer
	if code := run(context.Background(), []string{"bcdl"}, &stderr); code == 0 {
		t.Fatal("run() exit code = 0, want non-zero")
	}
	if !strings.Contains(stderr.String(), "请输入下载链接") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestRunReportsEveryInvalidLink(t *testing.T) {
	var stderr bytes.Buffer
	args := []string{
		"bcdl",
		"https://invalid-one.example/album/a",
		"https://invalid-two.example/track/b",
	}
	if code := run(context.Background(), args, &stderr); code == 0 {
		t.Fatal("run() exit code = 0, want non-zero")
	}
	output := stderr.String()
	for _, link := range args[1:] {
		if !strings.Contains(output, link) {
			t.Errorf("stderr does not mention %q: %q", link, output)
		}
	}
}

func TestRunRejectsNonPositivePool(t *testing.T) {
	var stderr bytes.Buffer
	code := run(context.Background(), []string{
		"bcdl", "--pool", "0", "https://artist.bandcamp.com/album/release",
	}, &stderr)
	if code == 0 {
		t.Fatal("run() exit code = 0, want non-zero")
	}
	if !strings.Contains(stderr.String(), "pool") {
		t.Errorf("stderr = %q, want pool validation error", stderr.String())
	}
}

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/urfave/cli/v3"

	"github.com/caiknife/bcdl"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stderr io.Writer) int {
	if stderr == nil {
		stderr = io.Discard
	}
	command := newCommandWithLogger(newLogger(stderr))
	command.ErrWriter = stderr
	if err := command.Run(ctx, args); err != nil {
		_, _ = fmt.Fprintln(stderr, "bcdl:", err)
		return 1
	}
	return 0
}

func newLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelInfo}))
}

func newCommandWithLogger(logger *slog.Logger) *cli.Command {
	if logger == nil {
		logger = slog.Default()
	}
	return &cli.Command{
		Name:      "Bandcamp 歌曲下载工具",
		Usage:     "下载 Bandcamp 专辑和单曲",
		ArgsUsage: "<专辑或单曲链接>...",
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:    "info",
				Aliases: []string{"i"},
				Usage:   "仅打印下载信息，不下载文件",
			},
			&cli.BoolFlag{
				Name:    "tmp",
				Aliases: []string{"t"},
				Usage:   "下载到当前目录下的 tmp 目录",
			},
			&cli.IntFlag{
				Name:    "pool",
				Aliases: []string{"p"},
				Usage:   "同时下载的曲目数量（必须大于 0）",
				Value:   bcdl.DefaultPoolSize,
			},
		},
		Action: actionWithLogger(logger),
	}
}

func actionWithLogger(logger *slog.Logger) cli.ActionFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return func(ctx context.Context, command *cli.Command) error {
		links := command.Args().Slice()
		if len(links) == 0 {
			return bcdl.ErrInputLinksAreEmpty
		}
		poolSize := command.Int("pool")
		if poolSize <= 0 {
			return fmt.Errorf("%w: %d", bcdl.ErrInvalidPoolSize, poolSize)
		}

		if ctx == nil {
			ctx = context.Background()
		}
		var errs []error
		for _, link := range links {
			task, err := bcdl.NewTask(
				link,
				bcdl.OptionDryRun(command.Bool("info")),
				bcdl.OptionTmp(command.Bool("tmp")),
				bcdl.OptionPoolSize(poolSize),
				bcdl.OptionLogger(logger),
			)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", link, err))
				continue
			}
			if err := task.DownloadContext(ctx); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", link, err))
			}
		}
		return errors.Join(errs...)
	}
}

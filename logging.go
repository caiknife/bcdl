package bcdl

import (
	"io"
	"os"
	"time"

	"github.com/sirupsen/logrus"
)

// NewConsoleLogger returns a logrus logger configured for human-readable
// console output. Log levels and fields are rendered as colored text.
func NewConsoleLogger(w io.Writer) *logrus.Logger {
	if w == nil {
		w = io.Discard
	}
	logger := logrus.New()
	logger.SetOutput(w)
	logger.SetLevel(logrus.InfoLevel)
	logger.SetFormatter(&logrus.TextFormatter{
		ForceColors:            true,
		DisableColors:          false,
		DisableQuote:           true,
		FullTimestamp:          true,
		TimestampFormat:        time.DateTime,
		DisableLevelTruncation: true,
		PadLevelText:           true,
	})
	return logger
}

var defaultLogger = NewConsoleLogger(os.Stderr)

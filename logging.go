package gosta

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// Level.
type Level int

const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarn
	LevelError
)

func (l Level) String() string {
	switch l {
	case LevelDebug:
		return "DEBUG"
	case LevelInfo:
		return "INFO"
	case LevelWarn:
		return "WARN"
	case LevelError:
		return "ERROR"
	}
	return "INFO"
}

var (
	logMu    sync.Mutex
	logLevel = LevelDebug
	logFile  string
)

// SetLogLevel.
func SetLogLevel(l Level) { logMu.Lock(); logLevel = l; logMu.Unlock() }

// SetLogFile.
func SetLogFile(path string) { logMu.Lock(); logFile = path; logMu.Unlock() }

func log(level Level, format string, args ...any) {
	logMu.Lock()
	lvl := logLevel
	f := logFile
	logMu.Unlock()
	if level < lvl {
		return
	}
	msg := fmt.Sprintf(format, args...)
	ts := time.Now().Format("2006-01-02 15:04:05")
	line := "[" + ts + "] " + level.String() + ". " + msg
	fmt.Fprintln(os.Stderr, line)
	if f != "" {
		if fh, err := os.OpenFile(f, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			fmt.Fprintln(fh, line)
			fh.Close()
		}
	}
}

func DebugLog(format string, args ...any) { log(LevelDebug, format, args...) }
func Info(format string, args ...any)     { log(LevelInfo, format, args...) }
func Warn(format string, args ...any)     { log(LevelWarn, format, args...) }
func Error(format string, args ...any)    { log(LevelError, format, args...) }

// Package logx mimics the Python logging setup used by mksetupini:
// messages go to stderr as "<prog>: <message>", WARNING and above by default.
package logx

import (
	"fmt"
	"io"
	"os"
	"sync"
)

type Level int

const (
	DEBUG   Level = 10
	INFO    Level = 20
	WARNING Level = 30
	ERROR   Level = 40
)

var (
	mu        sync.Mutex
	threshold           = WARNING
	out       io.Writer = os.Stderr
	prog                = "mksetupini"
)

// Setup configures the logger.
func Setup(program string, level Level, w io.Writer) {
	mu.Lock()
	defer mu.Unlock()
	prog = program
	threshold = level
	if w != nil {
		out = w
	}
}

// SetLevel changes the threshold.
func SetLevel(l Level) { mu.Lock(); threshold = l; mu.Unlock() }

// Log emits a message at the given level.
func Log(l Level, format string, args ...any) {
	mu.Lock()
	defer mu.Unlock()
	if l < threshold {
		return
	}
	fmt.Fprintf(out, "%s: %s\n", prog, fmt.Sprintf(format, args...))
}

func Debug(f string, a ...any)   { Log(DEBUG, f, a...) }
func Info(f string, a ...any)    { Log(INFO, f, a...) }
func Warning(f string, a ...any) { Log(WARNING, f, a...) }
func Error(f string, a ...any)   { Log(ERROR, f, a...) }

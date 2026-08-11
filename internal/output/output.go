// Package output serializes and decorates command output.
package output

import (
	"bytes"
	"fmt"
	"io"
	"sync"

	"github.com/kensonjohnson/troupe/internal/command"
)

// Prefix selects the label shown before output lines.
type Prefix string

const (
	PrefixIndex Prefix = "index"
	PrefixName  Prefix = "name"
	PrefixNone  Prefix = "none"
)

var labelColorCodes = map[string]string{
	"black":   "30",
	"red":     "31",
	"green":   "32",
	"yellow":  "33",
	"blue":    "34",
	"magenta": "35",
	"cyan":    "36",
	"white":   "37",
}

// ValidLabelColor reports whether color can be used for a command label.
func ValidLabelColor(color string) bool {
	_, ok := labelColorCodes[color]
	return ok
}

// Options controls output decoration.
type Options struct {
	Prefix Prefix
	Color  bool
	Raw    bool
}

// Printer produces independently buffered writers whose completed lines cannot
// interleave with each other.
type Printer struct {
	out  io.Writer
	err  io.Writer
	opts Options
	mu   sync.Mutex
}

// New returns an output printer.
func New(out, err io.Writer, opts Options) *Printer {
	return &Printer{out: out, err: err, opts: opts}
}

// Writer returns a writer for one command's stdout or stderr.
func (p *Printer) Writer(cmd command.Command, index int, stderr bool) io.WriteCloser {
	destination := p.out
	if stderr {
		destination = p.err
	}
	return &lineWriter{printer: p, destination: destination, label: p.label(cmd, index), color: cmd.Color}
}

// Lifecycle writes an attributed lifecycle message to stderr. Raw mode omits
// these messages so it remains suitable for piping command output unchanged.
func (p *Printer) Lifecycle(cmd command.Command, index int, message string) {
	if p.opts.Raw {
		return
	}
	p.writeDecorated(p.err, p.label(cmd, index), cmd.Color, message)
}

func (p *Printer) label(cmd command.Command, index int) string {
	if p.opts.Prefix == PrefixName && cmd.Name != "" {
		return cmd.Name
	}
	return fmt.Sprintf("%d", index+1)
}

type lineWriter struct {
	printer     *Printer
	destination io.Writer
	label       string
	color       string
	buffer      bytes.Buffer
}

func (w *lineWriter) Write(data []byte) (int, error) {
	written := len(data)
	_, _ = w.buffer.Write(data)
	for {
		lineEnd := bytes.IndexByte(w.buffer.Bytes(), '\n')
		if lineEnd < 0 {
			return written, nil
		}
		line := string(w.buffer.Next(lineEnd + 1))
		if err := w.printer.write(w.destination, w.label, w.color, line); err != nil {
			return written, err
		}
	}
}

func (w *lineWriter) Close() error {
	if w.buffer.Len() == 0 {
		return nil
	}
	line := w.buffer.String()
	w.buffer.Reset()
	return w.printer.write(w.destination, w.label, w.color, line)
}

func (p *Printer) write(destination io.Writer, label, color, line string) error {
	if p.opts.Raw || p.opts.Prefix == PrefixNone {
		p.mu.Lock()
		defer p.mu.Unlock()
		_, err := io.WriteString(destination, line)
		return err
	}
	return p.writeDecorated(destination, label, color, line)
}

func (p *Printer) writeDecorated(destination io.Writer, label, color, line string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	prefix := label
	if p.opts.Color {
		code := labelColorCodes[color]
		if code == "" {
			code = labelColorCodes["cyan"]
		}
		prefix = "\x1b[" + code + "m" + prefix + "\x1b[0m"
	}
	_, err := fmt.Fprintf(destination, "[%s] %s", prefix, line)
	return err
}

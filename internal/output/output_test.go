package output

import (
	"bytes"
	"io"
	"testing"

	"github.com/kensonjohnson/troupe/internal/command"
)

func TestCommandColorOverridesDefaultLabelColor(t *testing.T) {
	var stdout, stderr bytes.Buffer
	printer := New(&stdout, &stderr, Options{Prefix: PrefixName, Color: true})
	writer := printer.Writer(command.Command{Name: "api", Color: "red"}, 0, false)
	if _, err := io.WriteString(writer, "ready\n"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if got, want := stdout.String(), "[\x1b[31mapi\x1b[0m] ready\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestWriterBuffersFragmentsAndSerializesLines(t *testing.T) {
	var stdout, stderr bytes.Buffer
	printer := New(&stdout, &stderr, Options{Prefix: PrefixIndex})
	first := printer.Writer(command.Command{}, 0, false)
	second := printer.Writer(command.Command{}, 1, false)

	if _, err := io.WriteString(first, "on"); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(second, "two\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(first, "e\n"); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}

	if got, want := stdout.String(), "[2] two\n[1] one\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

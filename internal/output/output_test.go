package output

import (
	"bytes"
	"io"
	"testing"

	"github.com/kensonjohnson/troupe/internal/command"
)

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

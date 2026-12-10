package csvexport

import (
	"bytes"
	"strings"
	"testing"
)

func TestWriterWritesBOMAndHeader(t *testing.T) {
	var buf bytes.Buffer
	w := New(&buf)
	if err := w.WriteHeader([]string{"name", "amount"}); err != nil {
		t.Fatalf("WriteHeader: %v", err)
	}
	if err := w.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	got := buf.String()
	if !strings.HasPrefix(got, "\ufeff") {
		t.Fatalf("output missing UTF-8 BOM: %q", got)
	}
	if !strings.Contains(got, "name,amount") {
		t.Fatalf("output missing header: %q", got)
	}
}

func TestWriterQuotesCells(t *testing.T) {
	var buf bytes.Buffer
	w := New(&buf)
	if err := w.WriteHeader([]string{"name"}); err != nil {
		t.Fatalf("WriteHeader: %v", err)
	}
	if err := w.WriteRow([]string{`Cement, 50kg "premium"`}); err != nil {
		t.Fatalf("WriteRow: %v", err)
	}
	if err := w.Flush(); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	want := `"Cement, 50kg ""premium"""` + "\n"
	if !strings.HasSuffix(buf.String(), want) {
		t.Fatalf("output = %q, want suffix %q", buf.String(), want)
	}
}

func TestSafeCellNeutralizesFormulas(t *testing.T) {
	for _, value := range []string{"=SUM(A1)", "+cmd", "-2+3", "@import", "\tvalue", "\rvalue"} {
		if got := SafeCell(value); got != "'"+value {
			t.Fatalf("SafeCell(%q) = %q, want apostrophe prefix", value, got)
		}
	}
	for _, value := range []string{"", "hello", "123", "2026-12-10", "-450.50", "+12", "0.99"} {
		if got := SafeCell(value); got != value {
			t.Fatalf("SafeCell(%q) = %q, want unchanged", value, got)
		}
	}
}

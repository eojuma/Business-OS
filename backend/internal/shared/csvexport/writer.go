// Package csvexport writes spreadsheet-friendly CSV streams.
package csvexport

import (
	"encoding/csv"
	"io"
	"strconv"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// Writer wraps encoding/csv with a UTF-8 BOM, RFC 4180 quoting, and a guard
// against spreadsheet formula injection.
type Writer struct {
	out io.Writer
	csv *csv.Writer
}

// New creates a CSV writer over w.
func New(w io.Writer) *Writer {
	return &Writer{out: w, csv: csv.NewWriter(w)}
}

// WriteHeader writes the UTF-8 BOM followed by the header row. Call it before
// WriteRow so Excel detects the file as UTF-8.
func (w *Writer) WriteHeader(columns []string) error {
	if _, err := w.out.Write(utf8BOM); err != nil {
		return err
	}
	return w.csv.Write(columns)
}

// WriteRow writes a data row after neutralizing spreadsheet formulas in every
// cell. Values that start with a formula trigger are prefixed with an
// apostrophe so spreadsheets treat them as text.
func (w *Writer) WriteRow(cells []string) error {
	safe := make([]string, len(cells))
	for i, cell := range cells {
		safe[i] = SafeCell(cell)
	}
	return w.csv.Write(safe)
}

// Flush pushes buffered rows to the underlying writer and reports the first
// error encountered while writing.
func (w *Writer) Flush() error {
	w.csv.Flush()
	return w.csv.Error()
}

// SafeCell prefixes text that a spreadsheet would otherwise evaluate.
func SafeCell(value string) string {
	if value == "" {
		return value
	}
	switch value[0] {
	case '+', '-':
		if _, err := strconv.ParseFloat(value, 64); err == nil {
			return value
		}
		return "'" + value
	case '=', '@', '\t', '\r':
		return "'" + value
	default:
		return value
	}
}

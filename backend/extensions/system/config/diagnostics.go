package config

import (
	"bytes"
	"encoding/json"
	"io"

	"github.com/reina0721/dokidoki/backend/extensions/system/config/internal/section"
)

// TerminalDiagnostics preserves the names of historic configuration inputs at
// the five executable boundaries. Values and arbitrary errors never enter it.
func TerminalDiagnostics(w io.Writer) io.Writer {
	if w == nil {
		return nil
	}
	return terminalWriter{w}
}

type terminalWriter struct{ dst io.Writer }

func (w terminalWriter) Write(data []byte) (int, error) {
	var record struct{ Field, Owner, Msg string }
	original := len(data)
	if json.Unmarshal(data, &record) == nil && (record.Msg == "server stopped" || record.Msg == "maintenance failed") {
		owner, field := DiagnosticLocation(record.Owner, record.Field)
		if field != record.Field {
			data = replaceAttribute(data, "field", record.Field, field)
		}
		if owner != record.Owner {
			data = replaceAttribute(data, "owner", record.Owner, owner)
		}
	}
	n, err := w.dst.Write(data)
	if err != nil {
		return 0, err
	}
	if n != len(data) {
		return 0, io.ErrShortWrite
	}
	return original, nil
}
func replaceAttribute(data []byte, k, from, to string) []byte {
	return bytes.Replace(data, []byte(`"`+k+`":"`+from+`"`), []byte(`"`+k+`":"`+to+`"`), 1)
}

// DiagnosticLocation renders only the exact input and owner that supplied a
// legacy setting. New and unrelated fields keep their original location.
func DiagnosticLocation(owner, field string) (string, string) {
	if previous, ok := section.PreviousField(field); ok {
		field = previous
		if id := section.PreviousOwner(owner); id != "" {
			owner = id
		}
	}
	return owner, field
}

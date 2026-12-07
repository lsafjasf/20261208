// Package csvx reads import files as physical lines while preserving the
// exact original bytes of every line. The pipeline contract is one CSV
// record per physical line (no embedded newlines inside quoted fields).
package csvx

import (
	"bytes"
	"encoding/csv"
	"io"

	"github.com/lsafjasf/20261208/internal/model"
)

// ReadRawLines splits data into physical lines. The header is line 1 and is
// parsed with encoding/csv; every later line becomes a model.RawRow whose
// Raw field is the exact line bytes without the trailing EOL/CR.
func ReadRawLines(data []byte) (header []string, rows []model.RawRow, err error) {
	lines := bytes.Split(data, []byte{'\n'})
	// A trailing newline produces one final empty split element; drop it so
	// it is not counted as a record.
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return nil, nil, io.EOF
	}

	headerRaw := bytes.TrimSuffix(lines[0], []byte{'\r'})
	headerParse := headerRaw
	if len(headerParse) >= 3 && headerParse[0] == 0xEF && headerParse[1] == 0xBB && headerParse[2] == 0xBF {
		headerParse = headerParse[3:]
	}
	header, err = parseLine(headerParse)
	if err != nil {
		return nil, nil, &HeaderError{LineNo: 1, Err: err}
	}

	seq := 0
	for i, line := range lines[1:] {
		lineNo := i + 2
		seq++
		raw := bytes.TrimSuffix(line, []byte{'\r'})
		row := model.RawRow{LineNo: lineNo, Raw: append([]byte(nil), raw...)}
		row.Seq = seq
		fields, perr := parseLine(raw)
		if perr != nil {
			row.ParseErr = perr.Error()
			row.Fields = fields
		} else {
			row.Fields = fields
		}
		rows = append(rows, row)
	}
	return header, rows, nil
}

// parseLine parses a single physical line as one CSV record. FieldsPerRecord
// is disabled because column-count mismatches are reported as row issues
// rather than hard reader errors.
func parseLine(line []byte) ([]string, error) {
	reader := csv.NewReader(bytes.NewReader(line))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	return reader.Read()
}

// HeaderError marks an unparseable header line.
type HeaderError struct {
	LineNo int
	Err    error
}

func (e *HeaderError) Error() string {
	return "csv header parse failed at line " + itoa(e.LineNo) + ": " + e.Err.Error()
}

func (e *HeaderError) Unwrap() error { return e.Err }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

package eval

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// maxLine bounds one JSONL line, so a malformed file cannot exhaust memory.
const maxLine = 1 << 20

// LoadJSONL reads cases, one JSON object per line:
//
//	{"name":"handle-errors","input":"how do I handle errors in go","expect":{"match":"go.errors.check"},"split":"verify"}
//
// Blank lines are skipped. Decoding is strict: unknown fields and trailing
// data are errors. Every case is validated and names must be unique. Errors
// name the line.
func LoadJSONL(r io.Reader) ([]Case, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), maxLine)
	var cases []Case
	for line := 1; sc.Scan(); line++ {
		b := bytes.TrimSpace(sc.Bytes())
		if len(b) == 0 {
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		var c Case
		if err := dec.Decode(&c); err != nil {
			return nil, fmt.Errorf("imnetia/eval: line %d: %w", line, err)
		}
		if dec.More() {
			return nil, fmt.Errorf("imnetia/eval: line %d: more than one JSON value", line)
		}
		if err := c.Validate(); err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		cases = append(cases, c)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("imnetia/eval: %w", err)
	}
	if err := ValidateAll(cases); err != nil {
		return nil, err
	}
	return cases, nil
}

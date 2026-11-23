package verification

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// writeReference turns the implementation's output for one pcap into JSON
// lines at path, one per client hello.
func writeReference(referenceOutput, name, path string) error {
	var referenceLines bytes.Buffer
	decoder := json.NewDecoder(strings.NewReader(referenceOutput))
	for {
		var stream map[string]any
		if err := decoder.Decode(&stream); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return fmt.Errorf("reference output for %s: %w", name, err)
		}

		ja4, ok := stream["JA4.1"]
		if !ok {
			continue
		}

		referenceJSON, err := referenceLine(stream, ja4, name)
		if err != nil {
			return err
		}

		referenceLines.Write(append(referenceJSON, '\n'))
	}

	if err := os.WriteFile(path+".tmp", referenceLines.Bytes(), 0o644); err != nil {
		return err
	}

	return os.Rename(path+".tmp", path)
}

// referenceLine is one client hello of the implementation's output as a JSON
// line.
func referenceLine(stream map[string]any, ja4 any, name string) ([]byte, error) {
	sourcePort, err := strconv.Atoi(fmt.Sprint(stream["srcport"]))
	if err != nil {
		return nil, err
	}

	destinationPort, err := strconv.Atoi(fmt.Sprint(stream["dstport"]))
	if err != nil {
		return nil, err
	}

	return json.Marshal(map[string]any{
		"filename": name,
		"src":      stream["src"],
		"srcport":  sourcePort,
		"dst":      stream["dst"],
		"dstport":  destinationPort,
		"ja4":      ja4,
		"ja4_r":    stream["JA4_r.1"],
	})
}

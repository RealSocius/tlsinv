package deploy

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/RealSocius/tlsinv/internal/server/model"
)

const (
	// DuckDB is pinned like Zeek: a query result is only comparable across
	// runs if the engine did not change in between.
	duckdbVersion = "v1.5.6"
	duckdbURL     = "https://github.com/duckdb/duckdb/releases/download/" + duckdbVersion + "/duckdb_cli-linux-amd64.zip"
)

// duckdbBinary downloads the pinned linux/amd64 DuckDB CLI once into the
// cache and returns its path.
func duckdbBinary(progress io.Writer) (string, error) {
	path := filepath.Join(model.CacheRoot(), "duckdb-"+duckdbVersion+"-linux-amd64")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}

	fmt.Fprintln(progress, "downloading duckdb", duckdbVersion, "for the server")
	response, err := http.Get(duckdbURL)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", duckdbURL, response.Status)
	}

	archive, err := io.ReadAll(response.Body)
	if err != nil {
		return "", err
	}

	archiveReader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return "", err
	}

	for _, entry := range archiveReader.File {
		if entry.Name != "duckdb" {
			continue
		}

		if err := extractDuckdb(entry, path); err != nil {
			return "", err
		}

		return path, nil
	}

	return "", fmt.Errorf("%s has no duckdb binary", duckdbURL)
}

// extractDuckdb writes the archive entry to path via a temporary name.
func extractDuckdb(entry *zip.File, path string) error {
	entryReader, err := entry.Open()
	if err != nil {
		return err
	}
	defer entryReader.Close()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	binary, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}

	if _, err := io.Copy(binary, entryReader); err != nil {
		binary.Close()
		return err
	}

	if err := binary.Close(); err != nil {
		return err
	}

	return os.Rename(path+".tmp", path)
}

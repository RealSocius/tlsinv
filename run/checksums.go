package run

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// rawFileCollector gathers the files SealAll seals, in walk order.
type rawFileCollector struct {
	runDirectory string
	files        []string
}

// SealAll seals meta.json and everything under raw/ and ends recording.
func (run Run) SealAll() error {
	collector := rawFileCollector{runDirectory: run.Directory, files: []string{MetaFile}}
	if err := filepath.WalkDir(run.Path(Raw), collector.collect); err != nil {
		return err
	}

	if err := run.Seal(collector.files...); err != nil {
		return err
	}

	return run.EndRecording()
}

// collect adds one walked file, relative to the run directory; directories are skipped.
func (collector *rawFileCollector) collect(filePath string, entry os.DirEntry, err error) error {
	if err != nil || entry.IsDir() {
		return err
	}

	relativePath, err := filepath.Rel(collector.runDirectory, filePath)
	collector.files = append(collector.files, relativePath)

	return err
}

// Seal adds every file not yet listed to SHA256SUMS and makes it read-only.
// Paths are relative to the run directory, where `shasum -c` is run from.
func (run Run) Seal(files ...string) error {
	sealed, err := run.sealedFiles()
	if err != nil {
		return err
	}

	checksumsPath := run.Path(Checksums)
	if _, err := os.Stat(checksumsPath); err == nil {
		if err := os.Chmod(checksumsPath, 0o644); err != nil {
			return err
		}
	}

	checksumsFile, err := os.OpenFile(checksumsPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}

	for _, file := range files {
		if sealed[file] {
			continue
		}

		if err := run.sealFile(checksumsFile, file); err != nil {
			checksumsFile.Close()
			return err
		}
	}

	if err := checksumsFile.Close(); err != nil {
		return err
	}

	return os.Chmod(checksumsPath, 0o444)
}

// sealFile appends the checksum line of file to checksumsFile and makes file read-only.
func (run Run) sealFile(checksumsFile io.Writer, file string) error {
	checksum, err := sha256File(run.Path(file))
	if err != nil {
		return err
	}

	if _, err := fmt.Fprintf(checksumsFile, "%s  %s\n", checksum, file); err != nil {
		return err
	}

	return os.Chmod(run.Path(file), 0o444)
}

// Verify returns the files whose checksum no longer matches.
func (run Run) Verify() ([]string, error) {
	checksumsFile, err := os.Open(run.Path(Checksums))
	if err != nil {
		return nil, err
	}
	defer checksumsFile.Close()

	var mismatched []string
	scanner := bufio.NewScanner(checksumsFile)
	for scanner.Scan() {
		want, file, ok := strings.Cut(scanner.Text(), "  ")
		if !ok {
			return nil, fmt.Errorf("malformed line in %s: %q", Checksums, scanner.Text())
		}

		if got, err := sha256File(run.Path(file)); err != nil || got != want {
			mismatched = append(mismatched, file)
		}
	}

	return mismatched, scanner.Err()
}

// sealedFiles is the set of files SHA256SUMS lists; empty when it does not exist yet.
func (run Run) sealedFiles() (map[string]bool, error) {
	sealed := map[string]bool{}
	checksums, err := os.ReadFile(run.Path(Checksums))
	if errors.Is(err, os.ErrNotExist) {
		return sealed, nil
	}

	if err != nil {
		return nil, err
	}

	for _, checksumLine := range strings.Split(strings.TrimSpace(string(checksums)), "\n") {
		if _, file, ok := strings.Cut(checksumLine, "  "); ok {
			sealed[file] = true
		}
	}

	return sealed, nil
}

// sha256File is the hex SHA-256 of the file at filePath.
func sha256File(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}

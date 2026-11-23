package run

import (
	"os"
	"path/filepath"
	"slices"
)

// Pcaps lists raw captures relative to the run directory, oldest first.
func (run Run) Pcaps() ([]string, error) {
	return run.regularFiles(Raw+"/*.pcap", pcapDirectory+"/*.pcap", pcapDirectory+"/*/*.pcap")
}

// Records lists the sensor's rotated Zeek logs. Each is complete once it has
// its .log.gz name, so there is nothing to wait for.
func (run Run) Records() ([]string, error) {
	return run.regularFiles(recordDirectory+"/*.log.gz", recordDirectory+"/*/*.log.gz")
}

// regularFiles lists the regular files matching the patterns, relative to the
// run. Lab runs contain directories with matching names; they are not data.
func (run Run) regularFiles(patterns ...string) ([]string, error) {
	var files []string
	for _, pattern := range patterns {
		matches, err := run.regularMatches(pattern)
		if err != nil {
			return nil, err
		}

		files = append(files, matches...)
	}

	slices.Sort(files)

	return files, nil
}

// regularMatches lists the regular files matching one pattern, relative to
// the run.
func (run Run) regularMatches(pattern string) ([]string, error) {
	matches, err := filepath.Glob(run.Path(pattern))
	if err != nil {
		return nil, err
	}

	var files []string
	for _, match := range matches {
		fileInfo, err := os.Stat(match)
		if err != nil {
			return nil, err
		}

		if !fileInfo.Mode().IsRegular() {
			continue
		}

		relativePath, _ := filepath.Rel(run.Directory, match)
		files = append(files, relativePath)
	}

	return files, nil
}

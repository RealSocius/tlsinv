package ingest

import "syscall"

// keepOpenFileLimit passes Go's raised open-file limit on to duckdb.
//
// Why:
//   - Go restores the original soft limit (often 1024) for child processes unless the program set it itself.
//   - a long site run has thousands of record files that duckdb opens at once.
func keepOpenFileLimit() error {
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
		return err
	}

	return syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit)
}

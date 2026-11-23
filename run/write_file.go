package run

import "os"

// WriteFileAtomic writes content to path through path.tmp, so path is either
// absent or complete.
func WriteFileAtomic(path string, content []byte) error {
	if err := os.WriteFile(path+".tmp", content, 0o644); err != nil {
		return err
	}

	return os.Rename(path+".tmp", path)
}

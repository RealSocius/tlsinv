// Package run is the only code that knows how a run is laid out on disk:
// runs/<UTC start>-<profile>/ with meta.json, raw/, SHA256SUMS and derived/.
// See README.md in this directory.
package run

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"
)

// Layout of every run. ProfileSite is a run a sensor opened on its own;
// StampLayout is the UTC time of run ids and file stamps.
const (
	ProfileSite = "site"
	Checksums   = "SHA256SUMS"
	MetaFile    = "meta.json"
	Raw         = "raw"
	Derived     = "derived"
	DirPattern  = "*-*"
	StampLayout = "20060102T150405Z"
)

// Zeek streams the sensor keeps as records.
const (
	StreamSSL         = "ssl"
	StreamCaptureLoss = "capture_loss"
	StreamHTTP        = "http"
)

// Tables and files derived from a run, relative to its directory.
const (
	PcapSSLDir  = Derived + "/ssl"
	PcapSSL     = Derived + "/pcap_ssl.parquet"
	SSL         = Derived + "/ssl.parquet"
	CaptureLoss = Derived + "/capture_loss.parquet"
	Provenance  = Derived + "/provenance.json"
	Labelled    = Derived + "/labelled.parquet"
	JA4Verify   = Derived + "/ja4_verify.parquet"
	Coverage    = Derived + "/coverage.parquet"
	PerHostDay  = Derived + "/per_host_day.parquet"
	Gaps        = Derived + "/gaps.parquet"
)

const (
	pcapDir   = Raw + "/pcap"
	recordDir = Raw + "/zeek"
	liveDir   = "live"
)

// PcapDir, RecordDir and LiveDir are where a sensor writes, relative to the
// run: directly in them for a site run, in a subdirectory named after the
// sensor when several record into one run.
func PcapDir(sensor string) string   { return path.Join(pcapDir, sensor) }
func RecordDir(sensor string) string { return path.Join(recordDir, sensor) }
func LiveDir(sensor string) string   { return path.Join(liveDir, sensor) }

// OracleFile is where the oracle of host writes.
func OracleFile(host string) string { return path.Join(Raw, host+".oracle.json") }

// ContainerMap is the container-to-address map taken at stamp.
func ContainerMap(stamp string) string { return path.Join(Raw, containerMapPrefix+stamp+".json") }

// ContainerMapStamp is the stamp of a ContainerMap file.
func ContainerMapStamp(file string) string {
	return strings.TrimSuffix(strings.TrimPrefix(filepath.Base(file), containerMapPrefix), ".json")
}

const containerMapPrefix = "containers."

// Run is one run directory.
type Run struct{ Dir string }

// Code identifies the tlsinv build that produced a run.
type Code struct {
	Commit string `json:"commit"`
	Dirty  bool   `json:"dirty"`
}

func root() string {
	if dir := os.Getenv("TLSINV_RUNS"); dir != "" {
		return dir
	}
	return "runs"
}

// AbsRoot is the runs directory, $TLSINV_RUNS or ./runs, made absolute.
func AbsRoot() string {
	dir, err := filepath.Abs(root())
	if err != nil {
		return root()
	}
	return dir
}

// New creates a run of profile starting now.
func New(profile string) (Run, error) { return newAt(profile, time.Now()) }

func newAt(profile string, start time.Time) (Run, error) {
	dir, err := filepath.Abs(filepath.Join(root(), start.UTC().Format(StampLayout)+"-"+profile))
	if err != nil {
		return Run{}, err
	}
	if err := checkName(dir); err != nil {
		return Run{}, err
	}
	if _, err := os.Stat(dir); err == nil {
		return Run{}, fmt.Errorf("%s exists already", dir)
	}
	return Run{dir}, os.MkdirAll(filepath.Join(dir, Raw), 0o755)
}

// Resolve accepts a run directory, a unique prefix of a run id, or "latest".
func Resolve(arg string) (Run, error) {
	if arg == "" {
		return Run{}, errors.New("a run id or directory is required")
	}
	if arg == "latest" {
		runs, err := List()
		if err != nil {
			return Run{}, err
		}
		if len(runs) == 0 {
			return Run{}, fmt.Errorf("no runs in %s (set TLSINV_RUNS to the runs directory)", AbsRoot())
		}
		return runs[len(runs)-1], nil
	}
	if info, err := os.Stat(arg); err == nil && info.IsDir() {
		return fromDir(arg)
	}
	matches, _ := filepath.Glob(filepath.Join(root(), arg+"*"))
	switch len(matches) {
	case 0:
		return Run{}, fmt.Errorf("no run matches %q in %s (set TLSINV_RUNS to the runs directory)", arg, AbsRoot())
	case 1:
		return fromDir(matches[0])
	default:
		return Run{}, fmt.Errorf("%q matches several runs: %s", arg, strings.Join(matches, ", "))
	}
}

func fromDir(path string) (Run, error) {
	dir, err := filepath.Abs(path)
	if err != nil {
		return Run{}, err
	}
	return Run{dir}, checkName(dir)
}

func checkName(dir string) error {
	if id, profile, _ := strings.Cut(filepath.Base(dir), "-"); id == "" || profile == "" {
		return fmt.Errorf("%s is not a run: its name must be <id>-<profile>", dir)
	}
	return nil
}

// List lists the runs in the runs directory, oldest first.
func List() ([]Run, error) { return ListIn(root()) }

// ListIn lists the runs in dir, oldest first.
func ListIn(dir string) ([]Run, error) {
	matches, err := filepath.Glob(filepath.Join(dir, DirPattern))
	if err != nil {
		return nil, err
	}
	slices.Sort(matches)
	runs := make([]Run, 0, len(matches))
	for _, m := range matches {
		if info, err := os.Stat(m); err == nil && info.IsDir() {
			runs = append(runs, Run{m})
		}
	}
	return runs, nil
}

// ID is the run's UTC start; Profile is what recorded it.
func (r Run) ID() string      { return strings.SplitN(filepath.Base(r.Dir), "-", 2)[0] }
func (r Run) Profile() string { return strings.SplitN(filepath.Base(r.Dir), "-", 2)[1] }

// Path joins elem onto the run directory.
func (r Run) Path(elem ...string) string {
	return filepath.Join(append([]string{r.Dir}, elem...)...)
}

// Pcaps lists raw captures relative to the run directory, oldest first.
func (r Run) Pcaps() ([]string, error) {
	return r.files(Raw+"/*.pcap", pcapDir+"/*.pcap", pcapDir+"/*/*.pcap")
}

// Open starts a run that sensors record into and Seal closes. meta is the
// recorder's description; Open adds the run id, the profile, the start and
// the tlsinv build.
func Open(profile, metaPath string) (Run, error) {
	meta := map[string]any{}
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return Run{}, err
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return Run{}, fmt.Errorf("%s: %w", metaPath, err)
	}
	code, err := CurrentCode()
	if err != nil {
		return Run{}, err
	}
	r, err := New(profile)
	if err != nil {
		return r, err
	}
	meta["id"], meta["profile"], meta["started"], meta["tlsinv"] = r.ID(), profile, time.Now().UTC().Format(time.RFC3339), code
	if err := r.WriteMeta(meta); err != nil {
		return r, err
	}
	return r, r.MarkRecording()
}

// SealAll seals meta.json and everything under raw/ and ends recording.
func (r Run) SealAll() error {
	files := []string{MetaFile}
	err := filepath.WalkDir(r.Path(Raw), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(r.Dir, path)
		files = append(files, rel)
		return err
	})
	if err != nil {
		return err
	}
	if err := r.Seal(files...); err != nil {
		return err
	}
	return r.EndRecording()
}

// While a run is recording, the newest pcap of each sensor is still being
// written and must not be processed or sealed.
const RecordingMarker = "RECORDING"

func (r Run) MarkRecording() error { return os.WriteFile(r.Path(RecordingMarker), nil, 0o644) }

func (r Run) EndRecording() error {
	err := os.Remove(r.Path(RecordingMarker))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (r Run) Recording() bool {
	_, err := os.Stat(r.Path(RecordingMarker))
	return err == nil
}

// DerivedName names what is derived from a pcap: raw/go-24.pcap is go-24,
// raw/pcap/<hour>.pcap is <hour>, raw/pcap/<sensor>/<hour>.pcap is
// <sensor>_<hour>.
func DerivedName(pcap string) string {
	name := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(pcap, Raw+"/"), "pcap/"), ".pcap")
	return strings.ReplaceAll(name, "/", "_")
}

func (r Run) WriteMeta(meta any) error {
	return WriteJSON(r.Path(MetaFile), meta)
}

func WriteJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func (r Run) ReadMeta(into any) error {
	data, err := os.ReadFile(r.Path(MetaFile))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

// Seal adds every file not yet listed to SHA256SUMS and makes it read-only.
// Paths are relative to the run directory, where `shasum -c` is run from.
func (r Run) Seal(files ...string) error {
	sealed, err := r.sealed()
	if err != nil {
		return err
	}
	sums := r.Path(Checksums)
	if _, err := os.Stat(sums); err == nil {
		if err := os.Chmod(sums, 0o644); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(sums, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	for _, file := range files {
		if sealed[file] {
			continue
		}
		sum, err := sha256File(r.Path(file))
		if err != nil {
			f.Close()
			return err
		}
		if _, err := fmt.Fprintf(f, "%s  %s\n", sum, file); err != nil {
			f.Close()
			return err
		}
		if err := os.Chmod(r.Path(file), 0o444); err != nil {
			f.Close()
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Chmod(sums, 0o444)
}

// Verify returns the files whose checksum no longer matches.
func (r Run) Verify() ([]string, error) {
	f, err := os.Open(r.Path(Checksums))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var bad []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		want, file, ok := strings.Cut(scanner.Text(), "  ")
		if !ok {
			return nil, fmt.Errorf("malformed line in %s: %q", Checksums, scanner.Text())
		}
		if got, err := sha256File(r.Path(file)); err != nil || got != want {
			bad = append(bad, file)
		}
	}
	return bad, scanner.Err()
}

// SetDerivedAside renames derived/ to derived.replaced-<UTC>/, so a rebuild
// starts empty and the tables it replaces stay available for comparison.
func (r Run) SetDerivedAside() (string, error) {
	kept := r.Path(Derived + ".replaced-" + time.Now().UTC().Format(StampLayout))
	return kept, os.Rename(r.Path(Derived), kept)
}

// RequireDerived fails when the run is not processed yet.
func (r Run) RequireDerived() error {
	if _, err := os.Stat(r.Path(SSL)); err != nil {
		return fmt.Errorf("%s: no "+SSL+", run 'tlsinv process' first", r.Dir)
	}
	return nil
}

func (r Run) sealed() (map[string]bool, error) {
	sealed := map[string]bool{}
	data, err := os.ReadFile(r.Path(Checksums))
	if errors.Is(err, os.ErrNotExist) {
		return sealed, nil
	}
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if _, file, ok := strings.Cut(line, "  "); ok {
			sealed[file] = true
		}
	}
	return sealed, nil
}

// CurrentCode reads the VCS stamp Go writes into every binary built with
// `go build` inside the repository. A binary without it cannot vouch for the
// code that produced a run, so that is an error rather than "unknown".
func CurrentCode() (Code, error) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return Code{}, errors.New("binary carries no build info")
	}
	var code Code
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			code.Commit = s.Value
		case "vcs.modified":
			code.Dirty = s.Value == "true"
		}
	}
	if code.Commit == "" {
		return Code{}, errors.New("binary carries no VCS stamp; build it with 'go build' inside the repository, not 'go run'")
	}
	return code, nil
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Completed drops the newest pcap of each sensor directory: while a run is
// recording, that one is still being written.
func Completed(pcaps []string) []string {
	newest := map[string]string{}
	for _, p := range pcaps {
		if dir := filepath.Dir(p); p > newest[dir] {
			newest[dir] = p
		}
	}
	var done []string
	for _, p := range pcaps {
		if newest[filepath.Dir(p)] != p {
			done = append(done, p)
		}
	}
	return done
}

// SealCompleted seals the pcaps a recording run has finished, so they can be
// copied off the capture host with their checksums.
func (r Run) SealCompleted() (int, error) {
	pcaps, err := r.Pcaps()
	if err != nil {
		return 0, err
	}
	if r.Recording() {
		pcaps = Completed(pcaps)
	}
	records, err := r.Records()
	if err != nil {
		return 0, err
	}
	files := append(pcaps, records...)
	return len(files), r.Seal(files...)
}

// Records lists the sensor's rotated Zeek logs. Each is complete once it has
// its .log.gz name, so there is nothing to wait for.
func (r Run) Records() ([]string, error) {
	return r.files(recordDir+"/*.log.gz", recordDir+"/*/*.log.gz")
}

// files lists the regular files matching the patterns, relative to the run.
// Lab runs contain directories with matching names; they are not data.
func (r Run) files(patterns ...string) ([]string, error) {
	var files []string
	for _, pattern := range patterns {
		matches, err := filepath.Glob(r.Path(pattern))
		if err != nil {
			return nil, err
		}
		for _, m := range matches {
			info, err := os.Stat(m)
			if err != nil {
				return nil, err
			}
			if !info.Mode().IsRegular() {
				continue
			}
			rel, _ := filepath.Rel(r.Dir, m)
			files = append(files, rel)
		}
	}
	slices.Sort(files)
	return files, nil
}

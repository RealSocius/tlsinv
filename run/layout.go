package run

import (
	"path"
	"path/filepath"
	"strings"
)

// Layout of every run.
//
// Constants:
//   - ProfileSite: profile of a run a sensor opened on its own.
//   - StampLayout: UTC time of run ids and file stamps.
const (
	ProfileSite         = "site"
	Checksums           = "SHA256SUMS"
	MetaFile            = "meta.json"
	Raw                 = "raw"
	Derived             = "derived"
	RunDirectoryPattern = "*-*"
	StampLayout         = "20060102T150405Z"
)

// Zeek streams the sensor keeps as records.
const (
	StreamSSL         = "ssl"
	StreamCaptureLoss = "capture_loss"
	StreamHTTP        = "http"
)

// Tables and files derived from a run, relative to its directory.
const (
	PcapSSLDirectory = Derived + "/ssl"
	PcapSSL          = Derived + "/pcap_ssl.parquet"
	SSL              = Derived + "/ssl.parquet"
	CaptureLoss      = Derived + "/capture_loss.parquet"
	Provenance       = Derived + "/provenance.json"
	Labelled         = Derived + "/labelled.parquet"
	JA4Verify        = Derived + "/ja4_verify.parquet"
	Coverage         = Derived + "/coverage.parquet"
	PerHostDay       = Derived + "/per_host_day.parquet"
	Gaps             = Derived + "/gaps.parquet"
)

const (
	pcapDirectory   = Raw + "/pcap"
	recordDirectory = Raw + "/zeek"
	liveDirectory   = "live"

	containerMapPrefix = "containers."
)

// PcapDirectory is where sensor writes pcaps, relative to the run.
//
// Directory:
//   - Site run: directly in raw/pcap.
//   - Shared run: a subdirectory named after the sensor.
func PcapDirectory(sensor string) string { return path.Join(pcapDirectory, sensor) }

// RecordDirectory is where sensor writes Zeek records, laid out like PcapDirectory.
func RecordDirectory(sensor string) string { return path.Join(recordDirectory, sensor) }

// LiveDirectory is where sensor keeps Zeek's open logs, laid out like PcapDirectory.
func LiveDirectory(sensor string) string { return path.Join(liveDirectory, sensor) }

// OracleFile is where the oracle of host writes.
func OracleFile(host string) string { return path.Join(Raw, host+".oracle.json") }

// ContainerMap is the container-to-address map taken at stamp.
func ContainerMap(stamp string) string { return path.Join(Raw, containerMapPrefix+stamp+".json") }

// ImageList is the image of every container of the host at stamp.
func ImageList(stamp string) string { return path.Join(Raw, "images."+stamp+".jsonl") }

// ContainerMapStamp is the stamp of a ContainerMap file.
func ContainerMapStamp(file string) string {
	return strings.TrimSuffix(strings.TrimPrefix(filepath.Base(file), containerMapPrefix), ".json")
}

package server

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/RealSocius/tlsinv/capture"
	"github.com/RealSocius/tlsinv/internal/docker"
)

const (
	// DuckDB is pinned like Zeek: a query result is only comparable across
	// runs if the engine did not change in between.
	duckdbVersion = "v1.5.6"
	duckdbURL     = "https://github.com/duckdb/duckdb/releases/download/" + duckdbVersion + "/duckdb_cli-linux-amd64.zip"
)

// Deploy installs the linux/amd64 tlsinv binary given and, if missing,
// builds the sensor image on the server.
func Deploy(s *Server, binary string, progress io.Writer) error {
	if err := s.requireSSH("deploy"); err != nil {
		return err
	}
	fmt.Fprintln(progress, "copying", binary)
	if err := s.push(binary, "/tmp/tlsinv.new"); err != nil {
		return err
	}
	if _, err := s.Run("sudo -n install -D -m 755 /tmp/tlsinv.new " + remoteBinary + " && rm /tmp/tlsinv.new && sudo -n mkdir -p " + ShellQuote(s.Runs)); err != nil {
		return err
	}
	version, err := s.Run(remoteBinary + " version")
	if err != nil {
		return err
	}
	fmt.Fprintln(progress, "installed", strings.TrimSpace(version))
	if s.Capture.Native {
		fmt.Fprintln(progress, "native capture host: tcpdump records, processing happens on", s.Processing)
		return nil
	}
	if _, err := s.Run(remoteDir + "/duckdb --version"); err != nil {
		local, err := duckdbBinary(progress)
		if err != nil {
			return err
		}
		if err := s.push(local, "/tmp/duckdb.new"); err != nil {
			return err
		}
		if _, err := s.Run("sudo -n install -m 755 /tmp/duckdb.new " + remoteDir + "/duckdb && rm /tmp/duckdb.new"); err != nil {
			return err
		}
		fmt.Fprintln(progress, "installed duckdb", duckdbVersion)
	}
	if _, err := s.Run("sudo -n docker image inspect " + docker.SensorImage + " >/dev/null 2>&1"); err == nil {
		fmt.Fprintln(progress, "sensor image present")
		return nil
	}
	fmt.Fprintln(progress, "building the sensor image on the server (compiles the JA4 plugin, takes minutes)")
	if _, err := s.Run("sudo -n " + remoteBinary + " build"); err != nil {
		return err
	}
	fmt.Fprintln(progress, "sensor image built")
	return nil
}

// LinuxBinary is the linux/amd64 tlsinv to deploy: $TLSINV_LINUX, or
// tlsinv-linux-amd64 next to this binary.
func LinuxBinary() (string, error) {
	if path := os.Getenv("TLSINV_LINUX"); path != "" {
		return path, nil
	}
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	path := filepath.Join(filepath.Dir(self), "tlsinv-linux-amd64")
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("no linux binary at %s; build it: GOOS=linux GOARCH=amd64 go build -o %s ./cmd/tlsinv", path, path)
	}
	return path, nil
}

// duckdbBinary downloads the pinned linux/amd64 DuckDB CLI once into the
// cache and returns its path.
func duckdbBinary(progress io.Writer) (string, error) {
	path := filepath.Join(cacheRoot(), "duckdb-"+duckdbVersion+"-linux-amd64")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	fmt.Fprintln(progress, "downloading duckdb", duckdbVersion, "for the server")
	resp, err := http.Get(duckdbURL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", duckdbURL, resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	for _, f := range zr.File {
		if f.Name != "duckdb" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		defer rc.Close()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		out, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return "", err
		}
		if _, err := io.Copy(out, rc); err != nil {
			out.Close()
			return "", err
		}
		if err := out.Close(); err != nil {
			return "", err
		}
		return path, os.Rename(path+".tmp", path)
	}
	return "", fmt.Errorf("%s has no duckdb binary", duckdbURL)
}

// Remove takes tlsinv off a server: the sensor, its images, the binaries.
// The runs stay: they are data, and deleting them is a separate decision.
func Remove(s *Server, progress io.Writer) error {
	if err := s.requireSSH("remove"); err != nil {
		return err
	}
	if _, err := s.Run("sudo -n " + remoteBinary + " capture status 2>/dev/null | grep -qv '^" + capture.NotRunning + "$' && sudo -n " + remoteBinary + " capture stop; true"); err != nil {
		return err
	}
	if _, err := s.Run("sudo -n docker rmi -f " + docker.SensorImage + " " + docker.VerifyImage + " >/dev/null 2>&1; sudo -n rm -rf " + remoteDir); err != nil {
		return err
	}
	fmt.Fprintf(progress, "removed tlsinv from %s; runs kept in %s\n", s.Name, s.Runs)
	return nil
}

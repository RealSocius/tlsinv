// Package labels joins the oracle's records to the handshakes of known hosts.
package labels

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/RealSocius/tlsinv/evaluate/model"
	"github.com/RealSocius/tlsinv/evaluate/sqlscript"
	"github.com/RealSocius/tlsinv/run"
)

//go:embed label.sql
var labelQuery []byte

// Label writes derived/labelled.parquet and derived/unlabelled.parquet.
func Label(recording run.Run, report io.Writer) error {
	if err := recording.RequireDerived(); err != nil {
		return err
	}

	machines, err := Machines(recording, os.Stderr)
	if err != nil {
		return err
	}

	oracleFiles, err := filepath.Glob(recording.Path(run.OracleFile("*")))
	if err != nil {
		return err
	}
	if len(oracleFiles) == 0 {
		if recording.Recording() {
			return errors.New("the run is still recording: the oracle's records are collected when it stops (tlsinv capture stop); label after that")
		}

		return errors.New("this run has no oracle records (" + run.OracleFile("*") + "), so there is nothing to label from")
	}

	if err := writeMachines(recording, machines); err != nil {
		return err
	}

	return sqlscript.Run(recording, labelQuery, report)
}

// writeMachines writes derived/machines.json, one host address and its
// validity window per line, for label.sql.
func writeMachines(recording run.Run, machines []model.Machine) error {
	machineLines := make([]string, 0, len(machines))
	for _, host := range machines {
		machineLine, err := json.Marshal(map[string]any{"host": host.Name, "ip": host.IP, "valid_from": host.From, "valid_to": host.To})
		if err != nil {
			return err
		}

		machineLines = append(machineLines, string(machineLine))
	}

	return sqlscript.WriteJSONLines(recording.Path(run.Derived, "machines.json"), machineLines)
}

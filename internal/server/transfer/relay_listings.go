package transfer

import (
	"strings"

	"github.com/RealSocius/tlsinv/internal/server/model"
	"github.com/RealSocius/tlsinv/internal/server/remote"
)

// runFiles is one run on a capture host as sealedFiles lists it, with the
// files its SHA256SUMS covers.
type runFiles struct {
	recording bool
	files     []string
}

// sealedFiles lists, per run on the capture host, the files its SHA256SUMS
// covers and whether it is still recording.
func sealedFiles(capture *model.Server) (map[string]*runFiles, error) {
	listing, err := remote.Call(capture, "sealed_files")
	if err != nil {
		return nil, err
	}

	runs := map[string]*runFiles{}
	var current *runFiles
	for _, listingLine := range remote.OutputLines(listing) {
		kind, fields, _ := strings.Cut(listingLine, " ")
		switch kind {
		case "RUN":
			id, state, _ := strings.Cut(fields, " ")
			current = &runFiles{recording: state == "recording"}
			runs[id] = current
		case "FILE":
			if current != nil {
				current.files = append(current.files, fields)
			}
		}
	}

	return runs, nil
}

// presentOn lists the files already on the processing server, as run/path.
func presentOn(processing *model.Server) (map[string]bool, error) {
	listing, err := remote.Call(processing, "present_files")
	if err != nil {
		return nil, err
	}

	present := map[string]bool{}
	for _, file := range remote.OutputLines(listing) {
		if file != "" {
			present[file] = true
		}
	}

	return present, nil
}

// Package tlsinv holds the files the CLI carries inside its binary, so that one
// binary is all a sensor host needs.
package tlsinv

import "embed"

//go:embed ground-truth/connect.bt capture/Dockerfile evaluate/*.sql evaluate/verify/Dockerfile resolve/boost/Dockerfile resolve/boost/boost.py
var Files embed.FS

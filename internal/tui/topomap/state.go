// Package topomap is the Map tab: who calls whom, from live or processed
// data.
package topomap

// Tab is the Map tab: who calls whom; showProcessed draws the processed runs
// even while live data exists.
type Tab struct {
	showProcessed bool
	scroll        int
}

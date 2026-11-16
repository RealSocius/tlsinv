// Package resolve turns labelled observations into a calibrated statement of
// which stack opened a connection, and measures how good that statement is.
// See README.md in this directory.
package resolve

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/RealSocius/tlsinv/internal/duck"
	"github.com/RealSocius/tlsinv/run"
	"gopkg.in/yaml.v3"
)

// observation is one connection: where it came from, when, what the sensor saw and
// what the oracle says opened it.
type observation struct {
	Host  string            `json:"host"`
	T     float64           `json:"t"`
	Label string            `json:"label"`
	F     [nFeatures]string `json:"features"`
}

const (
	featJA4 = iota
	featJA4S
	featPort
	featSNI
	nFeatures
)

var featureNames = [nFeatures]string{"ja4", "ja4s", "port", "sni"}

// regimes are the feature sets the same model is fitted on: the client
// fingerprint alone, without and with the server name.
var regimes = []regime{
	{"R1", []int{featJA4}},
	{"R2", []int{featJA4, featJA4S, featPort}},
	{"R3", []int{featJA4, featJA4S, featPort, featSNI}},
}

// dedupFeats are the finest regime's features. Observations are
// deduplicated once on them, so every regime predicts the same observations
// and the regimes can be compared.
var dedupFeats = regimes[len(regimes)-1].feats

type regime struct {
	name  string
	feats []int
}

// Label levels: the process name itself, or its TLS stack from the stacks file.
const (
	LevelProgram = "program"
	LevelStack   = "stack"
)

// load reads the labelled handshakes of a run and maps each program to its
// label at the given level: "program" keeps the process name, "stack" maps
// it through the stacks file. A stack can depend on the distribution
// release, as wget's does (OpenSSL on Ubuntu 24.04, GnuTLS on 26.04); the
// release of each host comes from the run's meta.json.
func load(runDir, stacksFile, level string) ([]observation, error) {
	var rows []struct {
		TS                         float64
		Host, JA4, JA4S, Port, SNI string
		Comm                       string
	}
	if err := duck.JSON(runDir, `SELECT s.ts, l.host, s.ja4, coalesce(s.ja4s, '') AS ja4s,
		CAST(s."id.resp_p" AS VARCHAR) AS port, coalesce(s.server_name, '') AS sni, l.comm
		FROM '`+run.SSL+`' s JOIN '`+run.Labelled+`' l USING (uid)
		WHERE s.ja4 IS NOT NULL ORDER BY s.ts, s.uid`, &rows); err != nil {
		return nil, fmt.Errorf("%s: %w (run 'tlsinv process' and 'tlsinv label' first)", runDir, err)
	}
	var stacks map[string]string
	switch level {
	case LevelProgram:
	case LevelStack:
		var err error
		if stacks, err = readStacks(stacksFile); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("label level %q: use program or stack", level)
	}
	var meta struct {
		Machines []struct{ Name, Release string }
	}
	if data, err := os.ReadFile(runDir + "/" + run.MetaFile); err == nil {
		if err := json.Unmarshal(data, &meta); err != nil {
			return nil, err
		}
	}
	release := map[string]string{}
	for _, m := range meta.Machines {
		release[m.Name] = m.Release
	}
	obs := make([]observation, 0, len(rows))
	for _, r := range rows {
		label := r.Comm
		if stacks != nil {
			var ok bool
			if label, ok = stacks[r.Comm+"@"+release[r.Host]]; !ok {
				if label, ok = stacks[r.Comm]; !ok {
					return nil, fmt.Errorf("program %q on %s (release %q) has no stack in %s", r.Comm, r.Host, release[r.Host], stacksFile)
				}
			}
		}
		obs = append(obs, observation{Host: r.Host, T: r.TS, Label: label, F: [nFeatures]string{r.JA4, r.JA4S, r.Port, r.SNI}})
	}
	return obs, nil
}

// readStacks reads program,stack[,release] lines; a line with a release
// applies only to hosts of that release and takes precedence.
func readStacks(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	records, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, err
	}
	stacks := map[string]string{}
	for i, r := range records {
		if i == 0 && r[0] == "program" {
			continue
		}
		switch len(r) {
		case 2:
			stacks[r[0]] = r[1]
		case 3:
			key := r[0]
			if r[2] != "" {
				key += "@" + r[2]
			}
			stacks[key] = r[1]
		default:
			return nil, fmt.Errorf("%s line %d: want program,stack[,release]", path, i+1)
		}
	}
	return stacks, nil
}

// dedup folds repeated observations of the same host, label and feature
// values within one window of the given length into the first of them. A
// client that calls the same target every few seconds is one piece of
// evidence per window, not hundreds.
func dedup(obs []observation, feats []int, window time.Duration) []observation {
	seen := map[string]bool{}
	var out []observation
	for _, o := range obs {
		key := o.Host + "\x00" + o.Label + "\x00" + strconv.FormatInt(int64(math.Floor(o.T/window.Seconds())), 10)
		for _, f := range feats {
			key += "\x00" + o.F[f]
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, o)
	}
	return out
}

// Split names, for each of the three parts, the hosts and the time span
// whose observations belong to it. Parts must not overlap; nothing is drawn
// at random.
type Split struct {
	Name      string    `yaml:"name"`
	Fit       splitPart `yaml:"fit"`
	Calibrate splitPart `yaml:"calibrate"`
	Test      splitPart `yaml:"test"`
}

type splitPart struct {
	Hosts []string `yaml:"hosts"`
	From  string   `yaml:"from"`
	Until string   `yaml:"until"`
}

// ReadSplit reads a Split from a YAML file.
func ReadSplit(path string) (Split, error) {
	var s Split
	data, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	if err := yaml.Unmarshal(data, &s); err != nil {
		return s, fmt.Errorf("%s: %w", path, err)
	}
	if s.Name == "" {
		return s, fmt.Errorf("%s: the split needs a name", path)
	}
	return s, nil
}

func (p splitPart) contains(o observation) (bool, error) {
	if len(p.Hosts) > 0 && !slices.Contains(p.Hosts, o.Host) {
		return false, nil
	}
	for _, bound := range []struct {
		value string
		after bool
	}{{p.From, true}, {p.Until, false}} {
		if bound.value == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, bound.value)
		if err != nil {
			return false, err
		}
		limit := float64(t.UnixNano()) / 1e9
		if bound.after && o.T < limit || !bound.after && o.T >= limit {
			return false, nil
		}
	}
	return true, nil
}

// apply divides observations into the three parts and fails if one
// observation would fall into two.
func (s Split) apply(obs []observation) (fit, cal, test []observation, err error) {
	for _, o := range obs {
		var in []string
		for _, part := range []struct {
			name string
			p    splitPart
			dst  *[]observation
		}{{"fit", s.Fit, &fit}, {"calibrate", s.Calibrate, &cal}, {"test", s.Test, &test}} {
			ok, err := part.p.contains(o)
			if err != nil {
				return nil, nil, nil, err
			}
			if ok {
				*part.dst = append(*part.dst, o)
				in = append(in, part.name)
			}
		}
		if len(in) > 1 {
			return nil, nil, nil, fmt.Errorf("split %s: an observation of %s at %.0f is in %s", s.Name, o.Host, o.T, strings.Join(in, " and "))
		}
	}
	for _, part := range []struct {
		name string
		obs  []observation
	}{{"fit", fit}, {"calibrate", cal}, {"test", test}} {
		if len(part.obs) == 0 {
			return nil, nil, nil, fmt.Errorf("split %s: the %s part is empty", s.Name, part.name)
		}
	}
	return fit, cal, test, nil
}

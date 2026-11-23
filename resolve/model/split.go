package model

// Split names, for each of the three parts, the hosts and the time span
// whose observations belong to it.
//
// Rules:
//   - parts must not overlap;
//   - nothing is drawn at random.
type Split struct {
	Name      string    `yaml:"name"`
	Fit       SplitPart `yaml:"fit"`
	Calibrate SplitPart `yaml:"calibrate"`
	Test      SplitPart `yaml:"test"`
}

// SplitPart is one part of a split; an empty field does not restrict it.
type SplitPart struct {
	Hosts []string `yaml:"hosts"`
	From  string   `yaml:"from"`
	Until string   `yaml:"until"`
}

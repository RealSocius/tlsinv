package model

// Regimes are the feature sets the same model is fitted on: the client
// fingerprint alone, without and with the server name.
var Regimes = []FeatureRegime{
	{"R1", []int{FeatureJA4}},
	{"R2", []int{FeatureJA4, FeatureJA4S, FeaturePort}},
	{"R3", []int{FeatureJA4, FeatureJA4S, FeaturePort, FeatureSNI}},
}

var DeduplicationFeatures = Regimes[len(Regimes)-1].Features

type FeatureRegime struct {
	Name     string
	Features []int
}

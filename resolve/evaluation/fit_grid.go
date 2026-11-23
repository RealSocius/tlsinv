package evaluation

import (
	"fmt"
	"maps"

	"github.com/RealSocius/tlsinv/resolve/bootstrap"
	"github.com/RealSocius/tlsinv/resolve/calibration"
	"github.com/RealSocius/tlsinv/resolve/classifier"
	"github.com/RealSocius/tlsinv/resolve/metrics"
	"github.com/RealSocius/tlsinv/resolve/model"
	"github.com/RealSocius/tlsinv/resolve/results"
)

// Reliability diagram binnings, by binning and bin count.
var (
	widthReliability = fmt.Sprintf("%s-%d", metrics.BinningWidth, metrics.ReferenceBinCount)
	massReliability  = fmt.Sprintf("%s-%d", metrics.BinningMass, metrics.ReferenceBinCount)
)

// modelGrid fits and measures every model of every regime on the same parts.
//
// Fields:
//   - alpha: the fixed smoothing; 0 chooses it on the fit part.
//   - seenJA4: the JA4 values of the fit part.
type modelGrid struct {
	fitPart, calibrationPart, testPart []model.Observation
	alpha                              float64
	bootstrap                          model.BootstrapSettings
	seenJA4                            map[string]bool
}

func fitGrid(
	fitPart, calibrationPart, testPart []model.Observation,
	alpha float64,
	settings model.BootstrapSettings,
) (results.Collection, error) {
	grid := modelGrid{
		fitPart:         fitPart,
		calibrationPart: calibrationPart,
		testPart:        testPart,
		alpha:           alpha,
		bootstrap:       settings,
		seenJA4:         ja4Values(fitPart),
	}

	var collected results.Collection
	for _, regime := range model.Regimes {
		if err := grid.addRegime(&collected, regime); err != nil {
			return collected, err
		}
	}

	return collected, nil
}

func (grid modelGrid) addRegime(collected *results.Collection, regime model.FeatureRegime) error {
	for _, name := range classifier.Names {
		if err := grid.addModel(collected, regime, name); err != nil {
			return err
		}
	}

	return nil
}

// addModel fits a model of one regime on the fit part, both calibrators on
// the calibration part, and measures on the test part.
func (grid modelGrid) addModel(collected *results.Collection, regime model.FeatureRegime, name string) error {
	calibrationPredictions, testPredictions, fitReport, err := classifier.FitAndPredict(name, grid.fitPart, grid.calibrationPart, grid.testPart, regime.Features, grid.alpha)
	if err != nil {
		return fmt.Errorf("%s %s: %w", regime.Name, name, err)
	}

	tag := modelTag(regime, name)
	maps.Copy(fitReport, tag)
	collected.AddCalibration(tag, calibrationPredictions, grid.calibrationPart)
	platt, isotonicRegression, err := calibration.Fit(calibrationPredictions, grid.calibrationPart)
	if err != nil {
		return fmt.Errorf("%s %s: %w", regime.Name, name, err)
	}

	fitReport["platt"], fitReport["isotonic"] = platt, isotonicRegression
	collected.Fitted = append(collected.Fitted, fitReport)

	scored := calibration.ScoreAll(grid.testPart, testPredictions, platt, isotonicRegression)
	for _, calibratorName := range calibration.Names {
		grid.addMeasurements(collected, tag, calibratorName, scored[calibratorName])
	}

	names, intervals := bootstrap.Headline(scored, bootstrap.ResamplingUnits(grid.testPart, grid.bootstrap.Unit), grid.bootstrap.Resamples, grid.bootstrap.Seed)
	collected.AddIntervals(tag, names, intervals, grid.bootstrap.Unit)

	return nil
}

func (grid modelGrid) addMeasurements(
	collected *results.Collection,
	tag map[string]any,
	calibratorName string,
	calibratorScored []model.ScoredObservation,
) {
	collected.AddPredictions(tag, calibratorName, calibratorScored, grid.testPart, grid.seenJA4)
	collected.AddReliabilityBins(tag, calibratorName, widthReliability, metrics.EqualWidth(calibratorScored, metrics.ReferenceBinCount))
	collected.AddReliabilityBins(tag, calibratorName, massReliability, metrics.EqualMass(calibratorScored, metrics.ReferenceBinCount))
	collected.AddCoverage(tag, calibratorName, metrics.AccuracyCoverage(calibratorScored, metrics.CoverageThresholds()))
	collected.AddPointMetrics(tag, calibratorName, metrics.PointMetrics(calibratorScored))
}

// modelTag names the model and regime of every row it is copied into.
func modelTag(regime model.FeatureRegime, name string) map[string]any {
	return map[string]any{"model": name, "regime": regime.Name}
}

func ja4Values(observations []model.Observation) map[string]bool {
	seen := map[string]bool{}
	for _, connection := range observations {
		seen[connection.Features[model.FeatureJA4]] = true
	}

	return seen
}

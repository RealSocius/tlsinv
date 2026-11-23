// Package results collects the rows of an evaluation and writes them as
// Parquet files.
package results

// PredictionsTable is the Parquet file of the per-observation predictions.
const PredictionsTable = "predictions"

// Collection holds the rows of one evaluation, one regime and model at a time.
//
// Fields:
//   - Predictions, Calibration, Metrics, Reliability, Coverage: rows of the
//     Parquet file of the same name.
//   - Fitted: one fit report per regime and model for config.json.
type Collection struct {
	Predictions, Calibration, Metrics, Reliability, Coverage, Fitted []map[string]any
}

type table struct {
	name string
	rows []map[string]any
}

func (collected *Collection) Write(resultDirectory string) error {
	tables := []table{
		{PredictionsTable, collected.Predictions},
		{"calibration", collected.Calibration},
		{"metrics", collected.Metrics},
		{"reliability", collected.Reliability},
		{"coverage", collected.Coverage},
	}
	for _, current := range tables {
		if err := WriteParquet(resultDirectory, current.name, current.rows); err != nil {
			return err
		}
	}

	return nil
}

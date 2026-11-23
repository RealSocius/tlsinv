# resolve

Fits the resolver on part of a labelled run, calibrates it on a second part
and measures it on a third; `resolve apply` predicts or tests another run with
a saved model. Flags: [root README](../README.md#commands). Paths:
[run layout](../run/README.md#derivedresolve).

| Package | Contents |
|---|---|
| `resolve` | `Evaluate`, `Apply`, `MeasureSaved`, `ReadSplit` |
| `resolve/model` | `Observation`, `Split`, `EvaluationOptions`, `BootstrapSettings`, `SavedModel`, `ScoredObservation`, regimes |
| `resolve/evaluation` | the three actions, model grid, `config.json`, `model.json` |
| `resolve/dataset` | labelled and unlabelled handshakes, stacks file, deduplication, split, holdout |
| `resolve/classifier` | naive Bayes, majority, boost (`boost/boost.py`, `boost/Dockerfile`), α selection |
| `resolve/calibration` | Platt, isotonic, scoring under each calibrator |
| `resolve/metrics` | ECE, Brier and Murphy decomposition, macro precision and recall, coverage, bins |
| `resolve/bootstrap` | percentile and BCa intervals, resampling units |
| `resolve/results` | result rows, Parquet files |

| Input | Output |
|---|---|
| `derived/ssl.parquet`, `derived/labelled.parquet` | `derived/resolve/<name>/config.json`, `model.json` |
| `--split <yaml>` | `predictions`, `calibration`, `metrics`, `reliability`, `coverage` `.parquet` |
| `--stacks <csv>` | |
| `meta.json` `machines[].release` | |
| `apply`: `<result dir>/model.json`, the run's `ssl.parquet` | `derived/resolve/apply-…/`: `config.json`, `predictions.parquet` |
| `apply --stacks`: as above plus the run's `labelled.parquet` | `derived/resolve/test-…/`: `config.json` and the five Parquet files |

Split: named hosts and RFC 3339 time spans, nothing drawn at random. A part
with no `hosts` takes every host; `from` is inclusive, `until` exclusive.

```yaml
name: <split>
fit:       { hosts: [<host-a>, <host-b>], until: "2026-11-01T22:00:00Z" }
calibrate: { hosts: [<host-a>, <host-b>], from:  "2026-11-01T22:00:00Z" }
test:      { hosts: [<host-c>] }
```

Stacks: CSV `program,stack[,release]`, optional header `program,…`. A line
with a release applies only to hosts of that release and wins.

| Step | What |
|---|---|
| Observations | labelled handshakes with a JA4, labelled by program or, via the stacks file, by stack. Repeats of the same host, label and R3 features within `--window` count once, for all regimes alike |
| Regimes | R1 JA4; R2 JA4, JA4S, port; R3 R2 and SNI |
| Models | Naive Bayes with Lidstone smoothing, uniform prior and gain-ratio weights (`nb`) or weight 1 (`nb-w1`); majority class per feature combination (`majority`); scikit-learn gradient boosting in the pinned `tlsinv-boost` image (`boost`), built on first use |
| Smoothing | α from a grid, fitted on the earlier half of the fit part and scored on the later half, or fixed with `--alpha` |
| Calibration | on the top-1 log-odds: none, Platt (smoothed targets), isotonic (PAV) |
| Metrics | ECE for 5–30 equal-width bins and 15 equal-mass bins, top-1 Brier with Murphy decomposition, multiclass Brier, macro precision and recall, reliability bins, accuracy against coverage; bootstrap intervals (percentile and BCa) with observation or host as unit; paired differences between calibrators |
| Holdout | `--holdout` classes are kept out of fit and calibration and stay in test, where every prediction of them is wrong by construction |

- `apply` refits from the observations in `model.json`; nothing of the
  applied run is used for fitting, calibrating or choosing α.
- `apply` without labels uses the source address as host.

## Failure behaviour

- Missing `--split`, a split without `name`, an observation in two parts, or
  an empty part: error.
- `--level` other than `stack`/`program`, `--unit` other than
  `observation`/`host`: error.
- A program with no stack in the stacks file: error naming program, host and
  release.
- `--holdout` leaving the fit or calibration part empty: error.
- No `labelled.parquet` (or no `ssl.parquet` for `apply`): error pointing to
  `process` and `label`.
- `boost` returning a prediction count other than the observation count: error.
- Results go to a directory named by the options and overwrite an earlier
  result with the same options.

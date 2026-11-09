# Resolve

`tlsinv resolve <run> --split <yaml> --stacks <csv>` fits the resolver on part
of a labelled run, calibrates it on a second part and measures it on a third.
Nothing is drawn at random: the split file names hosts and time spans.

```yaml
name: lab2-a-time-b
fit:       { hosts: [go-26, ...], until: "2026-11-01T22:14:39Z" }
calibrate: { hosts: [go-26, ...], from:  "2026-11-01T22:14:39Z" }
test:      { hosts: [go-26b, ...] }
```

| Step | What |
|---|---|
| Observations | Labelled handshakes (`derived/labelled.parquet`), labelled by program or, through the stacks file, by stack. Repeated observations of the same host, label and features within `--window` count once, for all regimes alike |
| Regimes | R1 JA4; R2 JA4, JA4S, port; R3 R2 and SNI |
| Models | Naive Bayes with Lidstone smoothing, uniform prior and gain-ratio weights (`nb`) or w = 1 (`nb-w1`); the majority class per feature combination; scikit-learn's gradient boosting in the pinned `tlsinv-boost` image |
| Smoothing | α from the fit part (earlier half fitted, later half scored), or fixed with `--alpha` |
| Calibration | on the top-1 log-odds, computed from log posteriors: Platt with Platt's smoothed targets, isotonic regression by PAV |
| Metrics | ECE for 5–30 equal-width bins and 15 equal-mass bins, top-1 Brier with Murphy decomposition, multiclass Brier, macro precision and recall, reliability bins, accuracy against coverage; bootstrap intervals (percentile and BCa) with observations or hosts as unit, and paired ECE differences between calibrators |

Results go to `derived/resolve/<split>-<level>/` of the run: `config.json`
(every parameter, the fitted α, weights and calibrators), and
`predictions`, `calibration`, `metrics`, `reliability` and `coverage` as
Parquet.

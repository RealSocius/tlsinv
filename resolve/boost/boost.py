import csv
import sys

import numpy as np
import sklearn
from sklearn.ensemble import HistGradientBoostingClassifier


def read(path):
    with open(path, newline="") as f:
        return list(csv.reader(f))


def main(work):
    fit, predict = read(f"{work}/fit.csv"), read(f"{work}/predict.csv")
    width = len(fit[0]) - 1
    bad = [i for i, r in enumerate(predict) if len(r) < width]
    if bad:
        sys.exit(f"{len(bad)} prediction rows have fewer than {width} features, first: {bad[:3]} {[predict[i] for i in bad[:3]]}")
    codes = [{} for _ in range(width)]
    for row in fit:
        for j, value in enumerate(row[:width]):
            codes[j].setdefault(value, len(codes[j]))
    if max(len(c) for c in codes) > 255:
        sys.exit("a feature has more than 255 values; HistGradientBoosting cannot treat it as categorical")

    def encode(rows):
        return np.array([[codes[j].get(v, np.nan) for j, v in enumerate(r[:width])] for r in rows], dtype=float)

    model = HistGradientBoostingClassifier(categorical_features=[True] * width, early_stopping=False, random_state=0)
    model.fit(encode(fit), [r[width] for r in fit])
    proba = model.predict_proba(encode(predict))
    with open(f"{work}/proba.csv", "w", newline="") as f:
        out = csv.writer(f)
        out.writerow(model.classes_)
        out.writerows(proba.tolist())
    with open(f"{work}/versions.txt", "w") as f:
        f.write(f"scikit-learn {sklearn.__version__}\nnumpy {np.__version__}\nparams {model.get_params()}\n")


main(sys.argv[1])

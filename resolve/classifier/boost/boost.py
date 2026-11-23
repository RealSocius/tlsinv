"""Fits gradient boosting on fit.csv and predicts the classes of predict.csv.

Arguments:
    work_directory: the directory holding the inputs and receiving the outputs.

Inputs:
    fit.csv: one categorical feature per column, the class in the last column.
    predict.csv: the same features without the class.

Outputs:
    proba.csv: a header of classes and one row of probabilities per prediction.
    versions.txt: the library versions and model parameters.
"""

import csv
import sys

import numpy as np
import sklearn
from sklearn.ensemble import HistGradientBoostingClassifier

MAXIMUM_CATEGORIES = 255


def main(work_directory):
    fit_rows = read_rows(f"{work_directory}/fit.csv")
    prediction_rows = read_rows(f"{work_directory}/predict.csv")
    feature_count = len(fit_rows[0]) - 1
    check_prediction_widths(prediction_rows, feature_count)

    category_codes = category_codes_of(fit_rows, feature_count)
    check_category_counts(category_codes)

    model = fit_model(fit_rows, category_codes, feature_count)
    probabilities = model.predict_proba(
        encode(prediction_rows, category_codes, feature_count)
    )

    write_probabilities(work_directory, model, probabilities)
    write_versions(work_directory, model)


def read_rows(path):
    with open(path, newline="") as csv_file:
        return list(csv.reader(csv_file))


def check_prediction_widths(prediction_rows, feature_count):
    short_row_indices = [
        index
        for index, row in enumerate(prediction_rows)
        if len(row) < feature_count
    ]
    if short_row_indices:
        first_short_row_indices = short_row_indices[:3]
        sys.exit(
            f"{len(short_row_indices)} prediction rows have fewer than "
            f"{feature_count} features, first: {first_short_row_indices} "
            f"{[prediction_rows[index] for index in first_short_row_indices]}"
        )


def category_codes_of(fit_rows, feature_count):
    category_codes = [{} for _ in range(feature_count)]
    for row in fit_rows:
        for feature, value in enumerate(row[:feature_count]):
            category_codes[feature].setdefault(
                value, len(category_codes[feature])
            )

    return category_codes


def check_category_counts(category_codes):
    if max(len(codes) for codes in category_codes) > MAXIMUM_CATEGORIES:
        sys.exit(
            f"a feature has more than {MAXIMUM_CATEGORIES} values; "
            "HistGradientBoosting cannot treat it as categorical"
        )


def fit_model(fit_rows, category_codes, feature_count):
    model = HistGradientBoostingClassifier(
        categorical_features=[True] * feature_count,
        early_stopping=False,
        random_state=0,
    )
    model.fit(
        encode(fit_rows, category_codes, feature_count),
        [row[feature_count] for row in fit_rows],
    )

    return model


def encode(rows, category_codes, feature_count):
    return np.array(
        [encode_row(row, category_codes, feature_count) for row in rows],
        dtype=float,
    )


def encode_row(row, category_codes, feature_count):
    return [
        category_codes[feature].get(value, np.nan)
        for feature, value in enumerate(row[:feature_count])
    ]


def write_probabilities(work_directory, model, probabilities):
    with open(f"{work_directory}/proba.csv", "w", newline="") as probability_file:
        probability_writer = csv.writer(probability_file)
        probability_writer.writerow(model.classes_)
        probability_writer.writerows(probabilities.tolist())


def write_versions(work_directory, model):
    with open(f"{work_directory}/versions.txt", "w") as versions_file:
        versions_file.write(
            f"scikit-learn {sklearn.__version__}\n"
            f"numpy {np.__version__}\n"
            f"params {model.get_params()}\n"
        )


main(sys.argv[1])

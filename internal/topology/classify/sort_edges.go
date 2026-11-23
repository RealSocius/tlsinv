package classify

import (
	"cmp"
	"slices"
	"strings"

	"github.com/RealSocius/tlsinv/internal/topology/model"
)

func SortEdges(classes model.Classes, edges []model.Edge) {
	slices.SortStableFunc(edges, func(left, right model.Edge) int { return CompareEdges(classes, left, right) })
}

// CompareEdges orders two edges by class priority, then by caller, target,
// fingerprint and address.
func CompareEdges(classes model.Classes, left, right model.Edge) int {
	return cmp.Or(
		cmp.Compare(classes.RankOf(left.ShownClass()), classes.RankOf(right.ShownClass())),
		strings.Compare(left.FromName, right.FromName),
		strings.Compare(left.Target(), right.Target()),
		strings.Compare(left.JA4, right.JA4),
		strings.Compare(left.To, right.To),
	)
}

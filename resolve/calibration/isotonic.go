package calibration

import "sort"

// IsotonicRegression is the monotone step function fitted by pool adjacent violators.
// Equal log-odds are pooled first, so one input never maps to two outputs.
//
// Fields:
//   - Upper: the largest log-odds of each block, ascending.
//   - Value: the share of right predictions in each block.
type IsotonicRegression struct {
	Upper []float64
	Value []float64
}

// isotonicBlock is a run of adjacent log-odds pooled into one value.
type isotonicBlock struct{ upper, sum, count float64 }

// fitIsotonic orders by the raw log-odds, pools equal clamped log-odds into
// blocks, then pools adjacent violators.
func fitIsotonic(logOdds []float64, correct []bool) IsotonicRegression {
	order := make([]int, len(logOdds))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return logOdds[order[i]] < logOdds[order[j]] })

	clamped := make([]float64, len(logOdds))
	for i, value := range logOdds {
		clamped[i] = ClampLogOdds(value)
	}

	blocks := poolAdjacentViolators(equalLogOddsBlocks(order, clamped, correct))
	fitted := IsotonicRegression{Upper: make([]float64, len(blocks)), Value: make([]float64, len(blocks))}
	for i, block := range blocks {
		fitted.Upper[i], fitted.Value[i] = block.upper, block.sum/block.count
	}

	return fitted
}

func equalLogOddsBlocks(order []int, clamped []float64, correct []bool) []isotonicBlock {
	var blocks []isotonicBlock
	for _, i := range order {
		outcome := 0.0
		if correct[i] {
			outcome = 1
		}

		if len(blocks) > 0 && blocks[len(blocks)-1].upper == clamped[i] {
			blocks[len(blocks)-1].sum += outcome
			blocks[len(blocks)-1].count++
			continue
		}

		blocks = append(blocks, isotonicBlock{clamped[i], outcome, 1})
	}

	return blocks
}

func poolAdjacentViolators(blocks []isotonicBlock) []isotonicBlock {
	var pooled []isotonicBlock
	for _, block := range blocks {
		pooled = poolViolatingTail(append(pooled, block))
	}

	return pooled
}

// poolViolatingTail merges the last block into its predecessor while the
// predecessor's mean is the larger.
func poolViolatingTail(pooled []isotonicBlock) []isotonicBlock {
	for len(pooled) > 1 {
		last, previous := pooled[len(pooled)-1], pooled[len(pooled)-2]
		if previous.sum/previous.count <= last.sum/last.count {
			break
		}

		pooled = append(pooled[:len(pooled)-2], isotonicBlock{last.upper, previous.sum + last.sum, previous.count + last.count})
	}

	return pooled
}

// Map takes the value of the first block whose upper end reaches the
// log-odds, and the last block's value beyond the fitted range.
func (regression IsotonicRegression) Map(logOdds float64) float64 {
	position := sort.SearchFloat64s(regression.Upper, ClampLogOdds(logOdds))
	if position == len(regression.Upper) {
		position--
	}

	return regression.Value[position]
}

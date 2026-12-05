package store

import (
	"fmt"
	"strconv"
	"strings"
)

// Budget is a token or cost limit on a task or milestone: "500k", "2M", "$5".
type Budget struct {
	Tokens int64
	USD    float64
}

// ParseBudget reads "500k", "2M", "1500000" or "$5" ("" is no budget).
func ParseBudget(v string) (Budget, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return Budget{}, nil
	}
	if strings.HasPrefix(v, "$") {
		f, err := strconv.ParseFloat(v[1:], 64)
		if err != nil || f <= 0 {
			return Budget{}, fmt.Errorf("bad budget %q (want e.g. 500k, 2M or $5)", v)
		}
		return Budget{USD: f}, nil
	}
	mul := 1.0
	switch strings.ToLower(v[len(v)-1:]) {
	case "k":
		mul, v = 1e3, v[:len(v)-1]
	case "m":
		mul, v = 1e6, v[:len(v)-1]
	case "g", "b":
		mul, v = 1e9, v[:len(v)-1]
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 {
		return Budget{}, fmt.Errorf("bad budget %q (want e.g. 500k, 2M or $5)", v)
	}
	return Budget{Tokens: int64(f * mul)}, nil
}

// Zero reports whether there is no budget.
func (b Budget) Zero() bool { return b.Tokens == 0 && b.USD == 0 }

// Pct is usage as a percentage of the budget; ok is false when it cannot be
// computed (no budget, or a cost budget without pricing).
func (b Budget) Pct(tokens int64, cost float64, priced bool) (float64, bool) {
	switch {
	case b.Tokens > 0:
		return float64(tokens) * 100 / float64(b.Tokens), true
	case b.USD > 0 && priced:
		return cost * 100 / b.USD, true
	}
	return 0, false
}

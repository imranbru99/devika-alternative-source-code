package weigh

import (
	"math"
	"math/big"
	"sort"
)

// Summary describes the measurements of one candidate in a trial.
type Summary struct {
	N                   int
	Median, Least, Most *big.Rat
	// From and To hold the true median in at least 95 of 100 such trials. They are nil with fewer than six values,
	// because then no such statement is possible without assumptions.
	From, To *big.Rat
}

// Summarise needs no assumption about how the values are spread. The range comes from counting ranks.
func Summarise(xs []*big.Rat) Summary {
	n := len(xs)
	if n == 0 {
		return Summary{}
	}
	v := append([]*big.Rat{}, xs...)
	sort.Slice(v, func(i, j int) bool { return v[i].Cmp(v[j]) < 0 })
	s := Summary{N: n, Least: v[0], Most: v[n-1], Median: v[n/2]}
	if n%2 == 0 {
		m := new(big.Rat).Add(v[n/2-1], v[n/2])
		s.Median = m.Quo(m, big.NewRat(2, 1))
	}
	// k values may be left out at each end as long as P(X<k) for X~Bin(n,1/2) stays at or below 2.5 %
	k, sum := 0, 0.0
	for i := 0; i < n/2; i++ {
		lg := func(a int) float64 { x, _ := math.Lgamma(float64(a + 1)); return x }
		sum += math.Exp(lg(n) - lg(i) - lg(n-i) - float64(n)*math.Ln2)
		if sum > 0.025 {
			break
		}
		k = i + 1
	}
	if k > 0 {
		s.From, s.To = v[k-1], v[n-k]
	}
	return s
}

// Met counts the values that keep to a limit.
func Met(xs []*big.Rat, op string, bound *big.Rat) int {
	n := 0
	for _, x := range xs {
		if op == "<=" && x.Cmp(bound) <= 0 || op == ">=" && x.Cmp(bound) >= 0 {
			n++
		}
	}
	return n
}

// Duel compares two candidates pair by pair.
type Duel struct {
	Wins, Ties, Pairs int
	Clear             bool // the ranges of the two medians do not touch
	Enough            bool
}

// Compare counts in how many pairs a is better than b.
func Compare(a, b []*big.Rat, lowBetter bool) Duel {
	d := Duel{Pairs: len(a) * len(b)}
	for _, x := range a {
		for _, y := range b {
			c := x.Cmp(y)
			if c == 0 {
				d.Ties++
			} else if (c < 0) == lowBetter {
				d.Wins++
			}
		}
	}
	s, t := Summarise(a), Summarise(b)
	d.Enough = s.From != nil && t.From != nil
	d.Clear = d.Enough && (s.To.Cmp(t.From) < 0 || t.To.Cmp(s.From) < 0)
	return d
}

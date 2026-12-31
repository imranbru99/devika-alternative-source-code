package weigh

import (
	"math/big"
	"sort"
)

// Stretch is a part of the scale from 0 to 100 % on which the same candidate leads.
type Stretch struct {
	From, To *big.Rat // shares between 0 and 1
	ID       int64    // 0 when several are equal
}

// Sense says how much the order depends on the weight of one criterion.
type Sense struct {
	Criterion int64
	Title     string
	Now       *big.Rat // its present share of all weights
	Stretches []Stretch
	Above     *big.Rat // share above which somebody else leads, nil when that never happens
	AboveID   int64
	Below     *big.Rat
	BelowID   int64
}

// Turn is the smallest change of one cell that would let another candidate catch up with the leader.
type Turn struct {
	Criterion, Candidate, Rival int64
	From, To                    *big.Rat // points
}

type ray struct {
	id  int64
	at0 *big.Rat // the total when the criterion has no weight
	at1 *big.Rat // the total when only this criterion counts
}

func (r ray) at(t *big.Rat) *big.Rat {
	// at0 + t*(at1-at0)
	x := new(big.Rat).Sub(r.at1, r.at0)
	return x.Add(x.Mul(x, t), r.at0)
}

func top(rs []ray, t *big.Rat) int64 {
	best, id := (*big.Rat)(nil), int64(0)
	for _, r := range rs {
		v := r.at(t)
		switch {
		case best == nil || v.Cmp(best) > 0:
			best, id = v, r.id
		case v.Cmp(best) == 0:
			id = 0
		}
	}
	return id
}

// complete returns the candidates that can be compared: all musts met and no open cell.
func complete(t Table) []Line {
	out := []Line{}
	for _, l := range t.Lines {
		if l.Eligible && len(l.Open) == 0 && l.Missing == 0 {
			out = append(out, l)
		}
	}
	return out
}

// Sensitivity moves the weight of one criterion after the other from nothing to everything, while the others keep
// their proportions. It needs at least two complete candidates.
func Sensitivity(cs []Criterion, t Table) []Sense {
	ls := complete(t)
	if len(ls) < 2 || t.Weight == 0 {
		return nil
	}
	out := []Sense{}
	for _, c := range cs {
		if c.Must || c.Weight == t.Weight {
			continue // with a single weight there is nothing to shift
		}
		rs := []ray{}
		for _, l := range ls {
			rest := new(big.Rat)
			for _, o := range cs {
				if !o.Must && o.ID != c.ID {
					rest.Add(rest, new(big.Rat).Mul(big.NewRat(o.Weight, t.Weight-c.Weight), l.Marks[o.ID].Points))
				}
			}
			rs = append(rs, ray{id: l.ID, at0: rest, at1: l.Marks[c.ID].Points})
		}
		zero, one := new(big.Rat), big.NewRat(1, 1)
		cuts := []*big.Rat{zero, one}
		for i := range rs {
			for j := i + 1; j < len(rs); j++ {
				d0 := new(big.Rat).Sub(rs[i].at0, rs[j].at0)
				d1 := new(big.Rat).Sub(rs[i].at1, rs[j].at1)
				den := new(big.Rat).Sub(d0, d1)
				if den.Sign() == 0 {
					continue
				}
				if x := new(big.Rat).Quo(d0, den); x.Sign() > 0 && x.Cmp(one) < 0 {
					cuts = append(cuts, x)
				}
			}
		}
		sort.Slice(cuts, func(i, j int) bool { return cuts[i].Cmp(cuts[j]) < 0 })
		s := Sense{Criterion: c.ID, Title: c.Title, Now: big.NewRat(c.Weight, t.Weight)}
		for i := 1; i < len(cuts); i++ {
			if cuts[i].Cmp(cuts[i-1]) == 0 {
				continue
			}
			m := new(big.Rat).Add(cuts[i-1], cuts[i])
			id := top(rs, m.Quo(m, big.NewRat(2, 1)))
			if n := len(s.Stretches); n > 0 && s.Stretches[n-1].ID == id {
				s.Stretches[n-1].To = cuts[i]
			} else {
				s.Stretches = append(s.Stretches, Stretch{cuts[i-1], cuts[i], id})
			}
		}
		if t.Leader != 0 {
			for _, x := range s.Stretches {
				if x.ID == t.Leader || x.ID == 0 {
					continue
				}
				if x.From.Cmp(s.Now) >= 0 && s.Above == nil {
					s.Above, s.AboveID = x.From, x.ID
				}
				if x.To.Cmp(s.Now) <= 0 {
					s.Below, s.BelowID = x.To, x.ID
				}
			}
		}
		out = append(out, s)
	}
	return out
}

// Turns finds single cells whose correction would end the lead, the smallest correction first.
func Turns(cs []Criterion, t Table, most int) []Turn {
	ls := complete(t)
	if len(ls) < 2 || t.Leader == 0 {
		return nil
	}
	var lead Line
	for _, l := range ls {
		if l.ID == t.Leader {
			lead = l
		}
	}
	if lead.ID == 0 {
		return nil
	}
	out := []Turn{}
	for _, l := range ls {
		if l.ID == lead.ID {
			continue
		}
		gap := new(big.Rat).Sub(lead.Low, l.Low)
		for _, c := range cs {
			if c.Must || c.Weight == 0 {
				continue
			}
			need := new(big.Rat).Mul(gap, big.NewRat(t.Weight, c.Weight))
			if to := new(big.Rat).Sub(lead.Marks[c.ID].Points, need); to.Sign() >= 0 {
				out = append(out, Turn{c.ID, lead.ID, l.ID, lead.Marks[c.ID].Points, to})
			}
			if to := new(big.Rat).Add(l.Marks[c.ID].Points, need); to.Cmp(ten) <= 0 {
				out = append(out, Turn{c.ID, l.ID, l.ID, l.Marks[c.ID].Points, to})
			}
		}
	}
	size := func(x Turn) *big.Rat { d := new(big.Rat).Sub(x.From, x.To); return d.Abs(d) }
	sort.SliceStable(out, func(i, j int) bool { return size(out[i]).Cmp(size(out[j])) < 0 })
	if len(out) > most {
		out = out[:most]
	}
	return out
}

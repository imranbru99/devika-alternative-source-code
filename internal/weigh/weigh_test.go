package weigh

import (
	"math/big"
	"math/rand"
	"strconv"
	"testing"
)

func crits() []Criterion {
	return []Criterion{{ID: 1, Title: "Licence", Must: true, Kind: YesNo}, {ID: 2, Title: "Speed", Weight: 40, Kind: Number, Unit: "ms", Zero: "50", Ten: "10"}, {ID: 3, Title: "Upkeep", Weight: 60, Kind: Scale}}
}

func cell(v string) Cell { return Cell{Value: v} }

func TestTable(t *testing.T) {
	ds := []Candidate{
		{ID: 1, Name: "A", Cells: map[int64]Cell{1: cell("1"), 2: {"0.02", "s"}, 3: cell("5")}},   // 7.5 -> 3 + 3 = 6
		{ID: 2, Name: "B", Cells: map[int64]Cell{1: cell("1"), 2: {"30000", "us"}, 3: cell("8")}}, // 5 -> 2 + 4.8 = 6.8
		{ID: 3, Name: "C", Cells: map[int64]Cell{1: cell("0"), 2: {"1", "ms"}, 3: cell("10")}},
	}
	x := Calculate(crits(), ds)
	if x.Leader != 2 || Dec(x.Lines[0].Low, 3) != "6.8" || Dec(x.Lines[1].Low, 3) != "6" || x.Lines[2].Eligible || x.Lines[2].Failed[0] != "Licence" {
		t.Fatalf("%+v", x)
	}
	// Speed: A 7.5 B 5; Upkeep: A 5 B 8. A leads when 5+2.5t > 8-3t, t > 6/11
	s := Sensitivity(crits(), x)
	if len(s) != 2 || s[0].Above.Cmp(big.NewRat(6, 11)) != 0 || s[0].AboveID != 1 || s[0].Below != nil || s[1].Below.Cmp(big.NewRat(5, 11)) != 0 {
		t.Fatalf("%+v", s)
	}
	tr := Turns(crits(), x, 5)
	// the gap of 0.8 is 2 points of speed or 4/3 of upkeep
	if Dec(tr[0].To, 4) != "6.6667" && Dec(tr[0].To, 4) != "6.3333" {
		t.Fatalf("%+v", tr[0])
	}
}

func TestOpenCells(t *testing.T) {
	ds := []Candidate{{ID: 1, Name: "A", Cells: map[int64]Cell{1: cell("1"), 2: {"10", "ms"}, 3: cell("9")}}, {ID: 2, Name: "B", Cells: map[int64]Cell{1: cell("1"), 3: cell("1")}}}
	x := Calculate(crits(), ds)
	if x.Leader != 1 || x.Why != "A leads." || x.Lines[1].Missing != 1 || Dec(x.Lines[1].High, 2) != "4.6" {
		t.Fatalf("%+v", x)
	}
	ds[0].Cells[3] = cell("0")
	if x = Calculate(crits(), ds); x.Leader != 0 || x.Lines[0].Place != 0 {
		t.Fatalf("an open cell is not certain: %+v", x)
	}
	delete(ds[0].Cells, 1)
	ds[0].Cells[3] = cell("9")
	if x = Calculate(crits(), ds); x.Leader != 0 {
		t.Fatal("an open must cannot lead")
	}
	if Sensitivity(crits(), x) != nil {
		t.Fatal("no sensitivity without complete candidates")
	}
}

func TestEqualAndZero(t *testing.T) {
	cs := []Criterion{{ID: 1, Title: "a", Weight: 1, Kind: Scale}, {ID: 2, Title: "b", Weight: 1, Kind: Scale}, {ID: 3, Title: "c", Weight: 1, Kind: Scale}}
	ds := []Candidate{{ID: 1, Name: "A", Cells: map[int64]Cell{1: cell("0.1"), 2: cell("0.2"), 3: cell("0.3")}}, {ID: 2, Name: "B", Cells: map[int64]Cell{1: cell("0.3"), 2: cell("0.2"), 3: cell("0.1")}}}
	x := Calculate(cs, ds)
	if x.Leader != 0 || !x.Lines[0].Tied || x.Lines[1].Place != 1 || x.Why != "A and B are exactly equal." {
		t.Fatalf("%+v", x)
	}
	for i := range cs {
		cs[i].Weight = 0
	}
	if x = Calculate(cs, ds); x.Leader != 0 || x.Lines[0].Place != 0 || Sensitivity(cs, x) != nil || Turns(cs, x, 3) != nil {
		t.Fatalf("%+v", x)
	}
	cs[0].Weight = 7
	if x = Calculate(cs, ds); x.Leader != 2 {
		t.Fatal("one weight decides alone")
	}
	for _, s := range Sensitivity(cs, x) {
		if s.Criterion == 1 {
			t.Fatal("a single weight cannot be shifted")
		}
	}
}

func TestNumbers(t *testing.T) {
	for _, s := range []string{"", "1,5", "1.2.3", "1e5", "0x10", "--1", ".", "1/3", "Inf", "NaN", "1_000", "١٢"} {
		if _, err := Parse(s); err == nil {
			t.Error("accepted", s)
		}
	}
	for _, s := range []string{"1", "-0.5", "+3", ".5", " 7 ", "007"} {
		if _, err := Parse(s); err != nil {
			t.Error(s, err)
		}
	}
	for _, c := range [][3]string{{"EUR", "USD", "1"}, {"ms", "MB", "1"}, {"", "ms", "1"}, {"ms", "", "1"}, {"Ms", "s", "1"}} {
		if _, err := Convert(big.NewRat(1, 1), c[0], c[1]); err == nil {
			t.Error("converted", c)
		}
	}
	if x, err := Convert(big.NewRat(3, 1), "MiB", "KiB"); err != nil || Dec(x, 3) != "3072" {
		t.Error(x, err)
	}
	if x, err := Convert(big.NewRat(3, 1), "EUR", "EUR"); err != nil || Dec(x, 3) != "3" {
		t.Error(x, err)
	}
	for _, c := range []Criterion{{Kind: Number, Zero: "1", Ten: "1.0"}, {Kind: Number, Zero: "x", Ten: "1"}, {Kind: Scale, Weight: 101}, {Kind: Scale, Must: true}, {Kind: "?"}} {
		if Check(c) == nil {
			t.Error("accepted", c)
		}
	}
}

// Every crossing is checked by calculating the whole table again with weights on both sides of it.
func TestSensitivityAgainstRecalculation(t *testing.T) {
	r := rand.New(rand.NewSource(4))
	seen := 0
	for n := 0; n < 400; n++ {
		cs, ds := []Criterion{}, []Candidate{}
		for i := int64(1); i <= int64(2+r.Intn(4)); i++ {
			cs = append(cs, Criterion{ID: i, Title: "c", Weight: int64(1 + r.Intn(9)), Kind: Scale})
		}
		for i := int64(1); i <= int64(2+r.Intn(4)); i++ {
			d := Candidate{ID: i, Name: "d", Cells: map[int64]Cell{}}
			for _, c := range cs {
				d.Cells[c.ID] = cell(strconv.Itoa(r.Intn(11)))
			}
			ds = append(ds, d)
		}
		x := Calculate(cs, ds)
		for _, s := range Sensitivity(cs, x) {
			for _, p := range s.Stretches {
				// share t for one criterion, the rest in proportion: weights w' = w*(1-t)/(W-w) and t, times a common factor
				m := new(big.Rat).Add(p.From, p.To)
				m.Quo(m, big.NewRat(2, 1))
				var own int64
				for _, c := range cs {
					if c.ID == s.Criterion {
						own = c.Weight
					}
				}
				best, id := (*big.Rat)(nil), int64(0)
				for _, d := range ds {
					sum := new(big.Rat)
					for _, c := range cs {
						w := new(big.Rat).Mul(new(big.Rat).Sub(big.NewRat(1, 1), m), big.NewRat(c.Weight, x.Weight-own))
						if c.ID == s.Criterion {
							w = m
						}
						v, _ := Parse(d.Cells[c.ID].Value)
						sum.Add(sum, new(big.Rat).Mul(w, v))
					}
					if best == nil || sum.Cmp(best) > 0 {
						best, id = sum, d.ID
					} else if sum.Cmp(best) == 0 {
						id = 0
					}
				}
				if id != p.ID {
					t.Fatalf("round %d: %d instead of %d", n, p.ID, id)
				}
				seen++
			}
		}
		for _, y := range Turns(cs, x, 3) {
			for i := range ds {
				if ds[i].ID != y.Candidate {
					continue
				}
				old := ds[i].Cells[y.Criterion]
				if len(y.To.FloatString(6)) > 0 && y.To.IsInt() {
					ds[i].Cells[y.Criterion] = cell(Dec(y.To, 0))
					if z := Calculate(cs, ds); z.Leader == x.Leader {
						t.Fatal("the correction does not end the lead")
					}
				}
				ds[i].Cells[y.Criterion] = old
			}
		}
	}
	if seen < 500 {
		t.Fatal("too few stretches", seen)
	}
}

func TestStatistics(t *testing.T) {
	rs := func(xs ...float64) (o []*big.Rat) {
		for _, x := range xs {
			o = append(o, new(big.Rat).SetFloat64(x))
		}
		return
	}
	s := Summarise(rs(5, 1, 3, 2, 4))
	if Dec(s.Median, 2) != "3" || s.From != nil {
		t.Fatalf("%+v", s)
	}
	s = Summarise(rs(6, 5, 1, 3, 2, 4))
	if Dec(s.Median, 2) != "3.5" || Dec(s.From, 2) != "1" || Dec(s.To, 2) != "6" {
		t.Fatalf("%+v", s)
	}
	// the range has to hold the true median in at least 95 % of many trials, whatever the spread
	r, hit := rand.New(rand.NewSource(9)), 0
	const rounds = 3000
	for range rounds {
		xs := []*big.Rat{}
		for range 15 {
			xs = append(xs, new(big.Rat).SetFloat64(r.ExpFloat64()))
		}
		s := Summarise(xs)
		m := new(big.Rat).SetFloat64(0.6931471805599453)
		if s.From.Cmp(m) <= 0 && s.To.Cmp(m) >= 0 {
			hit++
		}
	}
	if hit < rounds*945/1000 {
		t.Fatal("covers only", hit)
	}
	d := Compare(rs(1, 2, 3, 4, 5, 6), rs(7, 8, 9, 10, 11, 12), true)
	if !d.Clear || d.Wins != 36 {
		t.Fatalf("%+v", d)
	}
	if d = Compare(rs(1, 1), rs(1, 2), true); d.Enough || d.Clear || d.Wins != 2 || d.Ties != 2 {
		t.Fatalf("%+v", d)
	}
	if Summarise(nil).N != 0 || Compare(nil, nil, true).Pairs != 0 {
		t.Fatal()
	}
	big := []*big.Rat{}
	for i := range 20000 {
		big = append(big, rs(float64(i))[0])
	}
	if s := Summarise(big); s.From == nil {
		t.Fatal("a long series needs a range")
	}
}

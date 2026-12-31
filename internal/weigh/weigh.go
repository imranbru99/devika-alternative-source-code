// Package weigh turns points and weights into a table, exactly and without a model. All sums are fractions, so equal
// totals are really equal.
package weigh

import (
	"errors"
	"math/big"
	"sort"
	"strings"
)

// Kinds of criteria.
const (
	Scale  = "scale"  // a person gives 0 to 10 points
	Number = "number" // a measured value on a line between "worth 0" and "worth 10"
	YesNo  = "yesno"
)

// Criterion is one thing that counts.
type Criterion struct {
	ID     int64
	Title  string
	Must   bool // decides between in and out, has no weight
	Weight int64
	Kind   string
	Unit   string
	Zero   string // the value that is worth 0 points
	Ten    string // the value that is worth 10 points
	Op     string // for a must with a number or a scale: ">=" or "<="
	Bound  string
}

// Cell is what is known about one candidate and one criterion.
type Cell struct {
	Value string // a plain number, or 1 and 0 for yes and no
	Unit  string
}

// Candidate is a row of the table.
type Candidate struct {
	ID    int64
	Name  string
	Cells map[int64]Cell
}

// Mark is the judged content of a cell.
type Mark struct {
	Known  bool
	Points *big.Rat // nil when unknown or when the criterion is a must
	Passed bool
	Wrong  string // why the value cannot be used
}

// Line is the result for one candidate.
type Line struct {
	ID       int64
	Name     string
	Marks    map[int64]Mark
	Low      *big.Rat // the total if everything unknown turned out worst, 0 to 10
	High     *big.Rat // the total if everything unknown turned out best
	Missing  int
	Failed   []string // musts that are not met
	Open     []string // musts that are not known yet
	Place    int      // 0 when the order is not certain
	Tied     bool
	Eligible bool
}

// Table is the whole result.
type Table struct {
	Lines  []Line
	Weight int64
	Leader int64 // 0 when nobody leads for certain
	Why    string
}

// Parse reads a plain decimal number. A comma is refused, because it means different things in different countries.
func Parse(s string) (*big.Rat, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("the number is missing")
	}
	if len(s) > 40 {
		return nil, errors.New("the number is too long")
	}
	body, digits, dots := strings.TrimLeft(s, "+-"), 0, 0
	if len(s)-len(body) > 1 {
		return nil, errors.New("“" + s + "” is not a number")
	}
	for _, r := range body {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '.':
			dots++
		case r == ',':
			return nil, errors.New("write “" + s + "” without a comma. The decimal sign is a point")
		default:
			return nil, errors.New("“" + s + "” is not a plain number")
		}
	}
	x, ok := new(big.Rat).SetString(s)
	if digits == 0 || dots > 1 || !ok {
		return nil, errors.New("“" + s + "” is not a number")
	}
	return x, nil
}

type unit struct {
	of     string
	factor string
}

var units = map[string]unit{
	"ns": {"time", "1/1000000000"}, "us": {"time", "1/1000000"}, "µs": {"time", "1/1000000"}, "ms": {"time", "1/1000"}, "s": {"time", "1"}, "min": {"time", "60"}, "h": {"time", "3600"}, "d": {"time", "86400"},
	"B": {"size", "1"}, "kB": {"size", "1000"}, "MB": {"size", "1000000"}, "GB": {"size", "1000000000"}, "TB": {"size", "1000000000000"}, "KiB": {"size", "1024"}, "MiB": {"size", "1048576"}, "GiB": {"size", "1073741824"}, "TiB": {"size", "1099511627776"},
	"%": {"share", "1/100"}, "‰": {"share", "1/1000"},
}

// Units lists the units that can be converted into each other.
func Units() string {
	return "ns, us, ms, s, min, h, d; B, kB, MB, GB, TB, KiB, MiB, GiB, TiB; %, ‰"
}

// Convert expresses x in another unit. Units without a known relation are never guessed.
func Convert(x *big.Rat, from, to string) (*big.Rat, error) {
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if from == to {
		return x, nil
	}
	if from == "" {
		return nil, errors.New("the value has no unit, but the criterion is counted in " + to)
	}
	if to == "" {
		return nil, errors.New("the value is in " + from + ", but the criterion has no unit")
	}
	a, ok1 := units[from]
	b, ok2 := units[to]
	if !ok1 || !ok2 || a.of != b.of {
		return nil, errors.New(from + " cannot be converted to " + to)
	}
	f, _ := new(big.Rat).SetString(a.factor)
	t, _ := new(big.Rat).SetString(b.factor)
	return new(big.Rat).Quo(new(big.Rat).Mul(x, f), t), nil
}

var ten = big.NewRat(10, 1)

// Check reports what is wrong with a criterion.
func Check(c Criterion) error {
	if c.Kind != Scale && c.Kind != Number && c.Kind != YesNo {
		return errors.New("choose how the criterion is judged")
	}
	if c.Must && c.Kind != YesNo {
		if c.Op != ">=" && c.Op != "<=" {
			return errors.New("say whether the limit is a lowest or a highest value")
		}
		_, err := Parse(c.Bound)
		return err
	}
	if !c.Must && (c.Weight < 0 || c.Weight > 100) {
		return errors.New("a weight is a whole number from 0 to 100")
	}
	if !c.Must && c.Kind == Number {
		a, err := Parse(c.Zero)
		if err != nil {
			return errors.New("worth 0 points: " + err.Error())
		}
		b, err := Parse(c.Ten)
		if err != nil {
			return errors.New("worth 10 points: " + err.Error())
		}
		if a.Cmp(b) == 0 {
			return errors.New("the values worth 0 and 10 points have to differ")
		}
	}
	return nil
}

// Judge turns the content of a cell into points or into passed and failed.
func Judge(c Criterion, v Cell) Mark {
	if strings.TrimSpace(v.Value) == "" {
		return Mark{}
	}
	x, err := Parse(v.Value)
	if err != nil {
		return Mark{Wrong: err.Error()}
	}
	switch c.Kind {
	case YesNo:
		yes := x.Sign() != 0
		if c.Must {
			return Mark{Known: true, Passed: yes}
		}
		p := new(big.Rat)
		if yes {
			p.Set(ten)
		}
		return Mark{Known: true, Points: p}
	case Scale:
		if x.Sign() < 0 || x.Cmp(ten) > 0 {
			return Mark{Wrong: "points go from 0 to 10"}
		}
	case Number:
		if x, err = Convert(x, v.Unit, c.Unit); err != nil {
			return Mark{Wrong: err.Error()}
		}
	}
	if c.Must {
		b, err := Parse(c.Bound)
		if err != nil {
			return Mark{Wrong: err.Error()}
		}
		return Mark{Known: true, Passed: c.Op == ">=" && x.Cmp(b) >= 0 || c.Op == "<=" && x.Cmp(b) <= 0}
	}
	if c.Kind == Scale {
		return Mark{Known: true, Points: x}
	}
	a, e1 := Parse(c.Zero)
	b, e2 := Parse(c.Ten)
	if e1 != nil || e2 != nil || a.Cmp(b) == 0 {
		return Mark{Wrong: "the criterion has no usable line of values"}
	}
	p := new(big.Rat).Quo(new(big.Rat).Sub(x, a), new(big.Rat).Sub(b, a))
	p.Mul(p, ten)
	if p.Sign() < 0 {
		p.SetInt64(0)
	}
	if p.Cmp(ten) > 0 {
		p.Set(ten)
	}
	return Mark{Known: true, Points: p}
}

// Calculate builds the table. Unknown cells widen the total of a candidate; a place is only given when it holds
// whatever the unknown cells turn out to be.
func Calculate(cs []Criterion, ds []Candidate) Table {
	t := Table{}
	for _, c := range cs {
		if !c.Must {
			t.Weight += c.Weight
		}
	}
	for _, d := range ds {
		l := Line{ID: d.ID, Name: d.Name, Marks: map[int64]Mark{}, Low: new(big.Rat), High: new(big.Rat)}
		for _, c := range cs {
			m := Judge(c, d.Cells[c.ID])
			l.Marks[c.ID] = m
			if c.Must {
				if !m.Known {
					l.Open = append(l.Open, c.Title)
				} else if !m.Passed {
					l.Failed = append(l.Failed, c.Title)
				}
				continue
			}
			if !m.Known {
				l.Missing++
			}
			if t.Weight == 0 {
				continue
			}
			w := big.NewRat(c.Weight, t.Weight)
			if m.Known {
				p := new(big.Rat).Mul(w, m.Points)
				l.Low.Add(l.Low, p)
				l.High.Add(l.High, p)
			} else {
				l.High.Add(l.High, new(big.Rat).Mul(w, ten))
			}
		}
		l.Eligible = len(l.Failed) == 0
		t.Lines = append(t.Lines, l)
	}
	sort.SliceStable(t.Lines, func(i, j int) bool {
		a, b := t.Lines[i], t.Lines[j]
		if a.Eligible != b.Eligible {
			return a.Eligible
		}
		if x := mid(a).Cmp(mid(b)); x != 0 {
			return x > 0
		}
		return a.ID < b.ID
	})
	in := 0
	for i := range t.Lines {
		l := &t.Lines[i]
		if !l.Eligible {
			continue
		}
		in++
		above, sure := 0, true
		for j, o := range t.Lines {
			if i == j || !o.Eligible {
				continue
			}
			switch {
			case o.Low.Cmp(l.High) > 0 && len(o.Open) == 0:
				above++
			case l.Low.Cmp(o.High) > 0: // below, whatever happens
			case o.Low.Cmp(o.High) == 0 && l.Low.Cmp(l.High) == 0 && o.Low.Cmp(l.Low) == 0:
				l.Tied = true
			default:
				sure = false
			}
		}
		if sure && t.Weight > 0 && len(l.Open) == 0 {
			l.Place = above + 1
		}
	}
	switch {
	case len(ds) == 0:
		t.Why = "There are no candidates yet."
	case in == 0:
		t.Why = "No candidate meets every must."
	case t.Weight == 0:
		t.Why = "No criterion has a weight, so there is no order."
	default:
		f := t.Lines[0]
		switch {
		case f.Place == 1 && !f.Tied:
			t.Leader = f.ID
			t.Why = f.Name + " leads."
			if f.Missing > 0 {
				t.Why = f.Name + " leads, whatever the open cells turn out to be."
			}
			if in == 1 {
				t.Why = f.Name + " is the only candidate that is still in."
			}
		case f.Tied && f.Place == 1:
			names := []string{}
			for _, l := range t.Lines {
				if l.Tied && l.Place == 1 {
					names = append(names, l.Name)
				}
			}
			t.Why = strings.Join(names, " and ") + " are exactly equal."
		default:
			t.Why = "The open cells can still change who leads."
		}
	}
	return t
}

func mid(l Line) *big.Rat { return new(big.Rat).Add(l.Low, l.High) }

// Dec writes a fraction with at most n decimals, without trailing zeros.
func Dec(x *big.Rat, n int) string {
	if x == nil {
		return ""
	}
	s := x.FloatString(n)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		s = "0"
	}
	return s
}

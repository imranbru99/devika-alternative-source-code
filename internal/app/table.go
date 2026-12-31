package app

import (
	"fmt"
	"math/big"
	"slices"
	"strings"

	"github.com/imranbru99/devika-alternative-source-code/internal/weigh"
)

// board is everything that is calculated about an investigation.
type board struct {
	G          Row
	Criteria   []Row
	Candidates []Row
	Marks      map[string]Row
	Facts      []Row
	ByFact     map[int64]Row
	W          []weigh.Criterion
	T          weigh.Table
	Sense      []weigh.Sense
	Turns      []weigh.Turn
	names      map[int64]string
	crit       map[int64]Row
}

func cellKey(criterion, candidate int64) string { return fmt.Sprintf("%d:%d", criterion, candidate) }

func criterionOf(r Row) weigh.Criterion {
	return weigh.Criterion{ID: r.I("id"), Title: r.S("title"), Must: r.B("must"), Weight: r.I("weight"), Kind: r.S("kind"), Unit: r.S("unit"), Zero: r.S("zero"), Ten: r.S("ten"), Op: r.S("op"), Bound: r.S("bound")}
}

// board loads and calculates. today decides which facts have run out.
func (s *service) board(db reader, g Row, today string) (*board, error) {
	b := &board{G: g, Marks: map[string]Row{}, ByFact: map[int64]Row{}, names: map[int64]string{}, crit: map[int64]Row{}}
	var err error
	if b.Criteria, err = db.All("SELECT * FROM criteria WHERE study_id=? AND gone=0 ORDER BY must DESC,weight DESC,id", g.I("id")); err != nil {
		return nil, err
	}
	if b.Candidates, err = db.All("SELECT * FROM candidates WHERE study_id=? ORDER BY out<>'',id", g.I("id")); err != nil {
		return nil, err
	}
	ms, err := db.All("SELECT m.* FROM marks m JOIN criteria c ON c.id=m.criterion_id WHERE c.study_id=?", g.I("id"))
	if err != nil {
		return nil, err
	}
	for _, m := range ms {
		b.Marks[cellKey(m.I("criterion_id"), m.I("candidate_id"))] = m
	}
	for _, c := range b.Criteria {
		b.W = append(b.W, criterionOf(c))
		b.crit[c.I("id")] = c
	}
	ds := []weigh.Candidate{}
	for _, d := range b.Candidates {
		b.names[d.I("id")] = d.S("name")
		if d.S("out") != "" {
			continue
		}
		x := weigh.Candidate{ID: d.I("id"), Name: d.S("name"), Cells: map[int64]weigh.Cell{}}
		for _, c := range b.Criteria {
			if m := b.Marks[cellKey(c.I("id"), d.I("id"))]; m != nil {
				x.Cells[c.I("id")] = weigh.Cell{Value: m.S("value"), Unit: m.S("unit")}
			}
		}
		ds = append(ds, x)
	}
	b.T = weigh.Calculate(b.W, ds)
	b.Sense = weigh.Sensitivity(b.W, b.T)
	b.Turns = weigh.Turns(b.W, b.T, 3)
	if b.Facts, err = db.All("SELECT f.*,x.title AS source,x.kind AS source_kind,x.address,x.created_at AS read_at,x.cut FROM facts f JOIN sources x ON x.id=f.source_id WHERE f.study_id=? ORDER BY f.id", g.I("id")); err != nil {
		return nil, err
	}
	for _, f := range b.Facts {
		f["shows"], f["shows_why"] = f.S("state"), f.S("state_why")
		if f.S("state") == "stands" && f.S("until") != "" && f.S("until") < today {
			f["shows"], f["shows_why"] = "expired", "It was entered as valid until "+sayDay(f.S("until"))+"."
		}
		f["candidate"], f["criterion"] = b.names[f.I("candidate_id")], b.crit[f.I("criterion_id")].S("title")
		f["say"] = sayValue(b.crit[f.I("criterion_id")], f.S("value"), f.S("unit"))
		b.ByFact[f.I("id")] = f
	}
	same := map[string][]Row{} // earlier facts about the same cell; only these and the one named by a person can clash
	for _, f := range b.Facts {
		k := cellKey(f.I("criterion_id"), f.I("candidate_id"))
		others := slices.Clone(same[k])
		if o := b.ByFact[f.I("against")]; o != nil && !slices.ContainsFunc(others, func(x Row) bool { return x.I("id") == o.I("id") }) {
			others = append(others, o)
		}
		if f.I("criterion_id") > 0 && f.S("value") != "" {
			same[k] = append(same[k], f)
		}
		for _, o := range others {
			if why := b.clash(o, f); why != "" {
				for _, p := range [][2]Row{{o, f}, {f, o}} {
					if p[0].S("shows") == "stands" || p[0].S("shows") == "contradicted" {
						say := fmt.Sprintf("Fact %d says otherwise.%s", p[1].I("id"), why)
						if old := p[0].S("shows_why"); p[0].S("shows") == "contradicted" {
							say = old + " " + say
						}
						p[0]["shows"], p[0]["shows_why"] = "contradicted", say
					}
				}
			}
		}
	}
	return b, nil
}

// clash says why two facts cannot both be right, or returns nothing.
func (b *board) clash(o, f Row) string {
	live := func(r Row) bool { return r.S("shows") == "stands" || r.S("shows") == "contradicted" }
	if !live(o) || !live(f) {
		return ""
	}
	if f.I("against") == o.I("id") {
		return " A person marked the two as contradicting each other."
	}
	if o.I("criterion_id") == 0 || o.I("criterion_id") != f.I("criterion_id") || o.I("candidate_id") != f.I("candidate_id") || o.S("value") == "" || f.S("value") == "" {
		return ""
	}
	if o.S("version") != "" && f.S("version") != "" && o.S("version") != f.S("version") {
		return "" // two versions may differ
	}
	x, e1 := weigh.Parse(o.S("value"))
	y, e2 := weigh.Parse(f.S("value"))
	if e1 != nil || e2 != nil {
		return ""
	}
	z, err := weigh.Convert(x, o.S("unit"), f.S("unit"))
	if err != nil || z.Cmp(y) == 0 {
		return ""
	}
	return fmt.Sprintf(" %s against %s.", o.S("say"), f.S("say"))
}

func pct(x *big.Rat) string {
	if x == nil {
		return ""
	}
	return weigh.Dec(new(big.Rat).Mul(x, big.NewRat(100, 1)), 1)
}

// points writes a total: one number, or the range that open cells leave.
func points(l weigh.Line) string {
	if l.Low.Cmp(l.High) == 0 {
		return weigh.Dec(l.Low, 2)
	}
	return weigh.Dec(l.Low, 2) + " to " + weigh.Dec(l.High, 2)
}

func sayValue(c Row, value, unit string) string {
	if value == "" {
		return ""
	}
	if c.S("kind") == weigh.YesNo {
		if value == "0" {
			return "no"
		}
		return "yes"
	}
	return strings.TrimSpace(value + " " + unit)
}

func sayRule(c Row) string {
	switch {
	case c.B("must") && c.S("kind") == weigh.YesNo:
		return "has to be yes"
	case c.B("must"):
		w := "at least "
		if c.S("op") == "<=" {
			w = "at most "
		}
		return strings.TrimSpace(w + c.S("bound") + " " + c.S("unit"))
	case c.S("kind") == weigh.YesNo:
		return "yes gives 10 points, no gives 0"
	case c.S("kind") == weigh.Number:
		return strings.TrimSpace(fmt.Sprintf("%s gives 0 points, %s gives 10, in between on a straight line", strings.TrimSpace(c.S("zero")+" "+c.S("unit")), strings.TrimSpace(c.S("ten")+" "+c.S("unit"))))
	}
	return "0 to 10 points from a person"
}

// rows prepares the table for a page.
func (b *board) rows() []Row {
	out := []Row{}
	for _, l := range b.T.Lines {
		r := Row{"id": l.ID, "name": l.Name, "total": points(l), "place": l.Place, "tied": l.Tied, "in": l.Eligible, "failed": strings.Join(l.Failed, ", "), "open": strings.Join(l.Open, ", "), "missing": l.Missing,
			"low": weigh.Dec(new(big.Rat).Mul(l.Low, big.NewRat(10, 1)), 2), "span": weigh.Dec(new(big.Rat).Mul(new(big.Rat).Sub(l.High, l.Low), big.NewRat(10, 1)), 2)}
		cells := []Row{}
		for _, c := range b.Criteria {
			m, k := b.Marks[cellKey(c.I("id"), l.ID)], l.Marks[c.I("id")]
			x := Row{"criterion": c.I("id"), "title": c.S("title"), "value": sayValue(c, m.S("value"), m.S("unit")), "wrong": k.Wrong, "known": k.Known, "must": c.B("must"), "passed": k.Passed, "points": weigh.Dec(k.Points, 2), "kind": c.S("kind")}
			if f := b.ByFact[m.I("fact_id")]; f != nil && f.S("shows") != "stands" {
				x["doubt"] = f.S("shows")
			}
			cells = append(cells, x)
		}
		r["cells"] = cells
		out = append(out, r)
	}
	return out
}

func (b *board) name(id int64) string {
	if id == 0 {
		return "a tie"
	}
	return b.names[id]
}

// tones gives every candidate the same colour on every strip of a page.
func (b *board) tone(id int64) int {
	for i, d := range b.Candidates {
		if d.I("id") == id {
			return i%6 + 1
		}
	}
	return 0
}

// senses says in words and as strips how the order depends on every weight.
func (b *board) senses() []Row {
	out := []Row{}
	for _, x := range b.Sense {
		r := Row{"title": x.Title, "now": pct(x.Now)}
		strips := []Row{}
		for _, p := range x.Stretches {
			strips = append(strips, Row{"name": b.name(p.ID), "tone": b.tone(p.ID), "from": pct(p.From), "to": pct(p.To), "width": weigh.Dec(new(big.Rat).Mul(new(big.Rat).Sub(p.To, p.From), big.NewRat(100, 1)), 3)})
		}
		r["strips"] = strips
		say := []string{}
		if x.Above != nil {
			say = append(say, fmt.Sprintf("%s leads if it counts more than %s %%", b.name(x.AboveID), pct(x.Above)))
		}
		if x.Below != nil {
			say = append(say, fmt.Sprintf("%s leads if it counts less than %s %%", b.name(x.BelowID), pct(x.Below)))
		}
		switch {
		case len(say) > 0:
			r["say"], r["turns"] = strings.Join(say, "; ")+".", true
		case b.T.Leader != 0:
			r["say"] = "The lead holds at every weight."
		default:
			r["say"] = "Nobody leads at the present weights."
		}
		out = append(out, r)
	}
	return out
}

func (b *board) turns() []string {
	out := []string{}
	for _, t := range b.Turns {
		out = append(out, fmt.Sprintf("If %s had %s instead of %s points for “%s”, %s would draw level.", b.names[t.Candidate], weigh.Dec(t.To, 2), weigh.Dec(t.From, 2), b.crit[t.Criterion].S("title"), b.names[t.Rival]))
	}
	return out
}

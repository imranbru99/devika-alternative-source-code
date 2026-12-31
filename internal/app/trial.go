package app

import (
	"encoding/csv"
	"fmt"
	"io"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/imranbru99/devika-alternative-source-code/internal/platform"
	"github.com/imranbru99/devika-alternative-source-code/internal/weigh"
)

const mostReadings = 20000

// outcome is what a trial says, calculated anew each time from the numbers that count.
type outcome struct {
	Rows   []Row
	Duels  []string
	Say    string
	Median map[int64]*big.Rat
}

func trialOp(t Row) string {
	if t.S("better") == "high" {
		return ">="
	}
	return "<="
}

func (s *service) outcome(db reader, t Row, names map[int64]string) (outcome, error) {
	o := outcome{Median: map[int64]*big.Rat{}}
	rs, err := db.All("SELECT candidate_id,value,left_out FROM readings WHERE trial_id=? ORDER BY id", t.I("id"))
	if err != nil {
		return o, err
	}
	order, xs, left := []int64{}, map[int64][]*big.Rat{}, map[int64]int64{}
	for _, r := range rs {
		k := r.I("candidate_id")
		if xs[k] == nil {
			order, xs[k] = append(order, k), []*big.Rat{}
		}
		if r.S("left_out") != "" {
			left[k]++
			continue
		}
		if x, err := weigh.Parse(r.S("value")); err == nil {
			xs[k] = append(xs[k], x)
		}
	}
	bound, boundErr := weigh.Parse(t.S("bound"))
	// one scale for all, so that the strips can be compared
	var lo, hi *big.Rat
	for _, k := range order {
		for _, x := range xs[k] {
			if lo == nil || x.Cmp(lo) < 0 {
				lo = x
			}
			if hi == nil || x.Cmp(hi) > 0 {
				hi = x
			}
		}
	}
	place := func(x *big.Rat) string {
		if x == nil || lo == nil || lo.Cmp(hi) == 0 {
			return "50"
		}
		p := new(big.Rat).Quo(new(big.Rat).Sub(x, lo), new(big.Rat).Sub(hi, lo))
		return weigh.Dec(p.Mul(p, big.NewRat(100, 1)), 2)
	}
	for _, k := range order {
		m := weigh.Summarise(xs[k])
		r := Row{"id": k, "name": names[k], "n": m.N, "left": left[k], "median": weigh.Dec(m.Median, 6), "least": weigh.Dec(m.Least, 6), "most": weigh.Dec(m.Most, 6)}
		if m.N > 0 {
			o.Median[k] = m.Median
			r["p_least"], r["p_most"], r["p_median"] = place(m.Least), place(m.Most), place(m.Median)
			dots := []string{}
			for i, x := range xs[k] {
				if i == 200 {
					break
				}
				dots = append(dots, place(x))
			}
			r["dots"] = dots
		}
		if m.From != nil {
			r["from"], r["to"], r["p_from"], r["p_to"] = weigh.Dec(m.From, 6), weigh.Dec(m.To, 6), place(m.From), place(m.To)
			a, _ := weigh.Parse(r.S("p_from"))
			b, _ := weigh.Parse(r.S("p_to"))
			r["p_span"] = weigh.Dec(new(big.Rat).Sub(b, a), 2)
		}
		if boundErr == nil && m.N > 0 {
			r["met"] = fmt.Sprintf("%d of %d", weigh.Met(xs[k], trialOp(t), bound), m.N)
			r["met_median"] = weigh.Met([]*big.Rat{m.Median}, trialOp(t), bound) == 1
		}
		o.Rows = append(o.Rows, r)
	}
	for i, a := range order {
		for _, b := range order[i+1:] {
			if len(o.Duels) >= 15 || len(xs[a]) == 0 || len(xs[b]) == 0 || len(xs[a])*len(xs[b]) > 4_000_000 {
				continue
			}
			d := weigh.Compare(xs[a], xs[b], t.S("better") != "high")
			x, y, wins := a, b, d.Wins
			if 2*(d.Wins)+d.Ties < d.Pairs {
				x, y, wins = b, a, d.Pairs-d.Ties-d.Wins
			}
			say := fmt.Sprintf("%s was better than %s in %d of %d pairs of readings.", names[x], names[y], wins, d.Pairs)
			switch {
			case !d.Enough:
				say += " With fewer than six readings on each side, that is a hint and no proof."
			case d.Clear:
				say += " The ranges of the two medians do not touch, so the difference is clear."
			default:
				say += " The ranges of the two medians overlap, so the difference is not clear."
			}
			o.Duels = append(o.Duels, say)
		}
	}
	return o, nil
}

// addReadings stores numbers. The first one closes the hypothesis and the limit to changes.
func (a *act) addReadings(t Row, in []Row, way string) error {
	if err := a.need(open); err != nil {
		return err
	}
	if t.S("status") != "open" {
		return userErr("This trial is finished. Plan a new one for more readings.")
	}
	if len(in) == 0 {
		return userErr("There is no reading to store.")
	}
	if a.Int("SELECT COUNT(*) FROM readings WHERE trial_id=?", t.I("id"))+int64(len(in)) > mostReadings {
		return userErr("A trial holds up to 20,000 readings.")
	}
	for i, r := range in {
		where := ""
		if len(in) > 1 {
			where = fmt.Sprintf("Line %d: ", i+1)
			if r.I("line") > 0 {
				where = fmt.Sprintf("Line %d: ", r.I("line"))
			}
		}
		v := strings.TrimSpace(r.S("value"))
		if _, err := weigh.Parse(v); err != nil {
			return userErr(where + capital(err.Error()) + ". Nothing was stored.")
		}
		id := r.I("candidate_id")
		if id == 0 {
			id = a.Int("SELECT id FROM candidates WHERE study_id=? AND name=? AND out=''", a.g.I("id"), line(r.S("candidate"), 100))
		} else {
			id = a.Int("SELECT id FROM candidates WHERE study_id=? AND id=? AND out=''", a.g.I("id"), id)
		}
		if id == 0 {
			return userErr(where + "“" + short(r.S("candidate")) + "” is not a candidate that is still in. Nothing was stored.")
		}
		if _, err := a.Insert("readings", Row{"trial_id": t.I("id"), "candidate_id": id, "user_id": a.uid, "value": v, "note": line(r.S("note"), 300), "way": way, "created_at": a.s.now()}); err != nil {
			return err
		}
	}
	if t.I("first_at") == 0 {
		if err := a.Run("UPDATE trials SET first_at=? WHERE id=?", a.s.now(), t.I("id")); err != nil {
			return err
		}
	}
	return a.log(fmt.Sprintf("stored %s for “%s”", plural(int64(len(in)), "reading"), t.S("title")), "", "")
}

// readCSV reads lines of the form "candidate, number, remark". A heading in the first line is left out.
func readCSV(t string) ([]Row, error) {
	t = strings.TrimPrefix(t, "\uFEFF")
	first, _, _ := strings.Cut(strings.TrimSpace(t), "\n")
	sep := ','
	for _, r := range []rune{'\t', ';'} {
		if strings.ContainsRune(first, r) {
			sep = r
			break
		}
	}
	if !utf8.ValidString(t) {
		return nil, userErr("The file is not UTF-8 text.")
	}
	r := csv.NewReader(strings.NewReader(t))
	r.Comma, r.FieldsPerRecord, r.TrimLeadingSpace = sep, -1, true
	out := []Row{}
	for i := 0; ; i++ {
		f, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, userErr("The table could not be read. Each line needs a candidate and a number, parted by a comma, a semicolon or a tab.")
		}
		n, _ := r.FieldPos(0)
		if len(f) == 1 && strings.TrimSpace(f[0]) == "" {
			continue
		}
		if len(f) < 2 {
			return nil, userErr(fmt.Sprintf("Line %d has no number.", n))
		}
		if _, err := weigh.Parse(f[1]); err != nil && i == 0 && !strings.ContainsAny(f[1], "0123456789") {
			continue // the heading
		}
		x := Row{"candidate": f[0], "value": f[1], "line": int64(n)}
		if len(f) > 2 {
			if sep == ',' && len(f) == 3 && plainNumber(strings.TrimSpace(f[2])) {
				return nil, userErr(fmt.Sprintf("Line %d has two numbers. If “%s,%s” is one number, write it with a point.", n, strings.TrimSpace(f[1]), strings.TrimSpace(f[2])))
			}
			x["note"] = strings.Join(f[2:], ", ")
		}
		if out = append(out, x); len(out) > mostReadings {
			return nil, userErr("A trial holds up to 20,000 readings.")
		}
	}
	return out, nil
}

func (a *act) newTrial(get func(string) string) (int64, error) {
	if err := a.need(setup, open); err != nil {
		return 0, err
	}
	r := Row{"study_id": a.g.I("id"), "user_id": a.uid, "created_at": a.s.now()}
	if err := trialFields(r, get); err != nil {
		return 0, err
	}
	if a.Int("SELECT COUNT(*) FROM trials WHERE study_id=?", a.g.I("id")) >= 100 {
		return 0, userErr("An investigation holds up to 100 trials.")
	}
	id, err := a.Insert("trials", r)
	if err != nil {
		return 0, err
	}
	return id, a.log("planned the trial “"+r.S("title")+"”", r.S("hypothesis"), "")
}

func trialFields(r Row, get func(string) string) error {
	r["title"], r["hypothesis"], r["steps"], r["unit"], r["better"], r["bound"] = line(get("title"), 150), clean(get("hypothesis"), 1000), clean(get("steps"), 5000), line(get("unit"), 20), "low", line(get("bound"), 40)
	if get("better") == "high" {
		r["better"] = "high"
	}
	if r.S("title") == "" || r.S("hypothesis") == "" || r.S("steps") == "" {
		return userErr("A trial needs a title, what you expect, and steps that somebody else could repeat.")
	}
	if r.S("bound") != "" {
		if _, err := weigh.Parse(r.S("bound")); err != nil {
			return userErr("The expected number: " + err.Error() + ".")
		}
	}
	return nil
}

func (s *service) trialRoutes() {
	a := s.a
	a.Member("GET /app/studies/{id}/trials", "viewer", func(c *ctx) error {
		g, err := studyOf(a.DB, c, c.ID("id"))
		if err != nil {
			return err
		}
		ts, err := a.DB.All("SELECT t.*,(SELECT COUNT(*) FROM readings r WHERE r.trial_id=t.id) AS n FROM trials t WHERE t.study_id=? ORDER BY t.id DESC", g.I("id"))
		if err != nil {
			return err
		}
		return s.page(c, g, "trials", "trials", Row{"Trials": ts, "Names": s.names(c.WSID()), "Empty": Row{"title": "", "hypothesis": "", "steps": "", "unit": "", "bound": "", "better": "low"}})
	})
	a.Member("POST /app/studies/{id}/trials", "editor", func(c *ctx) error {
		id := int64(0)
		err := s.do(c, c.ID("id"), func(x *act) (err error) { id, err = x.newTrial(c.F); return })
		if err != nil {
			return s.after(c, err, "/app/studies/%d/trials", c.ID("id"), "")
		}
		return c.Go(fmt.Sprintf("/app/trials/%d", id), "The trial is planned. The first reading locks what you expect.")
	})
	a.Member("GET /app/trials/{id}", "viewer", func(c *ctx) error {
		t, g, err := s.child(c, "trials", c.ID("id"))
		if err != nil {
			return err
		}
		b, err := s.board(a.DB, g, s.today(a.DB, c.UID()))
		if err != nil {
			return err
		}
		o, err := s.outcome(a.DB, t, b.names)
		if err != nil {
			return err
		}
		rs, err := a.DB.All("SELECT r.*,d.name AS candidate FROM readings r JOIN candidates d ON d.id=r.candidate_id WHERE r.trial_id=? ORDER BY r.id DESC LIMIT 300", t.I("id"))
		if err != nil {
			return err
		}
		nums := []Row{}
		for _, k := range b.Criteria {
			if k.S("kind") == weigh.Number {
				nums = append(nums, k)
			}
		}
		return s.page(c, g, "trials", "trial", Row{"T": t, "O": o, "Readings": rs, "Total": a.DB.Int("SELECT COUNT(*) FROM readings WHERE trial_id=?", t.I("id")), "Cands": b.Candidates, "Numbers": nums, "Names": s.names(c.WSID())})
	})
	a.Member("POST /app/trials/{id}", "editor", func(c *ctx) error {
		_, g, err := s.child(c, "trials", c.ID("id"))
		if err != nil {
			return err
		}
		err = s.do(c, g.I("id"), func(x *act) error {
			if err := x.need(setup, open); err != nil {
				return err
			}
			t, err := x.part("trials", c.ID("id"))
			if err != nil {
				return err
			}
			if t.I("first_at") > 0 {
				return userErr("There are readings already. What was expected before cannot be rewritten after. Plan a new trial instead.")
			}
			r := Row{}
			if err := trialFields(r, c.F); err != nil {
				return err
			}
			if err := x.Run("UPDATE trials SET title=?,hypothesis=?,steps=?,unit=?,better=?,bound=? WHERE id=?", r["title"], r["hypothesis"], r["steps"], r["unit"], r["better"], r["bound"], t.I("id")); err != nil {
				return err
			}
			return x.log("changed the plan of “"+r.S("title")+"”", "", "")
		})
		return s.after(c, err, "/app/trials/%d", c.ID("id"), "Saved.")
	})
	a.Member("POST /app/trials/{id}/readings", "editor", func(c *ctx) error {
		_, g, err := s.child(c, "trials", c.ID("id"))
		if err != nil {
			return err
		}
		in, way := []Row{}, "hand"
		if t := c.R.FormValue("table"); strings.TrimSpace(t) != "" {
			if in, err = readCSV(t); err != nil {
				return err
			}
			way = "table"
		} else {
			d, _ := strconv.ParseInt(c.F("candidate"), 10, 64)
			for _, v := range strings.Fields(c.F("values")) {
				in = append(in, Row{"candidate_id": d, "value": v, "note": c.F("note")})
			}
		}
		err = s.do(c, g.I("id"), func(x *act) error {
			t, err := x.part("trials", c.ID("id"))
			if err != nil {
				return err
			}
			return x.addReadings(t, in, way)
		})
		return s.after(c, err, "/app/trials/%d", c.ID("id"), plural(int64(len(in)), "reading")+" stored.")
	})
	a.Member("POST /app/readings/{id}/leave", "editor", func(c *ctx) error {
		r, err := a.DB.One("SELECT r.*,t.study_id FROM readings r JOIN trials t ON t.id=r.trial_id WHERE r.id=?", c.ID("id"))
		if err != nil {
			return err
		}
		if r == nil {
			return platform.ErrNotFound
		}
		err = s.do(c, r.I("study_id"), func(x *act) error {
			if err := x.need(open); err != nil {
				return err
			}
			t, err := x.part("trials", r.I("trial_id"))
			if err != nil {
				return err
			}
			if t.S("status") != "open" {
				return userErr("This trial is finished.")
			}
			why := line(c.F("why"), 300)
			if c.F("do") == "back" {
				why = ""
			} else if why == "" {
				return userErr("Say why this reading does not count. It stays visible with the reason.")
			}
			if err := x.Run("UPDATE readings SET left_out=? WHERE id=?", why, r.I("id")); err != nil {
				return err
			}
			if why == "" {
				return x.log("counted a reading again in “"+t.S("title")+"”", r.S("value"), "")
			}
			return x.log("left out a reading of “"+t.S("title")+"”", r.S("value")+": "+why, "")
		})
		return s.after(c, err, "/app/trials/%d", r.I("trial_id"), "")
	})
	a.Member("POST /app/trials/{id}/finish", "editor", func(c *ctx) error {
		_, g, err := s.child(c, "trials", c.ID("id"))
		if err != nil {
			return err
		}
		n := int64(0)
		err = s.do(c, g.I("id"), func(x *act) error {
			if err := x.need(open); err != nil {
				return err
			}
			t, err := x.part("trials", c.ID("id"))
			if err != nil {
				return err
			}
			if t.S("status") != "open" {
				return userErr("This trial is finished already.")
			}
			b, err := s.board(x, x.g, x.today())
			if err != nil {
				return err
			}
			o, err := s.outcome(x, t, b.names)
			if err != nil {
				return err
			}
			if len(o.Median) == 0 {
				return userErr("There is no reading that counts yet.")
			}
			v, say := c.F("verdict"), clean(c.F("conclusion"), 2000)
			if v != "held" && v != "failed" && v != "unclear" {
				return userErr("Say whether what you expected came true.")
			}
			if say == "" {
				return userErr("Write down what the trial showed, also when it showed nothing.")
			}
			if err := x.Run("UPDATE trials SET status='done',verdict=?,conclusion=?,closed_at=? WHERE id=?", v, say, s.now(), t.I("id")); err != nil {
				return err
			}
			if err := x.log("finished the trial “"+t.S("title")+"”", say, ""); err != nil {
				return err
			}
			k, _ := strconv.ParseInt(c.F("criterion"), 10, 64)
			if k == 0 {
				return nil
			}
			for _, d := range b.Candidates {
				m := o.Median[d.I("id")]
				if m == nil || d.S("out") != "" {
					continue
				}
				count := ""
				for _, r := range o.Rows {
					if r.I("id") == d.I("id") {
						count = plural(r.I("n"), "reading")
					}
				}
				if err := x.mark(k, d.I("id"), Row{"value": weigh.Dec(m, 6), "unit": t.S("unit"), "why": "Median of " + count + " in the trial “" + t.S("title") + "”.", "trial_id": t.I("id")}, -1); err != nil {
					return err
				}
				n++
			}
			return nil
		})
		msg := "The trial is finished."
		if n > 0 {
			msg += " " + plural(n, "median") + " went into the table."
		}
		return s.after(c, err, "/app/trials/%d", c.ID("id"), msg)
	})
	a.Member("GET /app/trials/{id}/readings.csv", "viewer", func(c *ctx) error {
		t, _, err := s.child(c, "trials", c.ID("id"))
		if err != nil {
			return err
		}
		rs, err := a.DB.All("SELECT r.*,d.name AS candidate FROM readings r JOIN candidates d ON d.id=r.candidate_id WHERE r.trial_id=? ORDER BY r.id", t.I("id"))
		if err != nil {
			return err
		}
		rows := [][]string{{"Candidate", "Reading", "Unit", "Remark", "Left out because"}}
		for _, r := range rs {
			rows = append(rows, []string{r.S("candidate"), r.S("value"), t.S("unit"), r.S("note"), r.S("left_out")})
		}
		return writeCSV(c, "readings.csv", rows)
	})
}

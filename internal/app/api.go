package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/imranbru99/devika-alternative-source-code/internal/weigh"
)

// body reads a JSON object. Lists of texts become lines.
func body(c *ctx) (func(string) string, map[string]any, error) {
	in := map[string]any{}
	if json.NewDecoder(c.R.Body).Decode(&in) != nil {
		return nil, nil, userErr("Send a JSON object.")
	}
	return func(k string) string {
		if l, ok := in[k].([]any); ok {
			out := []string{}
			for _, x := range l {
				out = append(out, text(x, 2000))
			}
			return strings.Join(out, "\n")
		}
		return text(in[k], 20000)
	}, in, nil
}

func apiStudy(g Row) Row {
	return Row{"id": g.I("id"), "title": g.S("title"), "question": g.S("question"), "status": g.S("status"), "dependency": g.S("dep"), "private": g.B("private"), "created_at": g.I("created_at")}
}

func apiFact(f Row) Row {
	return Row{"id": f.I("id"), "candidate": f.S("candidate"), "criterion": f.S("criterion"), "text": f.S("text"), "quote": f.S("quote"), "value": f.S("value"), "unit": f.S("unit"), "version": f.S("version"), "date": f.S("dated"), "valid_until": f.S("until"), "state": f.S("shows"), "why": f.S("shows_why"), "source": f.S("source"), "address": f.S("address"), "read_at": f.I("read_at")}
}

// pickID accepts the number of a record or its name.
func pickID(rs []Row, field, v string) string {
	for _, r := range rs {
		if v != "" && (r.S("id") == v || strings.EqualFold(r.S(field), v)) {
			return r.S("id")
		}
	}
	if v == "" {
		return ""
	}
	return "-1"
}

func (s *service) apiRoutes() {
	a := s.a
	a.API("GET /api/v1/studies", "viewer", func(c *ctx) error {
		gs, err := a.DB.All("SELECT g.* FROM studies g WHERE g.workspace_id=? AND "+seen+" ORDER BY g.id DESC LIMIT 200", append([]any{c.WSID()}, seenArgs(c)...)...)
		if err != nil {
			return err
		}
		out := []Row{}
		for _, g := range gs {
			out = append(out, apiStudy(g))
		}
		return c.JSON(200, Row{"data": out})
	})
	a.API("POST /api/v1/studies", "editor", func(c *ctx) error {
		get, in, err := body(c)
		if err != nil {
			return err
		}
		private, _ := in["private"].(bool)
		id, err := s.begin(c, get, private)
		if err != nil {
			return err
		}
		return c.JSON(201, Row{"id": id, "status": setup})
	})
	a.API("GET /api/v1/studies/{id}", "viewer", func(c *ctx) error {
		g, err := studyOf(a.DB, c, c.ID("id"))
		if err != nil {
			return err
		}
		b, err := s.board(a.DB, g, s.today(a.DB, c.UID()))
		if err != nil {
			return err
		}
		o := apiStudy(g)
		cs, rows, facts, trials := []Row{}, []Row{}, []Row{}, []Row{}
		for _, k := range b.Criteria {
			cs = append(cs, Row{"id": k.I("id"), "title": k.S("title"), "must": k.B("must"), "weight": k.I("weight"), "kind": k.S("kind"), "unit": k.S("unit"), "rule": sayRule(k), "added_late": k.B("late")})
		}
		for i, r := range b.rows() {
			vals := []Row{}
			for _, x := range r["cells"].([]Row) {
				vals = append(vals, Row{"criterion": x.S("title"), "value": x.S("value"), "points": x.S("points")})
			}
			l := b.T.Lines[i]
			rows = append(rows, Row{"candidate_id": l.ID, "candidate": l.Name, "place": l.Place, "tied": l.Tied, "points_from": weigh.Dec(l.Low, 4), "points_to": weigh.Dec(l.High, 4), "musts_not_met": append([]string{}, l.Failed...), "musts_not_known": append([]string{}, l.Open...), "values": vals})
		}
		for _, f := range b.Facts {
			facts = append(facts, apiFact(f))
		}
		ts, err := a.DB.All("SELECT * FROM trials WHERE study_id=? ORDER BY id", g.I("id"))
		if err != nil {
			return err
		}
		for _, t := range ts {
			trials = append(trials, Row{"id": t.I("id"), "title": t.S("title"), "hypothesis": t.S("hypothesis"), "status": t.S("status"), "unit": t.S("unit")})
		}
		sense := []Row{}
		for _, x := range b.senses() {
			sense = append(sense, Row{"criterion": x.S("title"), "share_now": x.S("now"), "says": x.S("say")})
		}
		o["criteria"], o["table"], o["says"], o["sensitivity"], o["facts"], o["trials"] = cs, rows, b.T.Why, sense, facts, trials
		return c.JSON(200, o)
	})
	a.API("POST /api/v1/studies/{id}/facts", "editor", func(c *ctx) error {
		get, _, err := body(c)
		if err != nil {
			return err
		}
		g, err := studyOf(a.DB, c, c.ID("id"))
		if err != nil {
			return err
		}
		b, err := s.board(a.DB, g, s.today(a.DB, c.UID()))
		if err != nil {
			return err
		}
		if get("source_text") == "" || get("source_title") == "" {
			return userErr("Send source_title and source_text. The quotation is looked up in the text.")
		}
		d, err := read([]byte(get("source_text")), "text/plain; charset=utf-8", get("source_title"))
		if err != nil {
			return err
		}
		n := int64(0)
		err = s.do(c, g.I("id"), func(x *act) error {
			id, err := x.addSource("file", "", d, func(k string) string {
				return map[string]string{"title": get("source_title"), "version": get("version"), "dated": get("date")}[k]
			})
			if err != nil {
				return err
			}
			src, err := x.part("sources", id)
			if err != nil {
				return err
			}
			n, err = x.addFact(src, func(k string) string {
				switch k {
				case "candidate":
					return pickID(b.Candidates, "name", get(k))
				case "criterion":
					if v := pickID(b.Criteria, "title", get(k)); v != "-1" {
						return v
					}
					return "999999999999"
				case "dated":
					return get("date")
				case "until":
					return get("valid_until")
				case "against":
					return ""
				}
				return get(k)
			}, false)
			return err
		})
		if err != nil {
			return err
		}
		return c.JSON(201, Row{"id": n})
	})
	a.API("POST /api/v1/trials/{id}/readings", "editor", func(c *ctx) error {
		_, in, err := body(c)
		if err != nil {
			return err
		}
		_, g, err := s.child(c, "trials", c.ID("id"))
		if err != nil {
			return err
		}
		rs := []Row{}
		for i, x := range many(in["readings"]) {
			m, ok := x.(map[string]any)
			if !ok {
				return userErr(fmt.Sprintf("Entry %d of readings is not an object.", i+1))
			}
			rs = append(rs, Row{"candidate": text(m["candidate"], 100), "value": text(m["value"], 60), "note": text(m["note"], 300)})
		}
		err = s.do(c, g.I("id"), func(x *act) error {
			t, err := x.part("trials", c.ID("id"))
			if err != nil {
				return err
			}
			return x.addReadings(t, rs, "api")
		})
		if err != nil {
			return err
		}
		return c.JSON(201, Row{"stored": len(rs)})
	})
	a.API("GET /api/v1/decisions", "viewer", func(c *ctx) error {
		ds, err := s.findDecisions(c, line(c.F("q"), 200))
		if err != nil {
			return err
		}
		out := []Row{}
		for _, d := range ds {
			out = append(out, Row{"id": d.I("id"), "study_id": d.I("study_id"), "title": d.S("title"), "chosen": d.S("chosen"), "status": d.S("status"), "review_on": d.S("review_on"), "open_alerts": d.I("alerts"), "created_at": d.I("created_at")})
		}
		return c.JSON(200, Row{"data": out})
	})
	a.API("GET /api/v1/decisions/{id}", "viewer", func(c *ctx) error {
		d, g, err := s.decisionOf(c, c.ID("id"))
		if err != nil {
			return err
		}
		r, err := s.record(d, g, s.today(a.DB, c.UID()))
		if err != nil {
			return err
		}
		return c.JSON(200, Row{"id": d.I("id"), "study_id": g.I("id"), "title": g.S("title"), "chosen": d.S("chosen"), "reasons": d.S("reasons"), "consequences": d.S("consequences"), "status": d.S("status"), "review_on": d.S("review_on"), "markdown": markdown(r, s.names(c.WSID()))})
	})
	a.API("POST /api/v1/lists/{id}", "editor", func(c *ctx) error {
		get, in, err := body(c)
		if err != nil {
			return err
		}
		l, err := s.listOf(c, c.ID("id"))
		if err != nil {
			return err
		}
		t, _ := in["text"].(string)
		file := get("file")
		if file == "" {
			file = l.S("kind")
		}
		_, n, err := s.putList(c, l.I("id"), "", file, t)
		if err != nil {
			return err
		}
		cs, err := a.DB.All("SELECT name,old,new,step FROM list_changes WHERE list_id=? ORDER BY id DESC LIMIT ?", l.I("id"), n)
		if err != nil {
			return err
		}
		return c.JSON(200, Row{"changes": append([]Row{}, cs...)})
	})
}

package app

import (
	"encoding/csv"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/imranbru99/devika-alternative-source-code/internal/platform"
	"github.com/imranbru99/devika-alternative-source-code/internal/weigh"
)

// page fills in what every page of an investigation shows.
func (s *service) page(c *ctx, g Row, tab, template string, data Row) error {
	id := g.I("id")
	data["G"], data["Tab"], data["Leads"], data["Mine"] = g, tab, leads(c, g), g.I("user_id") == c.UID()
	data["Write"] = c.Can("editor") && (g.S("status") == setup || g.S("status") == open)
	data["Title"], data["Lead"] = g.S("title"), s.names(c.WSID())[g.I("user_id")]
	data["Ready"] = s.model(c.WSID()).Ready()
	data["NFacts"] = s.a.DB.Int("SELECT COUNT(*) FROM facts WHERE study_id=?", id)
	data["NTrials"] = s.a.DB.Int("SELECT COUNT(*) FROM trials WHERE study_id=?", id)
	data["LastDecision"] = s.a.DB.Int("SELECT id FROM decisions WHERE study_id=? ORDER BY status='standing' DESC,id DESC LIMIT 1", id)
	data["NAlerts"] = s.a.DB.Int("SELECT COUNT(*) FROM alerts x JOIN decisions d ON d.id=x.decision_id WHERE d.study_id=? AND x.status='open'", id)
	return c.Render(template, data)
}

func (s *service) studyRoutes() {
	a := s.a
	a.Member("GET /app/studies", "viewer", func(c *ctx) error {
		st, q := c.F("status"), line(c.F("q"), 100)
		gs, err := a.DB.All("SELECT g.*,u.name AS lead,(SELECT COUNT(*) FROM facts f WHERE f.study_id=g.id) AS facts,(SELECT COUNT(*) FROM candidates d WHERE d.study_id=g.id AND d.out='') AS cands,(SELECT chosen FROM decisions d WHERE d.study_id=g.id ORDER BY d.status='standing' DESC,d.id DESC LIMIT 1) AS chosen FROM studies g LEFT JOIN users u ON u.id=g.user_id WHERE g.workspace_id=? AND "+seen+" ORDER BY g.status IN ('decided','dropped'),g.touched_at DESC,g.id DESC LIMIT 500", append([]any{c.WSID()}, seenArgs(c)...)...)
		if err != nil {
			return err
		}
		gs = slices.DeleteFunc(gs, func(g Row) bool {
			return st != "" && g.S("status") != st || q != "" && !hasAll(g.S("title")+" "+g.S("question")+" "+g.S("dep"), q)
		})
		return c.Render("studies", Row{"Title": "Investigations", "Studies": gs, "Status": st, "Q": q, "Write": c.Can("editor")})
	})
	a.Member("GET /app/studies/new", "editor", func(c *ctx) error {
		g := Row{"title": "", "question": "", "background": "", "dep": ""}
		if id, _ := strconv.ParseInt(c.F("dep"), 10, 64); id > 0 {
			d, err := a.DB.One("SELECT d.* FROM deps d JOIN lists l ON l.id=d.list_id WHERE d.id=? AND l.workspace_id=?", id, c.WSID())
			if err != nil {
				return err
			}
			if d == nil {
				return platform.ErrNotFound
			}
			g["dep"], g["title"], g["question"] = d.S("name"), "Keep or replace "+d.S("name"), "Do we stay with "+strings.TrimSpace(d.S("name")+" "+d.S("wants"))+", or is there something that fits us better?"
			if to := line(c.F("to"), 100); to != "" {
				g["title"], g["question"] = "Move "+d.S("name")+" to "+to, "How do we move from "+d.S("name")+" "+d.S("wants")+" to "+to+", and when?"
			}
		}
		sets, err := a.DB.All("SELECT id,name FROM criteria_sets WHERE workspace_id=? ORDER BY name", c.WSID())
		if err != nil {
			return err
		}
		return c.Render("study_new", Row{"Title": "New investigation", "G": g, "Sets": sets})
	})
	a.Member("GET /app/studies/export.csv", "viewer", func(c *ctx) error {
		gs, err := a.DB.All("SELECT g.*,(SELECT chosen FROM decisions d WHERE d.study_id=g.id AND d.status='standing') AS chosen,(SELECT review_on FROM decisions d WHERE d.study_id=g.id AND d.status='standing') AS review_on FROM studies g WHERE g.workspace_id=? AND "+seen+" ORDER BY g.id", append([]any{c.WSID()}, seenArgs(c)...)...)
		if err != nil {
			return err
		}
		rows := [][]string{{"Number", "Title", "Question", "State", "Dependency", "Chosen", "Review on", "Started"}}
		for _, g := range gs {
			rows = append(rows, []string{g.S("id"), g.S("title"), g.S("question"), g.S("status"), g.S("dep"), g.S("chosen"), g.S("review_on"), stampDay(g.I("created_at"))})
		}
		return writeCSV(c, "investigations.csv", rows)
	})
	a.Member("POST /app/studies", "editor", func(c *ctx) error {
		id, err := s.begin(c, c.F, c.F("private") == "1")
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/studies/%d/criteria", id), "")
	})
	a.Member("GET /app/studies/{id}", "viewer", func(c *ctx) error {
		g, err := studyOf(a.DB, c, c.ID("id"))
		if err != nil {
			return err
		}
		b, err := s.board(a.DB, g, s.today(a.DB, c.UID()))
		if err != nil {
			return err
		}
		doubts := []Row{}
		for _, f := range b.Facts {
			if f.S("shows") != "stands" {
				doubts = append(doubts, f)
			}
		}
		shifts, err := a.DB.All("SELECT * FROM shifts WHERE study_id=? ORDER BY id DESC", g.I("id"))
		if err != nil {
			return err
		}
		return s.page(c, g, "table", "study", Row{"Bd": b, "Rows": b.rows(), "Senses": b.senses(), "Turns": b.turns(), "Doubts": doubts, "Shifts": shifts, "Why": b.T.Why, "Names": s.names(c.WSID()), "Rules": rulesOf(b)})
	})
	a.Member("GET /app/studies/{id}/criteria", "viewer", func(c *ctx) error {
		g, err := studyOf(a.DB, c, c.ID("id"))
		if err != nil {
			return err
		}
		b, err := s.board(a.DB, g, s.today(a.DB, c.UID()))
		if err != nil {
			return err
		}
		shifts, err := a.DB.All("SELECT * FROM shifts WHERE study_id=? ORDER BY id DESC", g.I("id"))
		if err != nil {
			return err
		}
		props, err := s.props(g, "criteria", "candidate")
		if err != nil {
			return err
		}
		edit := Row(nil)
		if id, _ := strconv.ParseInt(c.F("edit"), 10, 64); id > 0 {
			edit = b.crit[id]
		}
		if edit == nil {
			edit = Row{"id": 0, "kind": weigh.Scale, "weight": 10, "op": "<="}
		}
		return s.page(c, g, "criteria", "criteria", Row{"Bd": b, "Rules": rulesOf(b), "Shifts": shifts, "Names": s.names(c.WSID()), "Props": props, "Edit": edit, "Units": weigh.Units(), "Jobs": s.jobsOf(g, "criteria", "candidates")})
	})
	a.Member("POST /app/studies/{id}/criteria", "editor", func(c *ctx) error {
		return s.after(c, s.do(c, c.ID("id"), func(x *act) error { return x.putCriterion(c.F) }), "/app/studies/%d/criteria", c.ID("id"), "The criterion is saved.")
	})
	a.Member("POST /app/criteria/{id}/drop", "editor", func(c *ctx) error {
		_, g, err := s.child(c, "criteria", c.ID("id"))
		if err != nil {
			return err
		}
		err = s.do(c, g.I("id"), func(x *act) error {
			r, err := x.part("criteria", c.ID("id"))
			if err != nil || r.B("gone") {
				return err
			}
			return x.shift("took out “"+r.S("title")+"”", line(c.F("reason"), 500), func() error { return x.Run("UPDATE criteria SET gone=1,rev=rev+1 WHERE id=?", r.I("id")) })
		})
		return s.after(c, err, "/app/studies/%d/criteria", g.I("id"), "The criterion was taken out.")
	})
	a.Member("POST /app/studies/{id}/fix", "editor", func(c *ctx) error {
		err := s.do(c, c.ID("id"), func(x *act) error {
			if !leads(c, x.g) {
				return platform.ErrForbidden
			}
			return x.fix()
		})
		return s.after(c, err, "/app/studies/%d/evidence", c.ID("id"), "The criteria are fixed. From now on every change of them is written down.")
	})
	a.Member("POST /app/studies/{id}/candidates", "editor", func(c *ctx) error {
		err := s.do(c, c.ID("id"), func(x *act) error { _, err := x.addCandidate(c.F("name"), c.F("version"), c.F("about")); return err })
		return s.after(c, err, "/app/studies/%d/criteria", c.ID("id"), "")
	})
	a.Member("POST /app/candidates/{id}", "editor", func(c *ctx) error {
		_, g, err := s.child(c, "candidates", c.ID("id"))
		if err != nil {
			return err
		}
		err = s.do(c, g.I("id"), func(x *act) error {
			if err := x.need(setup, open); err != nil {
				return err
			}
			r, err := x.part("candidates", c.ID("id"))
			if err != nil {
				return err
			}
			switch c.F("do") {
			case "out":
				why := line(c.F("reason"), 500)
				if why == "" {
					return userErr("Say why " + r.S("name") + " is out. The reason goes into the record.")
				}
				if err := x.Run("UPDATE candidates SET out=? WHERE id=?", why, r.I("id")); err != nil {
					return err
				}
				return x.log("ruled out "+r.S("name"), why, "")
			case "in":
				if err := x.Run("UPDATE candidates SET out='' WHERE id=?", r.I("id")); err != nil {
					return err
				}
				return x.log("brought back "+r.S("name"), "", "")
			}
			name := line(c.F("name"), 100)
			if name == "" {
				return userErr("The candidate needs a name.")
			}
			if x.Int("SELECT COUNT(*) FROM candidates WHERE study_id=? AND name=? AND id<>?", x.g.I("id"), name, r.I("id")) > 0 {
				return userErr("There is a candidate with this name already.")
			}
			if err := x.Run("UPDATE candidates SET name=?,version=?,about=? WHERE id=?", name, line(c.F("version"), 60), clean(c.F("about"), 1000), r.I("id")); err != nil {
				return err
			}
			return x.log("changed the entry of "+r.S("name"), "", "")
		})
		return s.after(c, err, "/app/studies/%d/criteria", g.I("id"), "Saved.")
	})
	a.Member("GET /app/studies/{id}/cell", "viewer", s.cellPage)
	a.Member("POST /app/studies/{id}/cell", "editor", func(c *ctx) error {
		cr, _ := strconv.ParseInt(c.F("criterion"), 10, 64)
		cd, _ := strconv.ParseInt(c.F("candidate"), 10, 64)
		rev, _ := strconv.ParseInt(c.F("rev"), 10, 64)
		fact, _ := strconv.ParseInt(c.F("fact"), 10, 64)
		err := s.do(c, c.ID("id"), func(x *act) error {
			return x.mark(cr, cd, Row{"value": c.F("value"), "unit": c.F("unit"), "why": c.F("why"), "fact_id": fact}, rev)
		})
		if err != nil {
			g, e := studyOf(a.DB, c, c.ID("id"))
			if _, isUser := err.(platform.UserError); !isUser || e != nil {
				return err
			}
			return c.Fail(fmt.Sprintf("/app/studies/%d/cell?criterion=%d&candidate=%d", g.I("id"), cr, cd), err.Error())
		}
		return c.Go(fmt.Sprintf("/app/studies/%d", c.ID("id")), "The value is in the table.")
	})
	a.Member("GET /app/studies/{id}/settings", "viewer", func(c *ctx) error {
		g, err := studyOf(a.DB, c, c.ID("id"))
		if err != nil {
			return err
		}
		ps, err := a.DB.All("SELECT u.id,u.name,m.role,EXISTS(SELECT 1 FROM study_people p WHERE p.study_id=? AND p.user_id=u.id) AS inside FROM members m JOIN users u ON u.id=m.user_id WHERE m.workspace_id=? ORDER BY u.name", g.I("id"), c.WSID())
		if err != nil {
			return err
		}
		es, err := a.DB.All("SELECT * FROM events WHERE study_id=? ORDER BY id DESC LIMIT 200", g.I("id"))
		if err != nil {
			return err
		}
		return s.page(c, g, "settings", "study_settings", Row{"People": ps, "Events": es, "Names": s.names(c.WSID()), "Shared": g.S("share") != ""})
	})
	a.Member("POST /app/studies/{id}/settings", "editor", s.saveSettings)
	a.Member("POST /app/studies/{id}/close", "editor", func(c *ctx) error {
		err := s.do(c, c.ID("id"), func(x *act) error {
			if !leads(c, x.g) {
				return platform.ErrForbidden
			}
			if err := x.need(setup, open); err != nil {
				return err
			}
			why := clean(c.F("why"), 1000)
			if why == "" {
				return userErr("Say why the investigation ends without a decision.")
			}
			if err := x.withdraw("The investigation was ended before this request was sent."); err != nil {
				return err
			}
			if err := x.Run("UPDATE studies SET status=?,why=?,closed_at=? WHERE id=?", dropped, why, s.now(), x.g.I("id")); err != nil {
				return err
			}
			return x.log("ended it without a decision", why, "")
		})
		return s.after(c, err, "/app/studies/%d", c.ID("id"), "")
	})
	a.Member("POST /app/studies/{id}/reopen", "editor", func(c *ctx) error {
		err := s.do(c, c.ID("id"), func(x *act) error {
			if !leads(c, x.g) {
				return platform.ErrForbidden
			}
			return x.reopen(clean(c.F("why"), 1000))
		})
		return s.after(c, err, "/app/studies/%d", c.ID("id"), "It is open again. The old decision stands until a new one replaces it.")
	})
	a.Member("POST /app/studies/{id}/delete", "editor", func(c *ctx) error {
		g, err := studyOf(a.DB, c, c.ID("id"))
		if err != nil {
			return err
		}
		if !leads(c, g) {
			return platform.ErrForbidden
		}
		if c.F("title") != g.S("title") {
			return c.Fail(fmt.Sprintf("/app/studies/%d/settings", g.I("id")), "Type the title exactly to delete the investigation.")
		}
		if _, err := a.DB.Run("DELETE FROM studies WHERE id=?", g.I("id")); err != nil {
			return err
		}
		c.Audit("study.delete", fmt.Sprintf("investigation %d", g.I("id")))
		return c.Go("/app/studies", "The investigation is deleted.")
	})
	a.Member("GET /app/studies/{id}/table.csv", "viewer", s.tableCSV)
	a.Member("GET /app/studies/{id}/facts.csv", "viewer", s.factsCSV)
}

// after goes to a page of the investigation, with the message or with what went wrong.
func (s *service) after(c *ctx, err error, to string, id int64, msg string) error {
	if err != nil {
		if u, ok := err.(platform.UserError); ok && c.R.Referer() == "" {
			return c.Fail(fmt.Sprintf(to, id), string(u))
		}
		return err
	}
	return c.Go(fmt.Sprintf(to, id), msg)
}

func rulesOf(b *board) map[int64]string {
	out := map[int64]string{}
	for _, c := range b.Criteria {
		out[c.I("id")] = sayRule(c)
	}
	return out
}

// begin starts an investigation. get reads the fields title, question, background, dep, set and candidates.
func (s *service) begin(c *ctx, get func(string) string, private bool) (int64, error) {
	title, question := line(get("title"), 150), clean(get("question"), 1000)
	if title == "" || question == "" {
		return 0, userErr("The investigation needs a title and a question.")
	}
	id := int64(0)
	err := s.change(c.UID(), func(db store) (Row, error) {
		if lim, ok := s.a.PlanOf(c.WS).Limits["studies"]; ok && lim >= 0 && db.Int("SELECT COUNT(*) FROM studies WHERE workspace_id=? AND status IN ('setup','evidence')", c.WSID()) >= lim {
			return nil, userErr(fmt.Sprintf("Your plan includes %d open investigations. Finish one or upgrade.", lim))
		}
		var err error
		id, err = db.Insert("studies", Row{"workspace_id": c.WSID(), "user_id": c.UID(), "title": title, "question": question, "background": clean(get("background"), 5000), "dep": line(get("dep"), 200), "private": private, "created_at": s.now()})
		if err != nil {
			return nil, err
		}
		return db.One("SELECT * FROM studies WHERE id=?", id)
	}, func(x *act) error {
		if err := x.log("asked the question", "", ""); err != nil {
			return err
		}
		if n, _ := strconv.ParseInt(get("set"), 10, 64); n > 0 {
			t, err := x.One("SELECT * FROM criteria_sets WHERE id=? AND workspace_id=?", n, c.WSID())
			if err != nil {
				return err
			}
			if t == nil {
				return userErr("This set of criteria does not exist any more.")
			}
			cs, err := readSet(t.S("criteria"))
			if err != nil {
				return err
			}
			for _, k := range cs {
				if err := x.putCriterion(func(f string) string { return k.S(f) }); err != nil {
					return err
				}
			}
		}
		for _, l := range lines(get("candidates")) {
			name, about, _ := strings.Cut(l, ":")
			if _, err := x.addCandidate(name, "", about); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

const (
	mostCriteria   = 40
	mostCandidates = 30
)

// putCriterion adds or changes a criterion. get reads the fields of a form.
func (a *act) putCriterion(get func(string) string) error {
	if err := a.need(setup, open); err != nil {
		return err
	}
	w, err := strconv.ParseInt(strings.TrimSpace(get("weight")), 10, 64)
	r := Row{"title": line(get("title"), 120), "why": clean(get("why"), 1000), "must": get("must") == "1", "weight": w, "kind": get("kind"), "unit": line(get("unit"), 20), "zero": line(get("zero"), 40), "ten": line(get("ten"), 40), "op": get("op"), "bound": line(get("bound"), 40)}
	if r.S("title") == "" {
		return userErr("The criterion needs a name.")
	}
	if get("must") == "1" {
		r["must"], r["weight"], r["zero"], r["ten"] = 1, 0, "", ""
	} else {
		r["must"], r["op"], r["bound"] = 0, "", ""
		if err != nil {
			return userErr("A weight is a whole number from 0 to 100.")
		}
	}
	if r.S("kind") != weigh.Number {
		r["zero"], r["ten"], r["unit"] = "", "", ""
	}
	if r.S("kind") == weigh.YesNo {
		r["op"], r["bound"] = "", ""
	}
	if err := weigh.Check(criterionOf(r)); err != nil {
		return userErr(capital(err.Error()) + ".")
	}
	id, _ := strconv.ParseInt(get("id"), 10, 64)
	if a.Int("SELECT COUNT(*) FROM criteria WHERE study_id=? AND gone=0 AND title=? AND id<>?", a.g.I("id"), r.S("title"), id) > 0 {
		return userErr("There is a criterion with this name already.")
	}
	reason := line(get("reason"), 500)
	if id == 0 {
		if a.Int("SELECT COUNT(*) FROM criteria WHERE study_id=? AND gone=0", a.g.I("id")) >= mostCriteria {
			return userErr(fmt.Sprintf("More than %d criteria do not help anybody decide.", mostCriteria))
		}
		return a.shift("added “"+r.S("title")+"” ("+sayWeight(r)+")", reason, func() error {
			r["study_id"], r["created_at"], r["late"] = a.g.I("id"), a.s.now(), a.g.S("status") != setup
			_, err := a.Insert("criteria", r)
			return err
		})
	}
	old, err := a.part("criteria", id)
	if err != nil {
		return err
	}
	if rev, _ := strconv.ParseInt(get("rev"), 10, 64); old.B("gone") || rev != old.I("rev") {
		return userErr("Somebody else changed this criterion in the meantime. Look at it again.")
	}
	diff := []string{}
	for _, k := range []string{"title", "why", "kind", "unit", "zero", "ten", "op", "bound"} {
		if old.S(k) != r.S(k) {
			diff = append(diff, fmt.Sprintf("%s “%s” became “%s”", map[string]string{"title": "name", "why": "reason", "kind": "way of judging", "unit": "unit", "zero": "value for 0 points", "ten": "value for 10 points", "op": "direction", "bound": "limit"}[k], short(old.S(k)), short(r.S(k))))
		}
	}
	if x, y := sayWeight(old), sayWeight(r); x != y {
		diff = append(diff, x+" became "+y)
	}
	if len(diff) == 0 {
		return nil
	}
	return a.shift("changed “"+old.S("title")+"”: "+strings.Join(diff, ", "), reason, func() error {
		if old.S("kind") != r.S("kind") {
			// a value of another kind means nothing any more
			if err := a.Run("DELETE FROM marks WHERE criterion_id=?", id); err != nil {
				return err
			}
		}
		return a.Run("UPDATE criteria SET title=?,why=?,must=?,weight=?,kind=?,unit=?,zero=?,ten=?,op=?,bound=?,rev=rev+1 WHERE id=?", r["title"], r["why"], r["must"], r["weight"], r["kind"], r["unit"], r["zero"], r["ten"], r["op"], r["bound"], id)
	})
}

func sayWeight(r Row) string {
	if r.B("must") {
		return "must"
	}
	return "weight " + r.S("weight")
}

// shift changes the criteria. Once they are fixed it demands a reason and writes down what was known at that moment
// and how the order moved.
func (a *act) shift(text, reason string, fn func() error) error {
	if a.g.S("status") == setup {
		if err := fn(); err != nil {
			return err
		}
		return a.log(text, "", "")
	}
	if err := a.need(open); err != nil {
		return err
	}
	if reason == "" {
		return userErr("The criteria are fixed. A change needs a reason, and everybody will see it.")
	}
	before, err := a.s.board(a, a.g, a.today())
	if err != nil {
		return err
	}
	if err := fn(); err != nil {
		return err
	}
	now, err := a.s.board(a, a.g, a.today())
	if err != nil {
		return err
	}
	if _, err := a.Insert("shifts", Row{"study_id": a.g.I("id"), "user_id": a.uid, "text": text, "reason": reason, "facts": len(before.Facts), "cells": len(before.Marks), "was": before.T.Why, "now": now.T.Why, "created_at": a.s.now()}); err != nil {
		return err
	}
	a.notify(a.g.I("user_id"), "The criteria of “"+short(a.g.S("title"))+"” were changed after they were fixed.", fmt.Sprintf("/app/studies/%d/criteria", a.g.I("id")))
	return a.log("changed the criteria: "+text, reason, "")
}

func (a *act) fix() error {
	if a.g.S("status") != setup {
		return a.need(setup)
	}
	cs, err := a.All("SELECT * FROM criteria WHERE study_id=? AND gone=0", a.g.I("id"))
	if err != nil {
		return err
	}
	if len(cs) == 0 {
		return userErr("Write down at least one criterion first.")
	}
	if err := a.Run("UPDATE studies SET status=?,fixed_at=? WHERE id=?", open, a.s.now(), a.g.I("id")); err != nil {
		return err
	}
	a.g["status"] = open
	list := []string{}
	for _, c := range cs {
		list = append(list, c.S("title")+" ("+sayWeight(c)+")")
	}
	return a.log("fixed the criteria", strings.Join(list, ", "), "")
}

func (a *act) addCandidate(name, version, about string) (int64, error) {
	if err := a.need(setup, open); err != nil {
		return 0, err
	}
	if name = line(name, 100); name == "" {
		return 0, userErr("The candidate needs a name.")
	}
	if a.Int("SELECT COUNT(*) FROM candidates WHERE study_id=? AND name=?", a.g.I("id"), name) > 0 {
		return 0, userErr("There is a candidate with this name already.")
	}
	if a.Int("SELECT COUNT(*) FROM candidates WHERE study_id=?", a.g.I("id")) >= mostCandidates {
		return 0, userErr(fmt.Sprintf("An investigation holds up to %d candidates.", mostCandidates))
	}
	id, err := a.Insert("candidates", Row{"study_id": a.g.I("id"), "name": name, "version": line(version, 60), "about": clean(about, 1000), "created_at": a.s.now()})
	if err != nil {
		return 0, err
	}
	return id, a.log("added the candidate "+name, "", "")
}

// mark writes a value into the table. rev is the number the person saw, so that two people cannot overwrite each other
// without noticing; -1 skips the comparison.
func (a *act) mark(criterion, candidate int64, r Row, rev int64) error {
	if err := a.need(open); err != nil {
		return err
	}
	c, err := a.part("criteria", criterion)
	if err != nil {
		return err
	}
	d, err := a.part("candidates", candidate)
	if err != nil {
		return err
	}
	if c.B("gone") || d.S("out") != "" {
		return userErr("This row or column is not part of the table any more.")
	}
	old, err := a.One("SELECT * FROM marks WHERE criterion_id=? AND candidate_id=?", criterion, candidate)
	if err != nil {
		return err
	}
	if rev >= 0 && rev != old.I("rev") {
		who := a.s.names(a.g.I("workspace_id"))[old.I("user_id")]
		if old == nil {
			return userErr("Somebody emptied this cell in the meantime. Look at it again before you write.")
		}
		return userErr(fmt.Sprintf("%s wrote %s here in the meantime. Look at it again before you write.", who, sayValue(c, old.S("value"), old.S("unit"))))
	}
	value, unit, why := line(r.S("value"), 40), line(r.S("unit"), 20), clean(r.S("why"), 1000)
	cell, was := cellKey(criterion, candidate), sayValue(c, old.S("value"), old.S("unit"))
	if value == "" {
		if old == nil {
			return userErr("Enter a value.")
		}
		if err := a.Run("DELETE FROM marks WHERE criterion_id=? AND candidate_id=?", criterion, candidate); err != nil {
			return err
		}
		return a.log(fmt.Sprintf("emptied %s for %s", c.S("title"), d.S("name")), "It was "+was+". "+why, cell)
	}
	if c.S("kind") != weigh.Number {
		unit = ""
	}
	if c.S("kind") == weigh.YesNo && value != "0" && value != "1" {
		return userErr("Answer with yes or no.")
	}
	if m := weigh.Judge(criterionOf(c), weigh.Cell{Value: value, Unit: unit}); m.Wrong != "" {
		return userErr("This value does not fit: " + m.Wrong + ".")
	}
	if n := r.I("fact_id"); n > 0 {
		f, err := a.part("facts", n)
		if err != nil {
			return err
		}
		if f.I("candidate_id") != candidate {
			return userErr("This fact is about another candidate.")
		}
	} else if why == "" {
		return userErr("Say what the value rests on, or choose a fact.")
	}
	// every change of a cell writes a line of the history, so this number never comes twice, also after a cell was emptied
	rev = a.Int("SELECT COALESCE(MAX(id),0)+1 FROM events")
	if err := a.Run("INSERT INTO marks(criterion_id,candidate_id,value,unit,why,fact_id,trial_id,user_id,rev,created_at) VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT(criterion_id,candidate_id) DO UPDATE SET value=excluded.value,unit=excluded.unit,why=excluded.why,fact_id=excluded.fact_id,trial_id=excluded.trial_id,user_id=excluded.user_id,rev=excluded.rev,created_at=excluded.created_at", criterion, candidate, value, unit, why, r.I("fact_id"), r.I("trial_id"), a.uid, rev, a.s.now()); err != nil {
		return err
	}
	say := "Now " + sayValue(c, value, unit) + "."
	if was != "" {
		say = "It was " + was + ". " + say
	}
	return a.log(fmt.Sprintf("set %s for %s", c.S("title"), d.S("name")), strings.TrimSpace(say+" "+why), cell)
}

func (s *service) cellPage(c *ctx) error {
	g, err := studyOf(s.a.DB, c, c.ID("id"))
	if err != nil {
		return err
	}
	b, err := s.board(s.a.DB, g, s.today(s.a.DB, c.UID()))
	if err != nil {
		return err
	}
	cr, _ := strconv.ParseInt(c.F("criterion"), 10, 64)
	cd, _ := strconv.ParseInt(c.F("candidate"), 10, 64)
	k, d := b.crit[cr], Row(nil)
	for _, x := range b.Candidates {
		if x.I("id") == cd {
			d = x
		}
	}
	if k == nil || d == nil {
		return platform.ErrNotFound
	}
	facts := []Row{}
	for _, f := range b.Facts {
		if f.I("candidate_id") == cd && (f.I("criterion_id") == cr || f.I("criterion_id") == 0) {
			facts = append(facts, f)
		}
	}
	es, err := s.a.DB.All("SELECT * FROM events WHERE study_id=? AND cell=? ORDER BY id DESC LIMIT 50", g.I("id"), cellKey(cr, cd))
	if err != nil {
		return err
	}
	m := b.Marks[cellKey(cr, cd)]
	if m == nil {
		m = Row{"unit": k.S("unit"), "rev": 0}
	}
	return s.page(c, g, "table", "cell", Row{"K": k, "D": d, "M": m, "Has": m["value"] != nil, "Say": sayValue(k, m.S("value"), m.S("unit")), "Facts": facts, "Events": es, "Names": s.names(c.WSID()), "Rule": sayRule(k)})
}

func (s *service) saveSettings(c *ctx) error {
	_ = c.F("title")
	people := c.R.Form["people"]
	err := s.do(c, c.ID("id"), func(x *act) error {
		if !leads(c, x.g) {
			return platform.ErrForbidden
		}
		title, q := line(c.F("title"), 150), clean(c.F("question"), 1000)
		if title == "" || q == "" {
			return userErr("The investigation needs a title and a question.")
		}
		if q != x.g.S("question") && x.g.S("status") != setup {
			if err := x.log("changed the question", "It was: "+x.g.S("question"), ""); err != nil {
				return err
			}
		}
		if err := x.Run("UPDATE studies SET title=?,question=?,background=? WHERE id=?", title, q, clean(c.F("background"), 5000), x.g.I("id")); err != nil {
			return err
		}
		if x.g.I("user_id") != c.UID() {
			return nil // only the lead decides who sees it
		}
		private := c.F("private") == "1"
		if private != x.g.B("private") {
			say := "opened it to the workspace"
			if private {
				say = "closed it to others"
				if x.g.S("share") != "" {
					say += " and ended the shared link"
				}
				if err := x.Run("UPDATE studies SET share='',share_key='' WHERE id=?", x.g.I("id")); err != nil {
					return err
				}
			}
			if err := x.log(say, "", ""); err != nil {
				return err
			}
		}
		if err := x.Run("UPDATE studies SET private=? WHERE id=?", private, x.g.I("id")); err != nil {
			return err
		}
		if err := x.Run("DELETE FROM study_people WHERE study_id=?", x.g.I("id")); err != nil {
			return err
		}
		for _, p := range people {
			n, _ := strconv.ParseInt(p, 10, 64)
			if err := x.Run("INSERT OR IGNORE INTO study_people(study_id,user_id) SELECT ?,user_id FROM members WHERE workspace_id=? AND user_id=? AND user_id<>?", x.g.I("id"), c.WSID(), n, c.UID()); err != nil {
				return err
			}
		}
		return nil
	})
	return s.after(c, err, "/app/studies/%d/settings", c.ID("id"), "Saved.")
}

func attach(c *ctx, name, kind string) {
	c.W.Header().Set("Content-Type", kind+"; charset=utf-8")
	c.W.Header().Set("X-Content-Type-Options", "nosniff")
	c.W.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
}

func writeCSV(c *ctx, name string, rows [][]string) error {
	attach(c, name, "text/csv")
	if _, err := c.W.Write([]byte("\uFEFF")); err != nil {
		return nil
	}
	w := csv.NewWriter(c.W)
	for _, r := range rows {
		for i := range r {
			r[i] = safeCell(r[i])
		}
		_ = w.Write(r)
	}
	w.Flush()
	return nil
}

func (s *service) tableCSV(c *ctx) error {
	g, err := studyOf(s.a.DB, c, c.ID("id"))
	if err != nil {
		return err
	}
	b, err := s.board(s.a.DB, g, s.today(s.a.DB, c.UID()))
	if err != nil {
		return err
	}
	head, rule := []string{"Candidate", "Place", "Points from", "Points to", "Musts not met"}, []string{"", "", "", "", ""}
	for _, k := range b.Criteria {
		head, rule = append(head, k.S("title"), "Points"), append(rule, sayWeight(k), "")
	}
	rows := [][]string{head, rule}
	all := b.rows()
	for i, l := range b.T.Lines {
		place := ""
		if l.Place > 0 {
			place = strconv.Itoa(l.Place)
		}
		r := []string{l.Name, place, weigh.Dec(l.Low, 4), weigh.Dec(l.High, 4), strings.Join(l.Failed, ", ")}
		for _, x := range all[i]["cells"].([]Row) {
			r = append(r, x.S("value"), x.S("points"))
		}
		rows = append(rows, r)
	}
	return writeCSV(c, "table.csv", rows)
}

func (s *service) factsCSV(c *ctx) error {
	g, err := studyOf(s.a.DB, c, c.ID("id"))
	if err != nil {
		return err
	}
	b, err := s.board(s.a.DB, g, s.today(s.a.DB, c.UID()))
	if err != nil {
		return err
	}
	rows := [][]string{{"Number", "Candidate", "Criterion", "Fact", "Quotation", "Value", "Unit", "Version", "Date", "Valid until", "State", "Source", "Address", "Read on"}}
	for _, f := range b.Facts {
		rows = append(rows, []string{f.S("id"), f.S("candidate"), f.S("criterion"), f.S("text"), f.S("quote"), f.S("value"), f.S("unit"), f.S("version"), f.S("dated"), f.S("until"), f.S("shows"), f.S("source"), f.S("address"), stampDay(f.I("read_at"))})
	}
	return writeCSV(c, "facts.csv", rows)
}

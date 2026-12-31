package app

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/imranbru99/devika-alternative-source-code/internal/platform"
)

// Snapshot is the table as it was when the decision was made. Later changes do not reach it.
type Snapshot struct {
	Question string
	Why      string
	Criteria []SnapCriterion
	Rows     []SnapRow
	Out      []Rejected
	Senses   []string
	Turns    []string
	Shifts   int64
	Doubts   int
}

// SnapCriterion is a column of the table.
type SnapCriterion struct {
	Title, Rule, Weight string
	Late                bool
}

// SnapRow is a line of the table.
type SnapRow struct {
	Name, Version, Total, Failed, Open string
	Place                              int64
	Tied                               bool
	Cells                              []SnapCell
}

// SnapCell is a value with its points.
type SnapCell struct{ Value, Points string }

// Rejected is an alternative and the reason against it.
type Rejected struct{ Name, Why string }

func snapshot(b *board, shifts int64) Snapshot {
	s := Snapshot{Question: b.G.S("question"), Why: b.T.Why, Turns: b.turns(), Shifts: shifts}
	for _, c := range b.Criteria {
		s.Criteria = append(s.Criteria, SnapCriterion{c.S("title"), sayRule(c), sayWeight(c), c.B("late")})
	}
	ver := map[int64]string{}
	for _, d := range b.Candidates {
		ver[d.I("id")] = d.S("version")
		if d.S("out") != "" {
			s.Out = append(s.Out, Rejected{d.S("name"), d.S("out")})
		}
	}
	for _, r := range b.rows() {
		x := SnapRow{Name: r.S("name"), Version: ver[r.I("id")], Total: r.S("total"), Failed: r.S("failed"), Open: r.S("open"), Place: int64(r["place"].(int)), Tied: r["tied"].(bool)}
		for _, c := range r["cells"].([]Row) {
			v := c.S("value")
			if v == "" {
				v = "not known"
			}
			x.Cells = append(x.Cells, SnapCell{v, c.S("points")})
		}
		s.Rows = append(s.Rows, x)
	}
	for _, r := range b.senses() {
		s.Senses = append(s.Senses, r.S("title")+" (now "+r.S("now")+" %): "+r.S("say"))
	}
	for _, f := range b.Facts {
		if f.S("shows") != "stands" {
			s.Doubts++
		}
	}
	return s
}

func (a *act) decide(get func(string) string, facts []string) error {
	if err := a.need(open); err != nil {
		return err
	}
	b, err := a.s.board(a, a.g, a.today())
	if err != nil {
		return err
	}
	pick, err := strconv.ParseInt(get("candidate"), 10, 64)
	if err != nil {
		return userErr("Choose a candidate, or “none of them”.")
	}
	reasons, review := clean(get("reasons"), 10000), get("review_on")
	if reasons == "" {
		return userErr("A decision without reasons cannot be checked later. Write them down.")
	}
	if !validDay(review) || review <= a.today() {
		return userErr("Choose a day in the future on which the decision is looked at again.")
	}
	chosen, against := "None of the candidates", ""
	rejected := []Rejected{}
	found := pick == 0
	for _, l := range b.T.Lines {
		if l.ID == pick {
			found, chosen = true, l.Name
			if len(l.Failed) > 0 {
				against = l.Name + " does not meet: " + strings.Join(l.Failed, ", ") + "."
			} else if b.T.Leader != 0 && b.T.Leader != pick {
				against = "The table had " + b.name(b.T.Leader) + " first."
			}
			if len(l.Open) > 0 {
				against = strings.TrimSpace(against + " Not known yet: " + strings.Join(l.Open, ", ") + ".")
			}
			continue
		}
		why := clean(get(fmt.Sprintf("reject_%d", l.ID)), 1000)
		if why == "" {
			return userErr("Say why not " + l.Name + ". In a year nobody will remember.")
		}
		rejected = append(rejected, Rejected{l.Name, why})
	}
	if !found {
		return userErr("Choose a candidate that is still in.")
	}
	if against != "" && get("sure") != "1" {
		return userErr(against + " You can decide against the table. Tick the box to confirm, and the record will say so.")
	}
	snap := snapshot(b, a.Int("SELECT COUNT(*) FROM shifts WHERE study_id=?", a.g.I("id")))
	if err := a.Run("UPDATE decisions SET status='replaced' WHERE study_id=? AND status='standing'", a.g.I("id")); err != nil {
		return err
	}
	if err := a.Run("UPDATE alerts SET status='done',answer='A new decision replaced this one.',answered_at=? WHERE status='open' AND decision_id IN (SELECT id FROM decisions WHERE study_id=?)", a.s.now(), a.g.I("id")); err != nil {
		return err
	}
	id, err := a.Insert("decisions", Row{"study_id": a.g.I("id"), "user_id": a.uid, "candidate_id": pick, "chosen": chosen, "reasons": reasons, "consequences": clean(get("consequences"), 10000), "against": against, "rejected": asJSON(rejected), "snapshot": asJSON(snap), "review_on": review, "created_at": a.s.now()})
	if err != nil {
		return err
	}
	rely := map[int64]bool{}
	for _, m := range b.Marks {
		if f := b.ByFact[m.I("fact_id")]; f != nil && b.crit[m.I("criterion_id")] != nil {
			rely[f.I("id")] = true
		}
	}
	for _, x := range facts {
		if n, _ := strconv.ParseInt(x, 10, 64); b.ByFact[n] != nil {
			rely[n] = true
		}
	}
	for n := range rely {
		if err := a.Run("INSERT OR IGNORE INTO decision_facts(decision_id,fact_id) VALUES(?,?)", id, n); err != nil {
			return err
		}
	}
	if err := a.withdraw("The decision was made before this request was sent."); err != nil {
		return err
	}
	if err := a.Run("UPDATE studies SET status=?,closed_at=? WHERE id=?", decided, a.s.now(), a.g.I("id")); err != nil {
		return err
	}
	a.g["status"] = decided
	a.notify(a.g.I("user_id"), "“"+short(a.g.S("title"))+"” is decided: "+short(chosen), fmt.Sprintf("/app/decisions/%d", id))
	if err := a.log("decided: "+chosen, against, ""); err != nil {
		return err
	}
	return a.watch()
}

func (a *act) reopen(why string) error {
	if err := a.need(decided, dropped); err != nil {
		return userErr("This investigation is open.")
	}
	if why == "" {
		return userErr("Say why it is opened again.")
	}
	to := open
	if a.g.I("fixed_at") == 0 {
		to = setup
	}
	if err := a.Run("UPDATE studies SET status=?,why='',closed_at=0 WHERE id=?", to, a.g.I("id")); err != nil {
		return err
	}
	return a.log("opened it again", why, "")
}

// watch compares the standing decision with today and with its facts, and raises an alert for whatever no longer
// holds. The same matter is raised once.
func (a *act) watch() error {
	d, err := a.One("SELECT * FROM decisions WHERE study_id=? AND status='standing'", a.g.I("id"))
	if err != nil || d == nil {
		return err
	}
	b, err := a.s.board(a, a.g, a.today())
	if err != nil {
		return err
	}
	raise := func(kind string, fact int64, mark, text string) error {
		n, err := a.Changed("INSERT OR IGNORE INTO alerts(decision_id,kind,fact_id,mark,text,created_at) VALUES(?,?,?,?,?,?)", d.I("id"), kind, fact, mark, text, a.s.now())
		if err != nil || n == 0 {
			return err
		}
		title := "Look at “" + short(a.g.S("title")) + "” again: " + text
		href := fmt.Sprintf("/app/decisions/%d", d.I("id"))
		a.notify(d.I("user_id"), title, href)
		if a.g.I("user_id") != d.I("user_id") {
			a.notify(a.g.I("user_id"), title, href)
		}
		return nil
	}
	if d.S("review_on") <= a.today() {
		if err := raise("review", 0, d.S("review_on"), "The review date, "+sayDay(d.S("review_on"))+", has come."); err != nil {
			return err
		}
	}
	fs, err := a.All("SELECT fact_id FROM decision_facts WHERE decision_id=? ORDER BY fact_id", d.I("id"))
	if err != nil {
		return err
	}
	for _, x := range fs {
		f := b.ByFact[x.I("fact_id")]
		state := f.S("shows")
		if f == nil {
			continue
		}
		if state == "stands" {
			if err := a.Run("UPDATE alerts SET status='done',answer='The fact stands again.',answered_at=?1,mark=mark||' until '||?1 WHERE decision_id=?2 AND fact_id=?3 AND status='open'", a.s.now(), d.I("id"), f.I("id")); err != nil {
				return err
			}
			continue
		}
		mark := state + " " + f.S("state_at")
		if state == "expired" {
			mark = "expired " + f.S("until")
		} else if state == "contradicted" {
			mark = "contradicted " + f.S("shows_why")
		}
		if err := raise("fact", f.I("id"), mark, fmt.Sprintf("Fact %d, “%s”, %s.", f.I("id"), short(f.S("text")), map[string]string{"refuted": "was refuted", "gone": "is not in its source any more", "expired": "has run out", "contradicted": "is contradicted by another fact"}[state])); err != nil {
			return err
		}
	}
	return nil
}

// record collects everything that belongs to a decision, for the page, the file and the shared page.
func (s *service) record(d, g Row, today string) (Row, error) {
	b, err := s.board(s.a.DB, g, today)
	if err != nil {
		return nil, err
	}
	ids, err := s.a.DB.All("SELECT fact_id FROM decision_facts WHERE decision_id=? ORDER BY fact_id", d.I("id"))
	if err != nil {
		return nil, err
	}
	facts := []Row{}
	for _, x := range ids {
		if f := b.ByFact[x.I("fact_id")]; f != nil {
			facts = append(facts, f)
		}
	}
	rv, err := s.a.DB.All("SELECT * FROM reviews WHERE decision_id=? ORDER BY id", d.I("id"))
	if err != nil {
		return nil, err
	}
	ts, err := s.a.DB.All("SELECT * FROM trials WHERE study_id=? AND status='done' AND closed_at<=? ORDER BY id", g.I("id"), d.I("created_at"))
	if err != nil {
		return nil, err
	}
	sh, err := s.a.DB.All("SELECT * FROM shifts WHERE study_id=? AND created_at<=? ORDER BY id", g.I("id"), d.I("created_at"))
	if err != nil {
		return nil, err
	}
	snap := unjson[Snapshot](d.S("snapshot"))
	g = maps.Clone(g)
	g["question"] = snap.Question // the question that was answered, even if it reads differently today
	return Row{"Dec": d, "Study": g, "Snap": snap, "Rejected": unjson[[]Rejected](d.S("rejected")), "Facts": facts, "Reviews": rv, "Trials": ts, "Shifts": sh, "ReviewSay": sayDay(d.S("review_on"))}, nil
}

// md takes the meaning out of characters that Markdown would act on.
func md(t string) string {
	var b strings.Builder
	for i, l := range strings.Split(t, "\n") {
		if i > 0 {
			b.WriteString("  \n")
		}
		l = strings.TrimSpace(l)
		for j, r := range l {
			if strings.ContainsRune("\\`*_{}[]<>#|~!&", r) || j == 0 && strings.ContainsRune("-+=>", r) {
				b.WriteByte('\\')
			}
			b.WriteRune(r)
			if r == '.' || r == ')' {
				if n := strings.TrimLeftFunc(l[:j], unicode.IsDigit); n == "" && j > 0 {
					s := b.String()
					b.Reset()
					b.WriteString(s[:len(s)-1] + "\\" + string(r))
				}
			}
		}
	}
	return b.String()
}

func markdown(r Row, names map[int64]string) string {
	d, g := r["Dec"].(Row), r["Study"].(Row)
	snap := r["Snap"].(Snapshot)
	var b strings.Builder
	p := func(f string, args ...any) { fmt.Fprintf(&b, f+"\n", args...) }
	head := func(t string) { p("\n## %s\n", t) }
	p("# %s\n", md(g.S("title")))
	p("- Decision: **%s**", md(d.S("chosen")))
	p("- Date: %s", stampDay(d.I("created_at")))
	p("- State: %s", d.S("status"))
	p("- Review on: %s", sayDay(d.S("review_on")))
	if n := names[d.I("user_id")]; n != "" {
		p("- Decided by: %s", md(n))
	}
	head("Question")
	p("%s", md(g.S("question")))
	head("Reasons")
	p("%s", md(d.S("reasons")))
	if d.S("against") != "" {
		p("\n**Decided against the table.** %s", md(d.S("against")))
	}
	if d.S("consequences") != "" {
		head("Consequences")
		p("%s", md(d.S("consequences")))
	}
	if rs := append(slices.Clone(r["Rejected"].([]Rejected)), snap.Out...); len(rs) > 0 {
		head("Rejected alternatives")
		for _, x := range rs {
			p("- **%s**: %s", md(x.Name), md(x.Why))
		}
	}
	head("Criteria")
	for _, c := range snap.Criteria {
		late := ""
		if c.Late {
			late = " Added after the criteria were fixed."
		}
		p("- **%s** (%s): %s.%s", md(c.Title), c.Weight, md(c.Rule), late)
	}
	head("The table on that day")
	row, bar := "| Candidate | Points |", "| --- | --- |"
	for _, c := range snap.Criteria {
		row, bar = row+" "+md(c.Title)+" |", bar+" --- |"
	}
	p("%s\n%s", row, bar)
	for _, x := range snap.Rows {
		t := x.Total
		if x.Failed != "" {
			t = "out: " + md(x.Failed)
		}
		row = "| " + md(strings.TrimSpace(x.Name+" "+x.Version)) + " | " + t + " |"
		for _, c := range x.Cells {
			v := md(c.Value)
			if c.Points != "" {
				v += " (" + c.Points + " points)"
			}
			row += " " + v + " |"
		}
		p("%s", row)
	}
	p("\n%s", md(snap.Why))
	for _, x := range snap.Senses {
		p("\n- %s", md(x))
	}
	if sh := r["Shifts"].([]Row); len(sh) > 0 {
		head("Changes after the criteria were fixed")
		for _, x := range sh {
			p("- %s: %s. Reason: %s. Known at that time: %s and %s. Before: %s After: %s", stampDay(x.I("created_at")), md(x.S("text")), md(x.S("reason")), plural(x.I("facts"), "fact"), plural(x.I("cells"), "value"), md(x.S("was")), md(x.S("now")))
		}
	}
	if ts := r["Trials"].([]Row); len(ts) > 0 {
		head("Trials")
		for _, t := range ts {
			p("- **%s**. Expected: %s Outcome: %s. %s", md(t.S("title")), md(t.S("hypothesis")), map[string]string{"held": "as expected", "failed": "not as expected", "unclear": "not clear"}[t.S("verdict")], md(t.S("conclusion")))
		}
	}
	if fs := r["Facts"].([]Row); len(fs) > 0 {
		head("Facts it rests on")
		for _, f := range fs {
			p("- %s: %s", md(f.S("candidate")), md(f.S("text")))
			p("  > %s\n", strings.ReplaceAll(md(f.S("quote")), "\n", "\n  > "))
			src := md(f.S("source"))
			if f.S("address") != "" {
				src += ", " + md(f.S("address"))
			}
			p("  Source: %s, read on %s.", src, stampDay(f.I("read_at")))
			if f.S("version") != "" {
				p("  Version: %s.", md(f.S("version")))
			}
			if f.S("shows") != "stands" {
				p("  **%s.** %s", capital(f.S("shows")), md(f.S("shows_why")))
			}
		}
	}
	if rv := r["Reviews"].([]Row); len(rv) > 0 {
		head("Reviews")
		for _, x := range rv {
			p("- %s: %s Next review on %s.", stampDay(x.I("created_at")), md(x.S("note")), sayDay(x.S("next_on")))
		}
	}
	return b.String()
}

// hasAll reports whether every word of the question occurs in the text.
func hasAll(text, q string) bool {
	text = strings.ToLower(text)
	for _, w := range strings.Fields(strings.ToLower(q)) {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// findDecisions searches the decisions this person may see. Standing ones come first.
func (s *service) findDecisions(c *ctx, q string) ([]Row, error) {
	ds, err := s.a.DB.All("SELECT d.*,g.title,g.question,g.dep,g.private,(SELECT COUNT(*) FROM alerts x WHERE x.decision_id=d.id AND x.status='open') AS alerts,(SELECT group_concat(k.name,' ') FROM candidates k WHERE k.study_id=g.id) AS cands FROM decisions d JOIN studies g ON g.id=d.study_id WHERE g.workspace_id=? AND "+seen+" ORDER BY d.status='standing' DESC,d.id DESC LIMIT 5000", append([]any{c.WSID()}, seenArgs(c)...)...)
	if err != nil {
		return nil, err
	}
	out := []Row{}
	for _, d := range ds {
		if q == "" || hasAll(strings.Join([]string{d.S("title"), d.S("question"), d.S("dep"), d.S("chosen"), d.S("reasons"), d.S("consequences"), d.S("cands"), d.S("rejected")}, "\n"), q) {
			d["review_say"] = sayDay(d.S("review_on"))
			if out = append(out, d); len(out) == 200 {
				break
			}
		}
	}
	return out, nil
}

func (s *service) decisionOf(c *ctx, id int64) (Row, Row, error) { return s.child(c, "decisions", id) }

func (s *service) decisionRoutes() {
	a := s.a
	a.Member("GET /app/decisions", "viewer", func(c *ctx) error {
		q := line(c.F("q"), 200)
		ds, err := s.findDecisions(c, q)
		if err != nil {
			return err
		}
		return c.Render("decisions", Row{"Title": "Decisions", "Decisions": ds, "Q": q, "Names": s.names(c.WSID())})
	})
	a.Member("GET /app/studies/{id}/decide", "editor", func(c *ctx) error {
		g, err := studyOf(a.DB, c, c.ID("id"))
		if err != nil {
			return err
		}
		b, err := s.board(a.DB, g, s.today(a.DB, c.UID()))
		if err != nil {
			return err
		}
		if g.S("status") != open {
			return c.Go(fmt.Sprintf("/app/studies/%d", g.I("id")), "")
		}
		return s.decideForm(c, g, b, c.F, nil, "")
	})
	a.Member("POST /app/studies/{id}/decide", "editor", func(c *ctx) error {
		_ = c.F("reasons")
		facts := c.R.Form["facts"]
		err := s.do(c, c.ID("id"), func(x *act) error {
			if !leads(c, x.g) {
				return platform.ErrForbidden
			}
			return x.decide(c.F, facts)
		})
		if _, isUser := err.(platform.UserError); isUser {
			g, e := studyOf(a.DB, c, c.ID("id"))
			if e != nil || g.S("status") != open {
				return err
			}
			b, e := s.board(a.DB, g, s.today(a.DB, c.UID()))
			if e != nil {
				return e
			}
			return s.decideForm(c, g, b, c.F, facts, err.Error())
		}
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/decisions/%d", a.DB.Int("SELECT id FROM decisions WHERE study_id=? AND status='standing'", c.ID("id"))), "The decision is recorded.")
	})
	a.Member("GET /app/decisions/{id}", "viewer", func(c *ctx) error {
		d, g, err := s.decisionOf(c, c.ID("id"))
		if err != nil {
			return err
		}
		r, err := s.record(d, g, s.today(a.DB, c.UID()))
		if err != nil {
			return err
		}
		if r["Alerts"], err = a.DB.All("SELECT * FROM alerts WHERE decision_id=? ORDER BY status='open' DESC,id DESC", d.I("id")); err != nil {
			return err
		}
		if g.S("share_key") != "" && leads(c, g) {
			r["Link"] = a.Cfg.BaseURL + "/r/" + a.Open(g.S("share_key"))
		}
		r["Names"] = s.names(c.WSID())
		return s.page(c, g, "decision", "decision", r)
	})
	a.Member("GET /app/decisions/{id}/record.md", "viewer", func(c *ctx) error {
		d, g, err := s.decisionOf(c, c.ID("id"))
		if err != nil {
			return err
		}
		r, err := s.record(d, g, s.today(a.DB, c.UID()))
		if err != nil {
			return err
		}
		attach(c, "decision-"+d.S("id")+".md", "text/markdown")
		_, _ = c.W.Write([]byte(markdown(r, s.names(c.WSID()))))
		return nil
	})
	a.Member("POST /app/decisions/{id}/review", "editor", func(c *ctx) error {
		_, g, err := s.decisionOf(c, c.ID("id"))
		if err != nil {
			return err
		}
		err = s.do(c, g.I("id"), func(x *act) error {
			if !leads(c, x.g) {
				return platform.ErrForbidden
			}
			d, err := x.part("decisions", c.ID("id"))
			if err != nil {
				return err
			}
			if d.S("status") != "standing" {
				return userErr("A newer decision has replaced this one.")
			}
			note, next := clean(c.F("note"), 2000), c.F("next_on")
			if note == "" {
				return userErr("Write down what you looked at and why the decision still holds.")
			}
			if !validDay(next) || next <= x.today() {
				return userErr("Choose the next review day. It has to be in the future.")
			}
			if _, err := x.Insert("reviews", Row{"decision_id": d.I("id"), "user_id": x.uid, "note": note, "next_on": next, "created_at": s.now()}); err != nil {
				return err
			}
			if err := x.Run("UPDATE decisions SET review_on=? WHERE id=?", next, d.I("id")); err != nil {
				return err
			}
			if err := x.Run("UPDATE alerts SET status='done',answer=?,user_id=?,answered_at=? WHERE decision_id=? AND status='open'", note, x.uid, s.now(), d.I("id")); err != nil {
				return err
			}
			return x.log("reviewed the decision, it still holds", note, "")
		})
		return s.after(c, err, "/app/decisions/%d", c.ID("id"), "The review is recorded.")
	})
	a.Member("POST /app/studies/{id}/share", "editor", func(c *ctx) error {
		err := s.do(c, c.ID("id"), func(x *act) error {
			if !leads(c, x.g) {
				return platform.ErrForbidden
			}
			if c.F("do") == "stop" {
				if err := x.Run("UPDATE studies SET share='',share_key='' WHERE id=?", x.g.I("id")); err != nil {
					return err
				}
				return x.log("ended the shared link", "", "")
			}
			if x.Int("SELECT COUNT(*) FROM decisions WHERE study_id=? AND status='standing'", x.g.I("id")) == 0 {
				return userErr("There is no decision to share yet.")
			}
			if x.g.B("private") && x.g.I("user_id") != c.UID() {
				return platform.ErrForbidden
			}
			if x.g.B("private") && c.F("sure") != "1" {
				return userErr("This investigation is closed to others. Tick the box if everybody with the link may read the record.")
			}
			t := platform.Token(20)
			if err := x.Run("UPDATE studies SET share=?,share_key=? WHERE id=?", platform.Hash(t), a.Seal(t), x.g.I("id")); err != nil {
				return err
			}
			return x.log("shared the record by link", "", "")
		})
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/decisions/%d", a.DB.Int("SELECT id FROM decisions WHERE study_id=? AND status='standing'", c.ID("id"))), "")
	})
	a.Public("GET /r/{token}", func(c *ctx) error {
		c.W.Header().Set("X-Robots-Tag", "noindex")
		c.W.Header().Set("Referrer-Policy", "no-referrer")
		c.W.Header().Set("Cache-Control", "no-store")
		g, err := a.DB.One("SELECT g.* FROM studies g JOIN workspaces w ON w.id=g.workspace_id WHERE g.share=? AND g.share<>'' AND w.status='active'", platform.Hash(c.R.PathValue("token")))
		if err != nil {
			return err
		}
		d, err := a.DB.One("SELECT * FROM decisions WHERE study_id=? AND status='standing'", g.I("id"))
		if err != nil {
			return err
		}
		if g == nil || d == nil {
			return platform.ErrNotFound
		}
		r, err := s.record(d, g, s.today(a.DB, g.I("user_id")))
		if err != nil {
			return err
		}
		r["Title"] = g.S("title")
		return c.Render("shared_record", r)
	})
}

func (s *service) decideForm(c *ctx, g Row, b *board, get func(string) string, facts []string, wrong string) error {
	f := Row{}
	for _, k := range []string{"candidate", "reasons", "consequences", "review_on"} {
		f[k] = get(k)
	}
	if f.S("review_on") == "" {
		f["review_on"] = addDays(s.today(s.a.DB, c.UID()), 365)
	}
	rej := map[int64]string{}
	for _, l := range b.T.Lines {
		rej[l.ID] = get(fmt.Sprintf("reject_%d", l.ID))
	}
	props, err := s.props(g, "record")
	if err != nil {
		return err
	}
	if n, _ := strconv.ParseInt(c.R.URL.Query().Get("draft"), 10, 64); n > 0 && wrong == "" {
		for _, p := range props {
			if p.I("id") != n {
				continue
			}
			d := p["Body"].(map[string]any)
			f["reasons"], f["consequences"] = text(d["reasons"], 10000), text(d["consequences"], 10000)
			for _, x := range many(d["rejected"]) {
				m, _ := x.(map[string]any)
				for _, l := range b.T.Lines {
					if l.Name == text(m["candidate"], 100) {
						rej[l.ID] = text(m["reason"], 1000)
					}
				}
			}
		}
	}
	used := map[int64]bool{}
	for _, m := range b.Marks {
		used[m.I("fact_id")] = true
	}
	for _, x := range b.Facts {
		x["used"], x["ticked"] = used[x.I("id")], slices.Contains(facts, x.S("id"))
	}
	return s.page(c, g, "decision", "decide", Row{"Bd": b, "Rows": b.rows(), "Why": b.T.Why, "Senses": b.senses(), "Form": f, "Rej": rej, "Facts": b.Facts, "Wrong": wrong, "Props": props, "Jobs": s.jobsOf(g, "record")})
}

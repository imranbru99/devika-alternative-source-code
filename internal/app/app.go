// Package app contains the product modules.
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/imranbru99/devika-alternative-source-code/internal/agent"
	"github.com/imranbru99/devika-alternative-source-code/internal/platform"
)

type (
	// Row is a database record.
	Row = platform.Row
	ctx = platform.Ctx
)

func userErr(s string) error { return platform.UserError(s) }

const schema = `
CREATE TABLE IF NOT EXISTS lists(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, name TEXT NOT NULL, kind TEXT NOT NULL, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_lists ON lists(workspace_id);
CREATE TABLE IF NOT EXISTS deps(id INTEGER PRIMARY KEY AUTOINCREMENT, list_id INTEGER NOT NULL REFERENCES lists(id) ON DELETE CASCADE, name TEXT NOT NULL, wants TEXT NOT NULL, dev INTEGER NOT NULL DEFAULT 0, UNIQUE(list_id,name));
CREATE TABLE IF NOT EXISTS list_changes(id INTEGER PRIMARY KEY AUTOINCREMENT, list_id INTEGER NOT NULL REFERENCES lists(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, name TEXT NOT NULL, old TEXT NOT NULL, new TEXT NOT NULL, step TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_list_changes ON list_changes(list_id,id);
CREATE TABLE IF NOT EXISTS studies(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, title TEXT NOT NULL, question TEXT NOT NULL, background TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'setup',
 private INTEGER NOT NULL DEFAULT 0, dep TEXT NOT NULL DEFAULT '', why TEXT NOT NULL DEFAULT '', share TEXT NOT NULL DEFAULT '', share_key TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, fixed_at INTEGER NOT NULL DEFAULT 0, touched_at INTEGER NOT NULL DEFAULT 0, closed_at INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS ix_studies ON studies(workspace_id,status);
CREATE INDEX IF NOT EXISTS ix_studies_share ON studies(share) WHERE share<>'';
CREATE TABLE IF NOT EXISTS study_people(study_id INTEGER NOT NULL REFERENCES studies(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, PRIMARY KEY(study_id,user_id));
CREATE TABLE IF NOT EXISTS criteria(id INTEGER PRIMARY KEY AUTOINCREMENT, study_id INTEGER NOT NULL REFERENCES studies(id) ON DELETE CASCADE, title TEXT NOT NULL, why TEXT NOT NULL DEFAULT '', must INTEGER NOT NULL DEFAULT 0, weight INTEGER NOT NULL DEFAULT 0, kind TEXT NOT NULL, unit TEXT NOT NULL DEFAULT '', zero TEXT NOT NULL DEFAULT '', ten TEXT NOT NULL DEFAULT '', op TEXT NOT NULL DEFAULT '', bound TEXT NOT NULL DEFAULT '', late INTEGER NOT NULL DEFAULT 0, gone INTEGER NOT NULL DEFAULT 0, rev INTEGER NOT NULL DEFAULT 1, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_criteria ON criteria(study_id);
CREATE TABLE IF NOT EXISTS shifts(id INTEGER PRIMARY KEY AUTOINCREMENT, study_id INTEGER NOT NULL REFERENCES studies(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, text TEXT NOT NULL, reason TEXT NOT NULL, facts INTEGER NOT NULL, cells INTEGER NOT NULL, was TEXT NOT NULL, now TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_shifts ON shifts(study_id);
CREATE TABLE IF NOT EXISTS candidates(id INTEGER PRIMARY KEY AUTOINCREMENT, study_id INTEGER NOT NULL REFERENCES studies(id) ON DELETE CASCADE, name TEXT NOT NULL, version TEXT NOT NULL DEFAULT '', about TEXT NOT NULL DEFAULT '', out TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_candidates ON candidates(study_id);
CREATE TABLE IF NOT EXISTS sources(id INTEGER PRIMARY KEY AUTOINCREMENT, study_id INTEGER NOT NULL REFERENCES studies(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, kind TEXT NOT NULL, title TEXT NOT NULL, address TEXT NOT NULL DEFAULT '', landed TEXT NOT NULL DEFAULT '', charset TEXT NOT NULL DEFAULT '', text TEXT NOT NULL, hash TEXT NOT NULL, cut INTEGER NOT NULL DEFAULT 0, dated TEXT NOT NULL DEFAULT '', version TEXT NOT NULL DEFAULT '', old_id INTEGER NOT NULL DEFAULT 0, next_id INTEGER NOT NULL DEFAULT 0, trouble TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, checked_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_sources ON sources(study_id);
CREATE TABLE IF NOT EXISTS facts(id INTEGER PRIMARY KEY AUTOINCREMENT, study_id INTEGER NOT NULL REFERENCES studies(id) ON DELETE CASCADE, source_id INTEGER NOT NULL REFERENCES sources(id) ON DELETE CASCADE, candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE CASCADE, criterion_id INTEGER NOT NULL DEFAULT 0, user_id INTEGER NOT NULL, by_model INTEGER NOT NULL DEFAULT 0, text TEXT NOT NULL, quote TEXT NOT NULL, at_from INTEGER NOT NULL, at_to INTEGER NOT NULL, value TEXT NOT NULL DEFAULT '', unit TEXT NOT NULL DEFAULT '', version TEXT NOT NULL DEFAULT '', dated TEXT NOT NULL DEFAULT '', until TEXT NOT NULL DEFAULT '', against INTEGER NOT NULL DEFAULT 0, state TEXT NOT NULL DEFAULT 'stands', state_why TEXT NOT NULL DEFAULT '', state_by INTEGER NOT NULL DEFAULT 0, state_at INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_facts ON facts(study_id);
CREATE INDEX IF NOT EXISTS ix_facts_source ON facts(source_id);
CREATE TABLE IF NOT EXISTS marks(criterion_id INTEGER NOT NULL REFERENCES criteria(id) ON DELETE CASCADE, candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE CASCADE, value TEXT NOT NULL, unit TEXT NOT NULL DEFAULT '', why TEXT NOT NULL, fact_id INTEGER NOT NULL DEFAULT 0, trial_id INTEGER NOT NULL DEFAULT 0, user_id INTEGER NOT NULL, rev INTEGER NOT NULL DEFAULT 1, created_at INTEGER NOT NULL, PRIMARY KEY(criterion_id,candidate_id));
CREATE TABLE IF NOT EXISTS trials(id INTEGER PRIMARY KEY AUTOINCREMENT, study_id INTEGER NOT NULL REFERENCES studies(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, title TEXT NOT NULL, hypothesis TEXT NOT NULL, steps TEXT NOT NULL, unit TEXT NOT NULL DEFAULT '', better TEXT NOT NULL DEFAULT 'low', bound TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'open', verdict TEXT NOT NULL DEFAULT '', conclusion TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, first_at INTEGER NOT NULL DEFAULT 0, closed_at INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS ix_trials ON trials(study_id);
CREATE TABLE IF NOT EXISTS readings(id INTEGER PRIMARY KEY AUTOINCREMENT, trial_id INTEGER NOT NULL REFERENCES trials(id) ON DELETE CASCADE, candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, value TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', way TEXT NOT NULL DEFAULT 'hand', left_out TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_readings ON readings(trial_id);
CREATE TABLE IF NOT EXISTS snippets(id INTEGER PRIMARY KEY AUTOINCREMENT, study_id INTEGER NOT NULL REFERENCES studies(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, title TEXT NOT NULL, code TEXT NOT NULL, language TEXT NOT NULL DEFAULT '', origin TEXT NOT NULL, licence TEXT NOT NULL, note TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_snippets ON snippets(study_id);
CREATE TABLE IF NOT EXISTS decisions(id INTEGER PRIMARY KEY AUTOINCREMENT, study_id INTEGER NOT NULL REFERENCES studies(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, candidate_id INTEGER NOT NULL DEFAULT 0, chosen TEXT NOT NULL, reasons TEXT NOT NULL, consequences TEXT NOT NULL DEFAULT '', against TEXT NOT NULL DEFAULT '', rejected TEXT NOT NULL DEFAULT '[]', snapshot TEXT NOT NULL, review_on TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'standing', created_at INTEGER NOT NULL);
CREATE UNIQUE INDEX IF NOT EXISTS ux_decisions ON decisions(study_id) WHERE status='standing';
CREATE INDEX IF NOT EXISTS ix_decisions ON decisions(study_id);
CREATE TABLE IF NOT EXISTS decision_facts(decision_id INTEGER NOT NULL REFERENCES decisions(id) ON DELETE CASCADE, fact_id INTEGER NOT NULL REFERENCES facts(id) ON DELETE CASCADE, PRIMARY KEY(decision_id,fact_id));
CREATE INDEX IF NOT EXISTS ix_decision_facts ON decision_facts(fact_id);
CREATE TABLE IF NOT EXISTS reviews(id INTEGER PRIMARY KEY AUTOINCREMENT, decision_id INTEGER NOT NULL REFERENCES decisions(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, note TEXT NOT NULL, next_on TEXT NOT NULL, created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS alerts(id INTEGER PRIMARY KEY AUTOINCREMENT, decision_id INTEGER NOT NULL REFERENCES decisions(id) ON DELETE CASCADE, kind TEXT NOT NULL, fact_id INTEGER NOT NULL DEFAULT 0, mark TEXT NOT NULL, text TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open', answer TEXT NOT NULL DEFAULT '', user_id INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, answered_at INTEGER NOT NULL DEFAULT 0, UNIQUE(decision_id,kind,fact_id,mark));
CREATE INDEX IF NOT EXISTS ix_alerts ON alerts(status);
CREATE TABLE IF NOT EXISTS events(id INTEGER PRIMARY KEY AUTOINCREMENT, study_id INTEGER NOT NULL REFERENCES studies(id) ON DELETE CASCADE, user_id INTEGER NOT NULL DEFAULT 0, cell TEXT NOT NULL DEFAULT '', what TEXT NOT NULL, text TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_events ON events(study_id,id);
CREATE TABLE IF NOT EXISTS jobs(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, study_id INTEGER NOT NULL REFERENCES studies(id) ON DELETE CASCADE, source_id INTEGER NOT NULL DEFAULT 0, user_id INTEGER NOT NULL, kind TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'waiting', say TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, started_at INTEGER NOT NULL DEFAULT 0, ended_at INTEGER NOT NULL DEFAULT 0);
CREATE UNIQUE INDEX IF NOT EXISTS ux_jobs ON jobs(study_id,kind,source_id) WHERE status IN ('waiting','running');
CREATE INDEX IF NOT EXISTS ix_jobs ON jobs(status);
CREATE TABLE IF NOT EXISTS proposals(id INTEGER PRIMARY KEY AUTOINCREMENT, study_id INTEGER NOT NULL REFERENCES studies(id) ON DELETE CASCADE, job_id INTEGER NOT NULL REFERENCES jobs(id) ON DELETE CASCADE, source_id INTEGER NOT NULL DEFAULT 0, kind TEXT NOT NULL, body TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open', problem TEXT NOT NULL DEFAULT '', user_id INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_proposals ON proposals(study_id,status);
`

// States of an investigation.
const (
	setup   = "setup"    // criteria can still be written freely, no evidence yet
	open    = "evidence" // criteria are fixed, evidence comes in
	decided = "decided"
	dropped = "dropped"
)

type service struct {
	a     *platform.App
	bg    context.Context
	wake  chan struct{}
	now   func() int64
	every time.Duration
	// near lets the server read pages from private addresses. Off unless READ_PRIVATE_PAGES is set to true.
	near bool
}

func newService(bg context.Context, a *platform.App) *service {
	return &service{a: a, bg: bg, wake: make(chan struct{}, 1), now: platform.Now, every: 2 * time.Second}
}

// Setup adds the product to the platform.
func Setup(bg context.Context, a *platform.App) error {
	s := newService(bg, a)
	s.near = os.Getenv("READ_PRIVATE_PAGES") == "true"
	if err := s.prepare(); err != nil {
		return err
	}
	s.start()
	return nil
}

func (s *service) prepare() error {
	if _, err := s.a.DB.Exec(schema); err != nil {
		return err
	}
	if err := s.modules(); err != nil {
		return err
	}
	s.studyRoutes()
	s.evidenceRoutes()
	s.trialRoutes()
	s.decisionRoutes()
	s.listRoutes()
	s.askRoutes()
	s.apiRoutes()
	s.a.Dashboard = s.desk
	return s.recover()
}

func (s *service) start() {
	s.a.Every(s.bg, time.Minute, s.tick)
	for range 2 {
		go s.work()
	}
}

// ---- who may see and do what ----

// seen is the condition under which a person may see an investigation g. An investigation that is closed to others and
// whose lead has left can be opened by the owner of the workspace, so that it is not lost.
const seen = "(g.private=0 OR g.user_id=? OR EXISTS(SELECT 1 FROM study_people p WHERE p.study_id=g.id AND p.user_id=?) OR (?=1 AND NOT EXISTS(SELECT 1 FROM members m WHERE m.workspace_id=g.workspace_id AND m.user_id=g.user_id)))"

func seenArgs(c *ctx) []any {
	own := 0
	if c.Can("owner") {
		own = 1
	}
	return []any{c.UID(), c.UID(), own}
}

func studyOf(db reader, c *ctx, id int64) (Row, error) {
	g, err := db.One("SELECT g.* FROM studies g WHERE g.id=? AND g.workspace_id=? AND "+seen, append([]any{id, c.WSID()}, seenArgs(c)...)...)
	if err == nil && g == nil {
		err = platform.ErrNotFound
	}
	return g, err
}

// child finds the investigation of a record that belongs to one.
func (s *service) child(c *ctx, table string, id int64) (Row, Row, error) {
	r, err := s.a.DB.One("SELECT * FROM "+table+" WHERE id=?", id)
	if err != nil {
		return nil, nil, err
	}
	if r == nil {
		return nil, nil, platform.ErrNotFound
	}
	g, err := studyOf(s.a.DB, c, r.I("study_id"))
	return r, g, err
}

// leads reports whether this person may fix the criteria, decide and change the settings.
func leads(c *ctx, g Row) bool {
	return c.Can("manager") || c.Can("editor") && g.I("user_id") == c.UID()
}

// allowed reports whether a member may see an investigation.
func allowed(db reader, g Row, uid int64) bool {
	if db.Int("SELECT COUNT(*) FROM members m JOIN users u ON u.id=m.user_id WHERE m.workspace_id=? AND m.user_id=? AND u.status='active'", g.I("workspace_id"), uid) == 0 {
		return false
	}
	return !g.B("private") || g.I("user_id") == uid || db.Int("SELECT COUNT(*) FROM study_people WHERE study_id=? AND user_id=?", g.I("id"), uid) > 0
}

// ---- changes ----

// act is one change of an investigation: everything in it happens or nothing.
type act struct {
	store
	s     *service
	g     Row
	uid   int64
	after []func()
}

func (a *act) later(fn func()) { a.after = append(a.after, fn) }

// log writes one line of the history. cell is "criterion:candidate" when the line belongs to a cell of the table.
func (a *act) log(what, text, cell string) error {
	_, err := a.Insert("events", Row{"study_id": a.g.I("id"), "user_id": a.uid, "what": what, "text": clean(text, 2000), "cell": cell, "created_at": a.s.now()})
	return err
}

// part loads a record of this investigation.
func (a *act) part(table string, id int64) (Row, error) {
	r, err := a.One("SELECT * FROM "+table+" WHERE id=? AND study_id=?", id, a.g.I("id"))
	if err == nil && r == nil {
		err = platform.ErrNotFound
	}
	return r, err
}

func (a *act) today() string { return a.s.today(a, a.g.I("user_id")) }

func (a *act) need(status ...string) error {
	if slices.Contains(status, a.g.S("status")) {
		return nil
	}
	switch a.g.S("status") {
	case setup:
		return userErr("Fix the criteria first. Evidence is read after that, so that it cannot shape them.")
	case open:
		return userErr("The criteria are already fixed.")
	}
	return userErr("This investigation is closed. Open it again to change it.")
}

// notify tells a person something once the change is stored, unless it was their own doing or they may not see it.
func (a *act) notify(uid int64, title, href string) {
	if uid > 0 && uid != a.uid && allowed(a, a.g, uid) {
		a.later(func() { a.s.a.Notify(uid, title, href) })
	}
}

// change is the only way to alter an investigation. load finds it inside the transaction.
func (s *service) change(uid int64, load func(store) (Row, error), fn func(*act) error) error {
	t, err := s.a.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = t.Rollback() }()
	x := &act{store: store{t}, s: s, uid: uid}
	if x.g, err = load(x.store); err != nil {
		return err
	}
	if err := fn(x); err != nil {
		return err
	}
	if uid > 0 {
		if err := x.Run("UPDATE studies SET touched_at=? WHERE id=?", s.now(), x.g.I("id")); err != nil {
			return err
		}
	}
	if err := t.Commit(); err != nil {
		return err
	}
	for _, f := range x.after {
		f()
	}
	return nil
}

// do changes an investigation on behalf of a person.
func (s *service) do(c *ctx, study int64, fn func(*act) error) error {
	return s.change(c.UID(), func(db store) (Row, error) { return studyOf(db, c, study) }, fn)
}

// own changes an investigation on behalf of the program itself.
func (s *service) own(study int64, fn func(*act) error) error {
	return s.change(0, func(db store) (Row, error) {
		g, err := db.One("SELECT * FROM studies WHERE id=?", study)
		if err == nil && g == nil {
			err = platform.ErrNotFound
		}
		return g, err
	}, fn)
}

func (s *service) nudge() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// model is the connection a workspace uses, its own or the shared one.
func (s *service) model(ws int64) agent.Model {
	t := .2
	w, _ := s.a.DB.One("SELECT * FROM workspaces WHERE id=?", ws)
	if w.S("llm_base") != "" && w.S("llm_model") != "" {
		return agent.Model{Base: w.S("llm_base"), Name: w.S("llm_model"), Key: s.a.Open(w.S("llm_key")), AllowPrivate: s.a.Cfg.AllowPrivateNet, Temperature: &t, MaxTokens: 3000}
	}
	return agent.Model{Base: s.a.Cfg.LLMBase, Name: s.a.Cfg.LLMModel, Key: s.a.Cfg.LLMKey, AllowPrivate: true, Temperature: &t, MaxTokens: 3000}
}

// tick raises what time brings about: review dates and facts that run out.
func (s *service) tick(context.Context) {
	soon := addDays(time.Unix(s.now(), 0).UTC().Format(time.DateOnly), 1) // it is already tomorrow somewhere
	gs, err := s.a.DB.All(`SELECT d.study_id FROM decisions d WHERE d.status='standing' AND (
		d.review_on<=?1 AND NOT EXISTS(SELECT 1 FROM alerts x WHERE x.decision_id=d.id AND x.kind='review' AND x.mark=d.review_on)
		OR EXISTS(SELECT 1 FROM decision_facts y JOIN facts f ON f.id=y.fact_id WHERE y.decision_id=d.id AND f.state='stands' AND f.until<>'' AND f.until<?1 AND NOT EXISTS(SELECT 1 FROM alerts x WHERE x.decision_id=d.id AND x.fact_id=f.id AND x.mark='expired '||f.until))) ORDER BY d.id`, soon)
	if err != nil {
		slog.Error("decisions not read", "err", err)
		return
	}
	for _, g := range gs {
		if err := s.own(g.I("study_id"), func(a *act) error { return a.watch() }); err != nil {
			slog.Error("decision not checked", "study", g.I("study_id"), "err", err)
		}
	}
}

// ---- texts and days ----

// clean keeps line breaks and removes marks that could make a text look different from what it says.
func clean(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if r == '\r' || r != '\n' && r != '\t' && unicode.IsControl(r) || r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069 {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		r = r[:n]
	}
	return strings.TrimSpace(string(r))
}

func line(s string, n int) string { return clean(strings.Join(strings.Fields(clean(s, 4*n)), " "), n) }

func short(s string) string { return platform.Trunc(70, s) }

func lines(s string) []string {
	out := []string{}
	for l := range strings.SplitSeq(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func plural(n int64, one string) string {
	if n == 1 {
		return "1 " + one
	}
	if rest, ok := strings.CutSuffix(one, "y"); ok {
		return fmt.Sprintf("%d %sies", n, rest)
	}
	return fmt.Sprintf("%d %ss", n, one)
}

func zone(name string) *time.Location {
	z, err := time.LoadLocation(name)
	if err != nil || name == "Local" {
		return time.UTC
	}
	return z
}

func (s *service) today(db reader, uid int64) string {
	u, _ := db.One("SELECT timezone FROM users WHERE id=?", uid)
	return time.Unix(s.now(), 0).In(zone(u.S("timezone"))).Format(time.DateOnly)
}

func validDay(s string) bool {
	t, err := time.Parse(time.DateOnly, s)
	return err == nil && t.Year() > 1970 && t.Year() < 2200
}

func sayDay(s string) string {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return s
	}
	return t.Format("2 January 2006")
}

func addDays(day string, n int) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, n).Format(time.DateOnly)
}

func stampDay(n int64) string { return time.Unix(n, 0).UTC().Format("2 January 2006") }

func unjson[T any](s string) T {
	var v T
	_ = json.Unmarshal([]byte(s), &v)
	return v
}

func asJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

// names maps the people of a workspace to their names.
func (s *service) names(ws int64) map[int64]string {
	out := map[int64]string{}
	us, _ := s.a.DB.All("SELECT u.id,u.name FROM users u WHERE u.id IN (SELECT user_id FROM members WHERE workspace_id=?1) OR u.id IN (SELECT e.user_id FROM events e JOIN studies g ON g.id=e.study_id WHERE g.workspace_id=?1)", ws)
	for _, u := range us {
		out[u.I("id")] = u.S("name")
	}
	return out
}

// safeCell stops spreadsheet programs from running the text of a cell as a formula, also behind blanks and marks that
// a program may drop first.
func safeCell(s string) string {
	t := strings.TrimLeftFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) || unicode.IsControl(r) })
	if t == "" || !strings.ContainsRune("=+-@＝＋－＠|%", []rune(t)[0]) {
		return s
	}
	if plainNumber(s) {
		return s
	}
	return "'" + s
}

func plainNumber(s string) bool {
	d := 0
	for i, r := range s {
		if r >= '0' && r <= '9' {
			d++
		} else if r != '.' && !(i == 0 && (r == '-' || r == '+')) {
			return false
		}
	}
	return d > 0
}

// capital writes the first letter large.
func capital(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

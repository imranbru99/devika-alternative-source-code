package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/devika-alternative-source-code/internal/agent"
	"github.com/imranbru99/devika-alternative-source-code/internal/platform"
	"github.com/imranbru99/devika-alternative-source-code/internal/source"
	"github.com/imranbru99/devika-alternative-source-code/internal/weigh"
)

const (
	mostBytes   = 3 << 20
	mostSources = 200
	mostFacts   = 1000
)

// document is a page or a file that was read.
type document struct {
	Title, Text, Charset, Landed string
	Cut                          bool // only the first part was kept
}

// read turns bytes into a document, whatever they claim to be.
func read(b []byte, kind, name string) (document, error) {
	d := document{}
	if len(b) > mostBytes {
		b, d.Cut = b[:mostBytes], true
	}
	mt, _, _ := mime.ParseMediaType(kind)
	if mt == "" && kind != "" {
		mt = strings.ToLower(strings.TrimSpace(strings.SplitN(kind, ";", 2)[0]))
	}
	switch {
	case mt == "", mt == "application/octet-stream", strings.HasPrefix(mt, "text/"), strings.Contains(mt, "json"), strings.Contains(mt, "xml"), strings.Contains(mt, "javascript"), strings.Contains(mt, "yaml"), strings.Contains(mt, "toml"):
	default:
		return d, userErr("This is “" + line(mt, 60) + "”. Only text and web pages can be read.")
	}
	t, set, err := source.Decode(b, kind)
	if err != nil {
		return d, userErr("The text could not be read: " + err.Error() + ".")
	}
	if strings.Count(t, "\x00") > 0 || strings.Count(t, "\uFFFD")*20 > len(t) {
		return d, userErr("This is not a text. Pictures, PDF and other binary files cannot be read.")
	}
	d.Charset = set
	head := strings.ToLower(t[:min(len(t), 1000)])
	if mt == "text/html" || mt == "application/xhtml+xml" || mt != "text/plain" && (strings.Contains(head, "<!doctype html") || strings.Contains(head, "<html")) {
		d.Title, d.Text = source.Page(t)
	} else {
		d.Text = source.Plain(t)
	}
	if len(d.Text) >= source.MostText-4 {
		d.Cut = true
	}
	if strings.TrimSpace(d.Text) == "" {
		return d, userErr("There is no text to read there. Pages that are built by a script in the browser look empty to a server.")
	}
	if d.Title = line(d.Title, 200); d.Title == "" {
		d.Title = line(name, 200)
	}
	return d, nil
}

// fetch reads one page from the web. The connection refuses private addresses, also after a redirect.
func (s *service) fetch(c context.Context, address string) (document, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return document{}, userErr("Enter a full address that begins with http:// or https://.")
	}
	if u.User != nil {
		return document{}, userErr("Leave the name and password out of the address.")
	}
	u.Fragment = ""
	c, cancel := context.WithTimeout(c, 20*time.Second)
	defer cancel()
	rq, err := http.NewRequestWithContext(c, "GET", u.String(), nil)
	if err != nil {
		return document{}, userErr("This address cannot be read.")
	}
	rq.Header.Set("User-Agent", "Mozilla/5.0 (compatible; PageReader/1.0)")
	rq.Header.Set("Accept", "text/html,text/plain,application/json,*/*;q=0.5")
	rs, err := agent.Client(s.near, 20*time.Second).Do(rq)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return document{}, userErr("The site did not answer in time.")
		}
		return document{}, userErr("The page could not be reached. Private and local addresses are not read.")
	}
	defer rs.Body.Close()
	if rs.StatusCode != 200 {
		return document{}, userErr(fmt.Sprintf("The site answered with status %d, so there is nothing to quote from.", rs.StatusCode))
	}
	b, err := io.ReadAll(io.LimitReader(rs.Body, mostBytes+1))
	if err != nil {
		return document{}, userErr("The connection broke off before the page was complete.")
	}
	d, err := read(b, rs.Header.Get("Content-Type"), u.Host+u.Path)
	d.Landed = rs.Request.URL.String()
	return d, err
}

func (a *act) addSource(kind, address string, d document, get func(string) string) (int64, error) {
	if err := a.need(open); err != nil {
		return 0, err
	}
	if a.Int("SELECT COUNT(*) FROM sources WHERE study_id=?", a.g.I("id")) >= mostSources {
		return 0, userErr(fmt.Sprintf("An investigation holds up to %d sources.", mostSources))
	}
	if n := a.Int("SELECT id FROM sources WHERE study_id=? AND hash=? AND next_id=0 AND address=?", a.g.I("id"), platform.Hash(d.Text), address); n > 0 {
		return n, nil
	}
	title := line(get("title"), 200)
	if title == "" {
		title = d.Title
	}
	dated := get("dated")
	if dated != "" && !validDay(dated) {
		return 0, userErr("Enter the date of the source as a day.")
	}
	r := Row{"study_id": a.g.I("id"), "user_id": a.uid, "kind": kind, "title": title, "address": address, "landed": d.Landed, "charset": d.Charset, "text": d.Text, "hash": platform.Hash(d.Text), "cut": d.Cut, "dated": dated, "version": line(get("version"), 60), "created_at": a.s.now(), "checked_at": a.s.now()}
	id, err := a.Insert("sources", r)
	if err != nil {
		return 0, err
	}
	return id, a.log("added the source “"+title+"”", address, "")
}

// addFact stores a statement. The quotation has to be in the source, word for word.
func (a *act) addFact(src Row, get func(string) string, byModel bool) (int64, error) {
	if err := a.need(open); err != nil {
		return 0, err
	}
	if src.I("next_id") > 0 {
		return 0, userErr("There is a newer reading of this source. Quote from that one.")
	}
	if a.Int("SELECT COUNT(*) FROM facts WHERE study_id=?", a.g.I("id")) >= mostFacts {
		return 0, userErr(fmt.Sprintf("An investigation holds up to %d facts.", mostFacts))
	}
	num := func(k string) int64 { n, _ := strconv.ParseInt(get(k), 10, 64); return n }
	text, quote := clean(get("text"), 1000), clean(get("quote"), 4000)
	if text == "" {
		return 0, userErr("Say in your own words what the source shows.")
	}
	at, err := source.Find(src.S("text"), quote)
	if err != nil {
		var n *source.NotThere
		if errors.As(err, &n) {
			return 0, userErr(n.Error())
		}
		return 0, userErr(capital(err.Error()) + ".")
	}
	d, err := a.part("candidates", num("candidate"))
	if err != nil {
		return 0, userErr("Choose the candidate this fact is about.")
	}
	r := Row{"study_id": a.g.I("id"), "source_id": src.I("id"), "candidate_id": d.I("id"), "user_id": a.uid, "by_model": byModel, "text": text, "quote": quote, "at_from": at.From, "at_to": at.To, "unit": line(get("unit"), 20), "version": line(get("version"), 60), "created_at": a.s.now()}
	if r.S("version") == "" {
		r["version"] = src.S("version")
	}
	for k, name := range map[string]string{"dated": "date", "until": "last day it is valid"} {
		v := get(k)
		if v != "" && !validDay(v) {
			return 0, userErr("Enter the " + name + " as a day.")
		}
		r[k] = v
	}
	if r.S("dated") == "" {
		r["dated"] = src.S("dated")
	}
	if n := num("criterion"); n > 0 {
		c, err := a.part("criteria", n)
		if err != nil || c.B("gone") {
			return 0, userErr("Choose a criterion of this investigation.")
		}
		r["criterion_id"] = n
		if v := line(get("value"), 40); v != "" {
			if c.S("kind") == weigh.Scale {
				return 0, userErr("“" + c.S("title") + "” is judged by a person with points. Leave the value empty and give the points in the table.")
			}
			if c.S("kind") == weigh.YesNo {
				r["unit"] = ""
			}
			if m := weigh.Judge(criterionOf(c), weigh.Cell{Value: v, Unit: r.S("unit")}); m.Wrong != "" {
				return 0, userErr("The value does not fit: " + m.Wrong + ".")
			}
			r["value"] = v
		}
	}
	if r.S("value") == "" {
		r["unit"] = ""
	}
	if n := num("against"); n > 0 {
		if _, err := a.part("facts", n); err != nil {
			return 0, userErr("The fact it contradicts is not part of this investigation.")
		}
		r["against"] = n
	}
	id, err := a.Insert("facts", r)
	if err != nil {
		return 0, err
	}
	if err := a.log(fmt.Sprintf("added fact %d about %s", id, d.S("name")), text, ""); err != nil {
		return 0, err
	}
	return id, a.watch()
}

// spoil marks a fact that does not hold any more. watch then finds the decisions that rest on it.
func (a *act) spoil(f Row, state, why string) error {
	if err := a.Run("UPDATE facts SET state=?,state_why=?,state_by=?,state_at=? WHERE id=?", state, why, a.uid, a.s.now(), f.I("id")); err != nil {
		return err
	}
	return a.log(fmt.Sprintf("fact %s: %s", f.S("id"), map[string]string{"refuted": "refuted", "gone": "not in the source any more", "stands": "stands again"}[state]), why, "")
}

// reread stores a newer reading of a source and moves the facts whose quotation is still there.
func (a *act) reread(old Row, d document) (string, error) {
	if old.I("next_id") > 0 {
		return "", userErr("There is a newer reading of this source already.")
	}
	h := platform.Hash(d.Text)
	if h == old.S("hash") {
		return "Nothing changed. Every quotation is still there.", a.Run("UPDATE sources SET checked_at=?,trouble='' WHERE id=?", a.s.now(), old.I("id"))
	}
	id, err := a.Insert("sources", Row{"study_id": a.g.I("id"), "user_id": a.uid, "kind": old.S("kind"), "title": old.S("title"), "address": old.S("address"), "landed": d.Landed, "charset": d.Charset, "text": d.Text, "hash": h, "cut": d.Cut, "version": "", "old_id": old.I("id"), "created_at": a.s.now(), "checked_at": a.s.now()})
	if err != nil {
		return "", err
	}
	if err := a.Run("UPDATE sources SET next_id=?,checked_at=?,trouble='' WHERE id=?", id, a.s.now(), old.I("id")); err != nil {
		return "", err
	}
	fs, err := a.All("SELECT * FROM facts WHERE source_id=? ORDER BY id", old.I("id"))
	if err != nil {
		return "", err
	}
	kept, lost := int64(0), int64(0)
	for _, f := range fs {
		if at, err := source.Find(d.Text, f.S("quote")); err == nil {
			kept++
			if err := a.Run("UPDATE facts SET source_id=?,at_from=?,at_to=? WHERE id=?", id, at.From, at.To, f.I("id")); err != nil {
				return "", err
			}
			continue
		}
		lost++
		if f.S("state") == "stands" {
			why := "The source changed. On " + stampDay(a.s.now()) + " these words were not there any more."
			if d.Cut {
				why = "The source is longer now and only its first part was read. The words are not in that part."
			}
			if err := a.spoil(f, "gone", why); err != nil {
				return "", err
			}
		}
	}
	say := fmt.Sprintf("The source changed. %s still there, %d not any more.", plural(kept, "quotation"), lost)
	if err := a.log("read “"+old.S("title")+"” again", say, ""); err != nil {
		return "", err
	}
	return say, a.watch()
}

func (s *service) evidenceRoutes() {
	a := s.a
	a.Member("GET /app/studies/{id}/evidence", "viewer", func(c *ctx) error {
		g, err := studyOf(a.DB, c, c.ID("id"))
		if err != nil {
			return err
		}
		b, err := s.board(a.DB, g, s.today(a.DB, c.UID()))
		if err != nil {
			return err
		}
		ss, err := a.DB.All("SELECT id,kind,title,address,charset,cut,dated,version,next_id,trouble,created_at,checked_at,length(text) AS size,(SELECT COUNT(*) FROM facts f WHERE f.source_id=sources.id) AS facts FROM sources WHERE study_id=? ORDER BY next_id>0,id DESC", g.I("id"))
		if err != nil {
			return err
		}
		sn, err := a.DB.All("SELECT * FROM snippets WHERE study_id=? ORDER BY id DESC", g.I("id"))
		if err != nil {
			return err
		}
		return s.page(c, g, "evidence", "evidence", Row{"Facts": b.Facts, "Sources": ss, "Snippets": sn, "Names": s.names(c.WSID()), "Cands": b.Candidates})
	})
	a.Member("POST /app/studies/{id}/pages", "editor", func(c *ctx) error {
		g, err := studyOf(a.DB, c, c.ID("id"))
		if err != nil {
			return err
		}
		id, err := s.addPage(c, g, c.F)
		if err != nil {
			return s.after(c, err, "/app/studies/%d/evidence", g.I("id"), "")
		}
		return c.Go(fmt.Sprintf("/app/sources/%d", id), "The page is stored. Quote from it below.")
	})
	a.Member("POST /app/studies/{id}/texts", "editor", func(c *ctx) error {
		g, err := studyOf(a.DB, c, c.ID("id"))
		if err != nil {
			return err
		}
		kind, d := "note", document{}
		if f, h, e := c.R.FormFile("file"); e == nil {
			defer f.Close()
			b, err := io.ReadAll(io.LimitReader(f, mostBytes+1))
			if err != nil {
				return userErr("The file could not be read.")
			}
			name := path.Base(strings.ReplaceAll(h.Filename, `\`, "/"))
			mt := ""
			if x := strings.ToLower(path.Ext(name)); x == ".html" || x == ".htm" {
				mt = "text/html"
			}
			if d, err = read(b, mt, name); err != nil {
				return err
			}
			kind = "file"
		} else {
			t := c.F("body")
			if line(c.F("title"), 200) == "" {
				return userErr("Give the text a title that says where it comes from.")
			}
			if d, err = read([]byte(t), "text/plain; charset=utf-8", ""); err != nil {
				return userErr("Paste a text or choose a file.")
			}
			if c.F("own") != "1" {
				kind = "file"
			}
		}
		id := int64(0)
		err = s.do(c, g.I("id"), func(x *act) error { id, err = x.addSource(kind, "", d, c.F); return err })
		if err != nil {
			return s.after(c, err, "/app/studies/%d/evidence", g.I("id"), "")
		}
		return c.Go(fmt.Sprintf("/app/sources/%d", id), "")
	})
	a.Member("GET /app/sources/{id}", "viewer", s.sourcePage)
	a.Member("POST /app/sources/{id}/facts", "editor", func(c *ctx) error {
		x, g, err := s.child(c, "sources", c.ID("id"))
		if err != nil {
			return err
		}
		n := int64(0)
		err = s.do(c, g.I("id"), func(a *act) error {
			cur, err := a.part("sources", x.I("id"))
			if err == nil {
				n, err = a.addFact(cur, c.F, false)
			}
			return err
		})
		if _, isUser := err.(platform.UserError); isUser {
			// the form is shown again with what was typed
			return s.sourceForm(c, x, g, c.F, err.Error())
		}
		return s.after(c, err, "/app/sources/%d", x.I("id"), fmt.Sprintf("Fact %d is stored with its quotation.", n))
	})
	a.Member("POST /app/sources/{id}/metadata", "editor", func(c *ctx) error {
		x, g, err := s.child(c, "sources", c.ID("id"))
		if err != nil {
			return err
		}
		n := int64(0)
		err = s.do(c, g.I("id"), func(a *act) error {
			x, err := a.part("sources", x.I("id"))
			if err != nil {
				return err
			}
			for _, f := range source.Metadata(x.S("text")) {
				say := f.Field + ": " + f.Value
				if a.Int("SELECT COUNT(*) FROM facts WHERE source_id=? AND candidate_id=? AND text=?", x.I("id"), c.F("candidate"), say) > 0 {
					continue
				}
				if _, err := a.addFact(x, func(k string) string {
					return map[string]string{"text": say, "quote": f.Quote, "candidate": c.F("candidate")}[k]
				}, false); err != nil {
					return err
				}
				n++
			}
			return nil
		})
		return s.after(c, err, "/app/sources/%d", x.I("id"), plural(n, "fact")+" read from the metadata.")
	})
	a.Member("POST /app/sources/{id}/again", "editor", func(c *ctx) error {
		x, g, err := s.child(c, "sources", c.ID("id"))
		if err != nil {
			return err
		}
		if x.S("kind") != "page" {
			return userErr("Only pages from the web can be read again.")
		}
		if x.I("next_id") > 0 {
			return userErr("There is a newer reading of this source already.")
		}
		if !a.Allow(fmt.Sprintf("page:%d", c.WSID()), 60, time.Hour) {
			return userErr("60 pages an hour are read for a workspace. Try again later.")
		}
		d, failed := s.fetch(c.R.Context(), x.S("address"))
		say := ""
		err = s.do(c, g.I("id"), func(a *act) error {
			// facts of a decided investigation are looked after as well, so any state is fine here
			cur, err := a.part("sources", x.I("id"))
			if err != nil {
				return err
			}
			if failed != nil {
				say = failed.Error()
				return a.Run("UPDATE sources SET trouble=?,checked_at=? WHERE id=?", say, s.now(), x.I("id"))
			}
			say, err = a.reread(cur, d)
			return err
		})
		if err == nil && failed != nil {
			return c.Fail(fmt.Sprintf("/app/sources/%d", x.I("id")), say+" The stored text stays as it is.")
		}
		to := x.I("id")
		if n := a.DB.Int("SELECT next_id FROM sources WHERE id=?", to); n > 0 {
			to = n
		}
		return s.after(c, err, "/app/sources/%d", to, say)
	})
	a.Member("POST /app/facts/{id}/state", "editor", func(c *ctx) error {
		f, g, err := s.child(c, "facts", c.ID("id"))
		if err != nil {
			return err
		}
		err = s.do(c, g.I("id"), func(x *act) error {
			why := clean(c.F("why"), 1000)
			if why == "" {
				return userErr("Say why. Whoever relied on this fact will read it.")
			}
			state := "refuted"
			if c.F("do") == "stands" {
				state = "stands"
			}
			if err := x.spoil(f, state, why); err != nil {
				return err
			}
			return x.watch()
		})
		return s.after(c, err, "/app/studies/%d/evidence", g.I("id"), "Saved. Decisions that rest on this fact show it.")
	})
	a.Member("POST /app/studies/{id}/snippets", "editor", func(c *ctx) error {
		err := s.do(c, c.ID("id"), func(x *act) error {
			if err := x.need(setup, open); err != nil {
				return err
			}
			r := Row{"study_id": x.g.I("id"), "user_id": x.uid, "title": line(c.F("title"), 200), "code": source.Plain(platform.Trunc(20000, c.R.FormValue("code"))), "language": line(c.F("language"), 40), "origin": line(c.F("origin"), 500), "licence": line(c.F("licence"), 100), "note": clean(c.F("note"), 1000), "created_at": s.now()}
			if r.S("title") == "" || strings.TrimSpace(r.S("code")) == "" {
				return userErr("The snippet needs a title and the code.")
			}
			if r.S("origin") == "" || r.S("licence") == "" {
				return userErr("Write down where the code comes from and under which licence. If you do not know the licence, write “unknown”.")
			}
			if x.Int("SELECT COUNT(*) FROM snippets WHERE study_id=?", x.g.I("id")) >= 100 {
				return userErr("An investigation holds up to 100 snippets.")
			}
			if _, err := x.Insert("snippets", r); err != nil {
				return err
			}
			return x.log("kept the snippet “"+r.S("title")+"”", r.S("origin")+", "+r.S("licence"), "")
		})
		return s.after(c, err, "/app/studies/%d/evidence", c.ID("id"), "The snippet is stored. Nothing here is ever run.")
	})
	a.Member("POST /app/snippets/{id}/delete", "editor", func(c *ctx) error {
		n, g, err := s.child(c, "snippets", c.ID("id"))
		if err != nil {
			return err
		}
		err = s.do(c, g.I("id"), func(x *act) error {
			if n.I("user_id") != c.UID() && !leads(c, x.g) {
				return platform.ErrForbidden
			}
			if err := x.Run("DELETE FROM snippets WHERE id=?", n.I("id")); err != nil {
				return err
			}
			return x.log("deleted the snippet “"+n.S("title")+"”", "", "")
		})
		return s.after(c, err, "/app/studies/%d/evidence", g.I("id"), "The snippet is deleted.")
	})
}

// addPage fetches a page and stores its text. The page is read before the change begins, so nothing waits for it.
func (s *service) addPage(c *ctx, g Row, get func(string) string) (int64, error) {
	if g.S("status") != open {
		return 0, (&act{g: g}).need(open)
	}
	address := strings.TrimSpace(get("address"))
	if len(address) > 2000 {
		return 0, userErr("The address is too long.")
	}
	if !s.a.Allow(fmt.Sprintf("page:%d", c.WSID()), 60, time.Hour) {
		return 0, userErr("60 pages an hour are read for a workspace. Try again later.")
	}
	d, err := s.fetch(c.R.Context(), address)
	if err != nil {
		return 0, err
	}
	if i := strings.IndexByte(address, '#'); i >= 0 {
		address = address[:i]
	}
	id := int64(0)
	err = s.do(c, g.I("id"), func(x *act) error { id, err = x.addSource("page", address, d, get); return err })
	return id, err
}

func (s *service) sourcePage(c *ctx) error {
	x, g, err := s.child(c, "sources", c.ID("id"))
	if err != nil {
		return err
	}
	return s.sourceForm(c, x, g, c.F, "")
}

// piece is a part of a stored text. ID is the fact whose quotation begins there.
type piece struct {
	Text  string
	ID    int64
	Quote bool
}

const pageSize = 60_000

func (s *service) sourceForm(c *ctx, x, g Row, get func(string) string, wrong string) error {
	b, err := s.board(s.a.DB, g, s.today(s.a.DB, c.UID()))
	if err != nil {
		return err
	}
	facts := []Row{}
	t := x.S("text")
	for _, f := range b.Facts {
		if f.I("source_id") == x.I("id") {
			if f.I("at_from") >= 0 && f.I("at_to") <= int64(len(t)) && f.I("at_from") < f.I("at_to") {
				f["pre"], f["post"] = source.Around(t, source.Spot{From: int(f.I("at_from")), To: int(f.I("at_to"))}, 60)
			}
			facts = append(facts, f)
		}
	}
	parts := (len(t) + pageSize - 1) / pageSize
	n, _ := strconv.Atoi(c.R.URL.Query().Get("part"))
	n = max(1, min(n, parts))
	from, to := edge(t, (n-1)*pageSize), edge(t, n*pageSize)
	ps, at := []piece{}, from
	for at < to {
		// the next quotation in this part; quotations may overlap, then the first one is marked
		var next Row
		for _, f := range facts {
			if p := int(f.I("at_from")); p >= at && p < to && (next == nil || p < int(next.I("at_from"))) {
				next = f
			}
		}
		if next == nil {
			break
		}
		a, z := int(next.I("at_from")), min(int(next.I("at_to")), to)
		if a > at {
			ps = append(ps, piece{Text: t[at:a]})
		}
		ps = append(ps, piece{Text: t[a:z], ID: next.I("id"), Quote: true})
		at = z
	}
	ps = append(ps, piece{Text: t[at:to]})
	meta := []source.Found{}
	if strings.HasPrefix(strings.TrimSpace(t), "{") {
		meta = source.Metadata(t)
	}
	verdict := Row{}
	for _, m := range meta {
		if m.Field == "Licence" {
			verdict = s.licence(c.WSID(), m.Value)
		}
	}
	form := Row{}
	for _, k := range []string{"text", "quote", "candidate", "criterion", "value", "unit", "version", "dated", "until", "against"} {
		form[k] = get(k)
	}
	props, err := s.props(g, "fact")
	if err != nil {
		return err
	}
	mine := []Row{}
	for _, p := range props {
		if p.I("source_id") == x.I("id") {
			mine = append(mine, p)
		}
	}
	return s.page(c, g, "evidence", "source", Row{"X": x, "Facts": facts, "Pieces": ps, "Part": n, "Parts": parts, "Prev": n - 1, "Next": n + 1, "Cands": b.Candidates, "Bd": b, "Meta": meta, "Licence": verdict, "Form": form, "Wrong": wrong, "Props": mine, "Names": s.names(c.WSID()), "Jobs": s.jobsOf(g, "facts")})
}

// edge moves a position back to the beginning of a character.
func edge(t string, i int) int {
	if i >= len(t) {
		return len(t)
	}
	for i > 0 && t[i]&0xC0 == 0x80 {
		i--
	}
	return i
}

// licence looks a licence up in the rules of the workspace. Nothing is guessed about names that are not listed.
func (s *service) licence(ws int64, name string) Row {
	r, _ := s.a.DB.One("SELECT name,verdict,note FROM licence_rules WHERE workspace_id=? AND lower(name)=lower(?)", ws, strings.TrimSpace(name))
	if r == nil {
		return Row{"name": name, "verdict": "", "note": ""}
	}
	return r
}

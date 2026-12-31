package app

import (
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/imranbru99/devika-alternative-source-code/internal/platform"
	"github.com/imranbru99/devika-alternative-source-code/internal/source"
	"github.com/imranbru99/devika-alternative-source-code/internal/weigh"
)

// readSet reads criteria from plain lines: "must | Memory | <= 512 MB" or "30 | Speed | 50 ms to 10 ms".
func readSet(t string) ([]Row, error) {
	out := []Row{}
	for i, l := range strings.Split(t, "\n") {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		bad := func(s string) error { return userErr(fmt.Sprintf("Line %d: %s", i+1, s)) }
		f := strings.SplitN(l, "|", 4)
		for k := range f {
			f[k] = strings.TrimSpace(f[k])
		}
		if len(f) < 3 {
			return nil, bad("write weight | name | way of judging, for example “30 | Speed | 50 ms to 10 ms”.")
		}
		r := Row{"title": line(f[1], 120), "weight": f[0], "op": "", "bound": "", "zero": "", "ten": "", "unit": ""}
		if len(f) == 4 {
			r["why"] = f[3]
		}
		if strings.EqualFold(f[0], "must") {
			r["must"], r["weight"] = "1", "0"
		} else if n, err := strconv.ParseInt(f[0], 10, 64); err != nil || n < 0 || n > 100 {
			return nil, bad("begin with “must” or a weight from 0 to 100.")
		}
		how := strings.ToLower(f[2])
		split := func(s string) (string, string) {
			n, u, _ := strings.Cut(strings.TrimSpace(s), " ")
			return n, strings.TrimSpace(u)
		}
		switch {
		case how == "yes/no":
			r["kind"] = weigh.YesNo
		case how == "points" && r.S("must") == "":
			r["kind"] = weigh.Scale
		case r.S("must") == "1" && (strings.HasPrefix(how, "<=") || strings.HasPrefix(how, ">=")):
			r["kind"], r["op"] = weigh.Number, how[:2]
			r["bound"], r["unit"] = split(f[2][2:])
		case r.S("must") == "" && strings.Contains(how, " to "):
			k := strings.Index(how, " to ")
			a, u := split(f[2][:k])
			b, w := split(f[2][k+4:])
			if u != "" && w != "" && u != w {
				return nil, bad("both values need the same unit.")
			}
			r["kind"], r["zero"], r["ten"], r["unit"] = weigh.Number, a, b, u+w
			if u == w {
				r["unit"] = u
			}
		default:
			return nil, bad("the way of judging is “yes/no”, “points”, “50 ms to 10 ms”, or for a must “<= 512 MB”.")
		}
		k := criterionOf(Row{"must": r.S("must") == "1", "weight": r.I("weight"), "kind": r["kind"], "zero": r["zero"], "ten": r["ten"], "op": r["op"], "bound": r["bound"], "title": r["title"]})
		k.Must = r.S("must") == "1"
		if err := weigh.Check(k); err != nil {
			return nil, bad(err.Error() + ".")
		}
		if r.S("title") == "" {
			return nil, bad("the criterion needs a name.")
		}
		for _, o := range out {
			if o.S("title") == r.S("title") {
				return nil, bad("“" + r.S("title") + "” is there twice.")
			}
		}
		if out = append(out, r); len(out) > mostCriteria {
			return nil, userErr(fmt.Sprintf("A set holds up to %d criteria.", mostCriteria))
		}
	}
	if len(out) == 0 {
		return nil, userErr("Write at least one line.")
	}
	return out, nil
}

func writeSet(cs []Row) string {
	out := []string{}
	one := func(s string) string { return strings.ReplaceAll(line(s, 500), "|", "/") }
	for _, c := range cs {
		w, how := c.S("weight"), "points"
		if c.B("must") {
			w = "must"
		}
		switch {
		case c.S("kind") == weigh.YesNo:
			how = "yes/no"
		case c.B("must"):
			how = strings.TrimSpace(c.S("op") + " " + c.S("bound") + " " + c.S("unit"))
		case c.S("kind") == weigh.Number:
			how = strings.TrimSpace(c.S("zero")+" "+c.S("unit")) + " to " + strings.TrimSpace(c.S("ten")+" "+c.S("unit"))
		}
		l := w + " | " + one(c.S("title")) + " | " + how
		if c.S("why") != "" {
			l += " | " + one(c.S("why"))
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}

func (s *service) modules() error {
	a := s.a
	if err := a.AddResource(&platform.Resource{Key: "criteria_sets", Title: "Criteria sets", Singular: "set of criteria", Icon: "list", Limit: "sets", Order: "name",
		Desc: "Criteria your team uses again and again. A new investigation can start from one. Everybody in the workspace can read them.",
		Fields: []platform.Field{
			{Name: "name", Label: "Name", Type: "text", Required: true, List: true},
			{Name: "purpose", Label: "When to use it", Type: "text", List: true},
			{Name: "criteria", Label: "Criteria", Type: "textarea", Required: true, Help: "One on each line: weight or “must” | name | yes/no, points, “50 ms to 10 ms” or “<= 512 MB” | why it counts."},
		},
		Check: func(_ *ctx, r Row) error {
			cs, err := readSet(r.S("criteria"))
			if err != nil {
				return err
			}
			for _, c := range cs {
				if c.S("must") == "1" {
					c["must"] = 1
				}
			}
			r["name"], r["purpose"], r["criteria"] = line(r.S("name"), 150), line(r.S("purpose"), 400), writeSet(cs)
			if r.S("name") == "" {
				return userErr("The set needs a name.")
			}
			return nil
		}}); err != nil {
		return err
	}
	return a.AddResource(&platform.Resource{Key: "licence_rules", Title: "Licence rules", Singular: "licence rule", Icon: "shield", Order: "name",
		Desc: "What your organisation says about licences. When package metadata names one, the rule is shown next to it. This is your own list, not legal advice.",
		Fields: []platform.Field{
			{Name: "name", Label: "Licence", Type: "text", Required: true, List: true, Help: "The short name as packages write it, such as MIT or Apache-2.0."},
			{Name: "verdict", Label: "Rule", Type: "select", Options: []string{"allowed", "ask first", "not allowed"}, Required: true, List: true, Default: "ask first"},
			{Name: "note", Label: "Note", Type: "text", List: true},
		},
		Check: func(_ *ctx, r Row) error {
			r["name"], r["note"] = line(r.S("name"), 100), line(r.S("note"), 400)
			if r.S("name") == "" {
				return userErr("Enter the name of the licence.")
			}
			return nil
		}})
}

// material reads a list from a form: a file or a pasted text.
func listText(c *ctx) (string, string, error) {
	name := line(c.F("name"), 150)
	if f, h, err := c.R.FormFile("file"); err == nil {
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, 2<<20+1))
		if err != nil || len(b) > 2<<20 {
			return "", "", userErr("The file is too large. A list of dependencies has up to 2 MB.")
		}
		return path.Base(strings.ReplaceAll(h.Filename, `\`, "/")), strings.ToValidUTF8(string(b), ""), nil
	}
	return name, c.R.FormValue("body"), nil
}

func (s *service) listOf(c *ctx, id int64) (Row, error) {
	l, err := s.a.DB.One("SELECT * FROM lists WHERE id=? AND workspace_id=?", id, c.WSID())
	if err == nil && l == nil {
		err = platform.ErrNotFound
	}
	return l, err
}

// putList stores a list, or compares it with the stored one and keeps what changed.
func (s *service) putList(c *ctx, id int64, name, file, body string) (int64, int, error) {
	kind, ds, err := source.ReadList(file, body)
	if err != nil {
		return 0, 0, userErr(capital(err.Error()) + ".")
	}
	t, err := s.a.DB.Begin()
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = t.Rollback() }()
	db := store{t}
	changed := 0
	if id == 0 {
		if name == "" {
			return 0, 0, userErr("Give the list a name, such as the project it belongs to.")
		}
		if lim, ok := s.a.PlanOf(c.WS).Limits["lists"]; ok && lim >= 0 && db.Int("SELECT COUNT(*) FROM lists WHERE workspace_id=?", c.WSID()) >= lim {
			return 0, 0, userErr(fmt.Sprintf("Your plan includes %s of dependencies.", plural(lim, "list")))
		}
		if id, err = db.Insert("lists", Row{"workspace_id": c.WSID(), "user_id": c.UID(), "name": name, "kind": kind, "created_at": s.now(), "updated_at": s.now()}); err != nil {
			return 0, 0, err
		}
	} else {
		l, err := db.One("SELECT * FROM lists WHERE id=? AND workspace_id=?", id, c.WSID())
		if err != nil {
			return 0, 0, err
		}
		if l == nil {
			return 0, 0, platform.ErrNotFound
		}
		if l.S("kind") != kind {
			return 0, 0, userErr("This looks like a " + kind + ", but the list was read from a " + l.S("kind") + ". Store it as a new list.")
		}
		rs, err := db.All("SELECT name,wants,dev FROM deps WHERE list_id=?", id)
		if err != nil {
			return 0, 0, err
		}
		old := []source.Dep{}
		for _, r := range rs {
			old = append(old, source.Dep{Name: r.S("name"), Wants: r.S("wants"), Dev: r.B("dev")})
		}
		cs := source.Differ(old, ds)
		changed = len(cs)
		for _, x := range cs {
			if _, err := db.Insert("list_changes", Row{"list_id": id, "user_id": c.UID(), "name": x.Name, "old": x.Old, "new": x.New, "step": x.Step, "created_at": s.now()}); err != nil {
				return 0, 0, err
			}
			if x.New == "" && x.Step == "removed" {
				if err := db.Run("DELETE FROM deps WHERE list_id=? AND name=?", id, x.Name); err != nil {
					return 0, 0, err
				}
			}
		}
		if err := db.Run("UPDATE lists SET updated_at=? WHERE id=?", s.now(), id); err != nil {
			return 0, 0, err
		}
	}
	for _, d := range ds {
		if err := db.Run("INSERT INTO deps(list_id,name,wants,dev) VALUES(?,?,?,?) ON CONFLICT(list_id,name) DO UPDATE SET wants=excluded.wants,dev=excluded.dev", id, d.Name, d.Wants, d.Dev); err != nil {
			return 0, 0, err
		}
	}
	return id, changed, t.Commit()
}

func (s *service) listRoutes() {
	a := s.a
	a.Member("GET /app/lists", "viewer", func(c *ctx) error {
		ls, err := a.DB.All("SELECT l.*,(SELECT COUNT(*) FROM deps d WHERE d.list_id=l.id) AS n,(SELECT COUNT(*) FROM deps d WHERE d.list_id=l.id AND d.dev=0) AS direct FROM lists l WHERE l.workspace_id=? ORDER BY l.name", c.WSID())
		if err != nil {
			return err
		}
		return c.Render("lists", Row{"Title": "Dependencies", "Lists": ls, "Kinds": strings.Join(source.Lists, ", "), "Write": c.Can("editor")})
	})
	a.Member("POST /app/lists", "editor", func(c *ctx) error {
		file, body, err := listText(c)
		if err != nil {
			return err
		}
		id, _, err := s.putList(c, 0, line(c.F("name"), 150), file, body)
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/lists/%d", id), "The list is stored.")
	})
	a.Member("GET /app/lists/{id}", "viewer", func(c *ctx) error {
		l, err := s.listOf(c, c.ID("id"))
		if err != nil {
			return err
		}
		ds, err := a.DB.All("SELECT * FROM deps WHERE list_id=? ORDER BY dev,name LIMIT 5000", l.I("id"))
		if err != nil {
			return err
		}
		q := line(c.F("q"), 100)
		gs, err := a.DB.All("SELECT g.id,g.title,g.status,g.dep FROM studies g WHERE g.workspace_id=? AND g.dep<>'' AND "+seen+" ORDER BY g.id", append([]any{c.WSID()}, seenArgs(c)...)...)
		if err != nil {
			return err
		}
		by := map[string][]Row{}
		for _, g := range gs {
			by[g.S("dep")] = append(by[g.S("dep")], g)
		}
		shown := []Row{}
		for _, d := range ds {
			if d["Studies"] = by[d.S("name")]; hasAll(d.S("name"), q) {
				shown = append(shown, d)
			}
		}
		cs, err := a.DB.All("SELECT x.*,(SELECT d.id FROM deps d WHERE d.list_id=x.list_id AND d.name=x.name) AS dep_id FROM list_changes x WHERE x.list_id=? ORDER BY x.created_at DESC,x.id LIMIT 200", l.I("id"))
		if err != nil {
			return err
		}
		return c.Render("list", Row{"Title": l.S("name"), "L": l, "Deps": shown, "All": len(ds), "Q": q, "Changes": cs, "Write": c.Can("editor"), "Names": s.names(c.WSID())})
	})
	a.Member("POST /app/lists/{id}", "editor", func(c *ctx) error {
		l, err := s.listOf(c, c.ID("id"))
		if err != nil {
			return err
		}
		file, body, err := listText(c)
		if err != nil {
			return err
		}
		if file == "" {
			file = l.S("kind")
		}
		_, n, err := s.putList(c, l.I("id"), "", file, body)
		if err != nil {
			return err
		}
		msg := "Nothing changed."
		if n > 0 {
			msg = plural(int64(n), "difference") + " to the list before."
		}
		return c.Go(fmt.Sprintf("/app/lists/%d", l.I("id")), msg)
	})
	a.Member("POST /app/lists/{id}/delete", "manager", func(c *ctx) error {
		l, err := s.listOf(c, c.ID("id"))
		if err != nil {
			return err
		}
		if _, err := a.DB.Run("DELETE FROM lists WHERE id=?", l.I("id")); err != nil {
			return err
		}
		c.Audit("list.delete", l.S("name"))
		return c.Go("/app/lists", "The list is deleted. Investigations stay.")
	})
	a.Member("POST /app/studies/{id}/set", "editor", func(c *ctx) error {
		g, err := studyOf(a.DB, c, c.ID("id"))
		if err != nil {
			return err
		}
		if g.B("private") && c.F("sure") != "1" {
			return userErr("This investigation is closed to others, but everybody in the workspace can read a set of criteria. Tick the box if that is fine.")
		}
		if lim, ok := a.PlanOf(c.WS).Limits["sets"]; ok && lim >= 0 && a.DB.Int("SELECT COUNT(*) FROM criteria_sets WHERE workspace_id=?", c.WSID()) >= lim {
			return userErr(fmt.Sprintf("Your plan includes %d sets of criteria.", lim))
		}
		cs, err := a.DB.All("SELECT * FROM criteria WHERE study_id=? AND gone=0 ORDER BY must DESC,weight DESC,id", g.I("id"))
		if err != nil {
			return err
		}
		name := line(c.F("name"), 150)
		if name == "" || len(cs) == 0 {
			return userErr("The set needs a name and at least one criterion.")
		}
		id, err := a.DB.Insert("criteria_sets", Row{"workspace_id": c.WSID(), "created_by": c.UID(), "name": name, "purpose": "", "criteria": writeSet(cs), "created_at": s.now(), "updated_at": s.now()})
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/criteria_sets/%d", id), "The criteria are stored as a set.")
	})
}

// desk is the first page after signing in.
func (s *service) desk(c *ctx) (string, Row, error) {
	db, args := s.a.DB, append([]any{c.WSID()}, seenArgs(c)...)
	as, err := db.All("SELECT x.*,g.title,d.chosen FROM alerts x JOIN decisions d ON d.id=x.decision_id JOIN studies g ON g.id=d.study_id WHERE x.status='open' AND d.status='standing' AND g.workspace_id=? AND "+seen+" ORDER BY x.id DESC LIMIT 20", args...)
	if err != nil {
		return "", nil, err
	}
	gs, err := db.All("SELECT g.* FROM studies g WHERE g.workspace_id=? AND "+seen+" AND g.status IN ('setup','evidence') ORDER BY g.touched_at DESC,g.id DESC LIMIT 8", args...)
	if err != nil {
		return "", nil, err
	}
	for _, g := range gs {
		b, err := s.board(db, g, s.today(db, c.UID()))
		if err != nil {
			return "", nil, err
		}
		g["Rows"], g["Why"], g["Facts"] = b.rows(), b.T.Why, len(b.Facts)
		open := 0
		for _, l := range b.T.Lines {
			open += l.Missing + len(l.Open)
		}
		g["Open"] = open
	}
	ds, err := db.All("SELECT d.id,d.chosen,d.review_on,d.created_at,g.title FROM decisions d JOIN studies g ON g.id=d.study_id WHERE d.status='standing' AND g.workspace_id=? AND "+seen+" ORDER BY d.review_on LIMIT 8", args...)
	if err != nil {
		return "", nil, err
	}
	for _, d := range ds {
		d["review_say"] = sayDay(d.S("review_on"))
	}
	return "desk", Row{"Title": "Overview", "Alerts": as, "Studies": gs, "Decisions": ds, "Write": c.Can("editor")}, nil
}

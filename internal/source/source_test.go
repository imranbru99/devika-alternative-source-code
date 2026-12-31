package source

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestQuotes(t *testing.T) {
	text := "Intro. The queue keeps\n  messages for seven\u00a0days by default. It is not durable. İstanbul ẞ ends. Ȿeek İİİ the end"
	for _, q := range []string{"keeps messages for seven days", "keeps\n\tmessages   for seven days", "İstanbul ẞ ends", "the end", "İİİ the end"} {
		s, err := Find(text, q)
		if err != nil {
			t.Fatal(q, err)
		}
		if got := strings.Join(strings.Fields(text[s.From:s.To]), " "); got != strings.Join(strings.Fields(q), " ") {
			t.Fatalf("%q gives %q", q, got)
		}
	}
	for _, q := range []string{"seven hours", "urable", "eeps messages", "", "ab", "  a  "} {
		if _, err := Find(text, q); err == nil {
			t.Error("found", q)
		}
	}
	var n *NotThere
	_, err := Find("He said “Stop – now”, İzmir.", `he said "stop - now", İzmir`)
	if !errors.As(err, &n) || n.Near != "He said “Stop – now”, İzmir" {
		t.Fatal(err)
	}
	if _, err := Find("数据库很快。", "据库很"); err != nil {
		t.Error("scripts without spaces have no word borders", err)
	}
	if _, err := Find("السرعة عالية جدا", "عالية جدا"); err != nil {
		t.Error(err)
	}
	s, _ := Find(text, "durable")
	b, a := Around(text, s, 8)
	if b != "… is not " && b != "…is not " || !strings.HasPrefix(a, ".") {
		t.Fatalf("%q %q", b, a)
	}
}

func FuzzFind(f *testing.F) {
	f.Add("a b\u00a0c İ d", "b c")
	f.Add("\xff\xfeabc", "abc")
	f.Fuzz(func(t *testing.T, text, q string) {
		s, err := Find(text, q)
		if err != nil {
			return
		}
		if s.From < 0 || s.To > len(text) || s.From >= s.To {
			t.Fatal(s, len(text))
		}
		if utf8.ValidString(text) && form1(text[s.From:s.To], nil).s != form1(q, nil).s {
			t.Fatalf("%q is not %q", text[s.From:s.To], q)
		}
		Around(text, s, 5)
	})
}

func FuzzPage(f *testing.F) {
	f.Add("<html><head><title>x</title><script>a</script><p a='>'>b<br>c")
	f.Add("<a href=\"")
	f.Fuzz(func(t *testing.T, h string) {
		_, x := Page(strings.ToValidUTF8(h, "?"))
		if !utf8.ValidString(x) {
			t.Fatal("broken text")
		}
	})
}

func TestPage(t *testing.T) {
	ti, x := Page(`<!DOCTYPE html><HTML><head><meta charset=utf-8><title>Fast &amp; <b>small</b></title><style>p{}</style></head><body data-a="x>y"><nav>Menu</nav><script>alert("no")</script><p>One<br>two &lt;b&gt; 1 < 2</p><table><tr><td>a</td><td>b</td></tr></table><!-- hidden --><p>last`)
	if ti != "Fast & <b>small</b>" || x != "Menu\nOne\ntwo <b> 1 < 2\n\na b\n\nlast" {
		t.Fatalf("%q %q", ti, x)
	}
	at := time.Now()
	for _, h := range []string{strings.Repeat("<", 2_000_000), strings.Repeat("<div a='", 300_000), strings.Repeat("<svg>", 400_000), strings.Repeat("<!--", 500_000), strings.Repeat("<p>x &amp;", 300_000), "<script>" + strings.Repeat("a", 1000), strings.Repeat("<title>", 300_000), strings.Repeat("<a b='", 300_000) + ">", "<a " + strings.Repeat(" ", 3_000_000), strings.Repeat("</b", 700_000)} {
		_, _ = Page(h)
	}
	if d := time.Since(at); d > 15*time.Second {
		t.Fatal("broken pages take too long", d)
	}
}

func TestCharacterSets(t *testing.T) {
	for _, c := range []struct{ b, ct, want, name string }{
		{"caf\xe9", "text/html; charset=iso-8859-1", "café", "windows-1252"},
		{"<meta charset='shift_jis'>\x83\x65", "text/html", "テ", "shift_jis"},
		{"\xff\xfeh\x00i\x00", "text/plain", "hi", "utf-16le"},
		{"\xef\xbb\xbfgr\xc3\xbc", "text/plain; charset=latin1", "grü", "utf-8"},
		{"gr\xfc", "", "grü", "windows-1252"},
		{"<meta http-equiv=x content='text/html; charset=koi8-r'>\xd0\xd2", "text/html", "пр", "koi8-r"},
	} {
		got, name, err := Decode([]byte(c.b), c.ct)
		if err != nil || !strings.HasSuffix(got, c.want) || name != c.name {
			t.Errorf("%q %q %v", got, name, err)
		}
	}
	for _, ct := range []string{"text/html; charset=nonsense", "text/html; charset=iso-2022-cn", "text/html; charset=utf-7"} {
		if _, _, err := Decode([]byte("x"), ct); err == nil {
			t.Error("accepted", ct)
		}
	}
}

func TestLists(t *testing.T) {
	for _, c := range []struct{ name, text, kind, want string }{
		{"go.mod", "module x\nrequire a.org/b v1.2.3\nrequire (\n\tc.org/d v0.1.0 // indirect\n\te.org/f v2.0.0+incompatible\n)\nreplace z => y v1.0.0\nexclude (\n\tq.org/q v1.0.0\n)", "go.mod", "a.org/b v1.2.3,e.org/f v2.0.0+incompatible,c.org/d v0.1.0 dev"},
		{"x", `{"dependencies":{"left-pad":"^1.0.0","x":{"no":1}},"devDependencies":{"jest":"29"}}`, "package.json", "left-pad ^1.0.0,x ,jest 29 dev"},
		{"requirements-dev.txt", "# c\nDjango==4.2 ; python_version>'3'\nrequests[socks] >= 2.0, <3 # why\n-r other.txt\ngit+https://x\nflask\nhello world\n", "requirements.txt", "Django 4.2,flask ,requests >= 2.0, <3"},
		{"Cargo.toml", "[package]\nname=\"x\"\n[dependencies]\nserde = \"1.0\"\ntokio = { version = \"1.3\", features = [] }\nlocal = { path = \"..\" }\n[dev-dependencies]\nt = \"2\"", "Cargo.toml", "local ,serde 1.0,tokio 1.3,t 2 dev"},
		{"pom.xml", "<project><dependencies><dependency><groupId>g</groupId><artifactId>a</artifactId><version>1</version></dependency></dependencies></project>", "pom.xml", "g:a 1"},
	} {
		k, ds, err := ReadList(c.name, c.text)
		got := []string{}
		for _, d := range ds {
			s := d.Name + " " + d.Wants
			if d.Dev {
				s += " dev"
			}
			got = append(got, s)
		}
		if err != nil || k != c.kind || strings.Join(got, ",") != c.want {
			t.Errorf("%s: %q %v", k, strings.Join(got, ","), err)
		}
	}
	for _, s := range []string{"", "{", "{}", "<x", "[dependencies]"} {
		if _, _, err := ReadList("", s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	for _, c := range [][3]string{{"^1.2.3", "2.0.0", "major"}, {"v0.3.1", "v0.4.0", "major"}, {"1.2", "1.3", "minor"}, {"1.2.3", "1.2.9", "patch"}, {"2.0", "1.9", "back"}, {"1.0.0-rc.1", "1.0.0", "preview"}, {"main", "dev", "other"}, {"1", "1", "same"}} {
		if s := Step(c[0], c[1]); s != c[2] {
			t.Error(c, s)
		}
	}
	ch := Differ([]Dep{{"a", "1.0.0", false}, {"b", "1", false}, {"c", "1.0.0", false}}, []Dep{{"a", "1.0.1", false}, {"c", "2.0.0", false}, {"d", "1", false}})
	if len(ch) != 4 || ch[0].Name != "c" || ch[1].Step != "added" || ch[2].Step != "removed" || ch[3].Step != "patch" {
		t.Error(ch)
	}
}

func TestMetadata(t *testing.T) {
	for _, c := range [][2]string{
		{`{"name":"x","dist-tags":{"latest":"4.1.0"},"license":"MIT","time":{"4.1.0":"2026-03-01T10:00:00Z"},"repository":{"type":"git","url":"git+https://example.org/x"}}`, "Version 4.1.0,Licence MIT,Released 2026-03-01T10:00:00Z,Repository git+https://example.org/x"},
		{`{"info":{"version":"2.0","license_expression":"BSD-3-Clause"},"urls":[{"upload_time":"2026-01-02T00:00:00"}]}`, "Version 2.0,Licence BSD-3-Clause,Released 2026-01-02T00:00:00"},
		{`{"Path":"a","Version":"v1.4.0","Time":"2025-01-01T00:00:00Z"}`, "Version v1.4.0,Released 2025-01-01T00:00:00Z"},
		{`{"crate":{"max_stable_version":"1.0.2","updated_at":"2026-02-02"},"versions":[{"license":"MIT OR Apache-2.0"}]}`, "Version 1.0.2,Licence MIT OR Apache-2.0,Released 2026-02-02"},
		{`[]`, ""}, {`{"license":5}`, ""},
	} {
		got := []string{}
		for _, f := range Metadata(c[0]) {
			got = append(got, f.Field+" "+f.Value)
			if _, err := Find(c[0], f.Quote); err != nil {
				t.Error(f, err)
			}
		}
		if strings.Join(got, ",") != c[1] {
			t.Error(got)
		}
	}
}

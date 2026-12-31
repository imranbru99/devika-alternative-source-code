package source

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Dep is one line of a list of dependencies.
type Dep struct {
	Name, Wants string
	Dev         bool // only needed for development, or indirect
}

// Kinds of lists that can be read.
var Lists = []string{"go.mod", "package.json", "requirements.txt", "Cargo.toml", "composer.json", "pom.xml"}

// MostDeps is the longest list that is read.
const MostDeps = 5000

// ReadList reads a list of dependencies. The kind follows from the file name, or from the content.
func ReadList(name, text string) (string, []Dep, error) {
	kind := path.Base(strings.ReplaceAll(strings.TrimSpace(name), `\`, "/"))
	if !slices.Contains(Lists, kind) {
		t := strings.TrimSpace(text)
		switch {
		case strings.HasPrefix(kind, "requirements") && strings.HasSuffix(kind, ".txt"):
			kind = "requirements.txt"
		case strings.HasPrefix(t, "{") && strings.Contains(t, `"require"`):
			kind = "composer.json"
		case strings.HasPrefix(t, "{"):
			kind = "package.json"
		case strings.HasPrefix(t, "<"):
			kind = "pom.xml"
		case regexp.MustCompile(`(?m)^module\s+\S+`).MatchString(t):
			kind = "go.mod"
		case strings.Contains(t, "[dependencies]"):
			kind = "Cargo.toml"
		default:
			kind = "requirements.txt"
		}
	}
	var ds []Dep
	var err error
	switch kind {
	case "go.mod":
		ds = goMod(text)
	case "package.json":
		ds, err = object(text, map[string]bool{"dependencies": false, "optionalDependencies": false, "peerDependencies": false, "devDependencies": true})
	case "composer.json":
		ds, err = object(text, map[string]bool{"require": false, "require-dev": true})
	case "requirements.txt":
		ds = requirements(text)
	case "Cargo.toml":
		ds = cargo(text)
	case "pom.xml":
		ds, err = pom(text)
	}
	if err != nil {
		return kind, nil, err
	}
	seen, out := map[string]bool{}, []Dep{}
	for _, d := range ds {
		d.Name, d.Wants = clip(strings.TrimSpace(d.Name), 200), clip(strings.TrimSpace(d.Wants), 100)
		if d.Name != "" && !seen[d.Name] {
			seen[d.Name] = true
			out = append(out, d)
		}
	}
	if len(out) == 0 {
		return kind, nil, errors.New("no dependency was found. Readable are " + strings.Join(Lists, ", "))
	}
	if len(out) > MostDeps {
		return kind, nil, errors.New("the list has more than 5,000 entries")
	}
	slices.SortStableFunc(out, func(a, b Dep) int {
		if a.Dev != b.Dev {
			if a.Dev {
				return 1
			}
			return -1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return kind, out, nil
}

func goMod(t string) (out []Dep) {
	in := ""
	for l := range strings.SplitSeq(t, "\n") {
		l = strings.TrimSpace(l)
		note := ""
		if i := strings.Index(l, "//"); i >= 0 {
			l, note = strings.TrimSpace(l[:i]), l[i:]
		}
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		switch {
		case in != "" && f[0] == ")":
			in = ""
			continue
		case in == "" && len(f) == 2 && f[1] == "(":
			in = f[0]
			continue
		case in == "" && f[0] == "require":
			f = f[1:]
		case in != "require":
			continue
		}
		if len(f) >= 2 {
			out = append(out, Dep{f[0], f[1], strings.Contains(note, "indirect")})
		}
	}
	return
}

func object(t string, parts map[string]bool) ([]Dep, error) {
	var all map[string]json.RawMessage
	if json.Unmarshal([]byte(t), &all) != nil {
		return nil, errors.New("this is not a complete JSON file")
	}
	out := []Dep{}
	for _, dev := range []bool{false, true} {
		for k, d := range parts {
			if d != dev {
				continue
			}
			m := map[string]any{}
			_ = json.Unmarshal(all[k], &m)
			for n, v := range m {
				s, _ := v.(string)
				out = append(out, Dep{n, s, dev})
			}
		}
	}
	return out, nil
}

var reqRe = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*)\s*(?:\[[^\]]*\])?\s*([=<>!~][^;#]*)?`)

func requirements(t string) (out []Dep) {
	for l := range strings.SplitSeq(t, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || l[0] == '#' || l[0] == '-' || strings.Contains(l, "://") {
			continue
		}
		if m := reqRe.FindStringSubmatch(l); m != nil && (m[2] != "" || strings.TrimSpace(m[0]) == strings.TrimSpace(strings.SplitN(strings.SplitN(l, "#", 2)[0], ";", 2)[0])) {
			out = append(out, Dep{m[1], strings.TrimPrefix(strings.TrimSpace(m[2]), "=="), false})
		}
	}
	return
}

var cargoRe = regexp.MustCompile(`^"?([A-Za-z0-9_-]+)"?\s*=\s*(?:"([^"]*)"|\{.*?version\s*=\s*"([^"]*)".*\}|\{.*\})`)

func cargo(t string) (out []Dep) {
	sec := ""
	for l := range strings.SplitSeq(t, "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "[") {
			sec = strings.Trim(l, "[] ")
			continue
		}
		if sec != "dependencies" && sec != "dev-dependencies" && sec != "build-dependencies" && sec != "workspace.dependencies" {
			continue
		}
		if m := cargoRe.FindStringSubmatch(l); m != nil {
			out = append(out, Dep{m[1], m[2] + m[3], strings.HasPrefix(sec, "dev")})
		}
	}
	return
}

func pom(t string) ([]Dep, error) {
	var p struct {
		Deps []struct {
			Group    string `xml:"groupId"`
			Artifact string `xml:"artifactId"`
			Version  string `xml:"version"`
			Scope    string `xml:"scope"`
		} `xml:"dependencies>dependency"`
	}
	if xml.Unmarshal([]byte(t), &p) != nil {
		return nil, errors.New("this is not a complete XML file")
	}
	out := []Dep{}
	for _, d := range p.Deps {
		out = append(out, Dep{d.Group + ":" + d.Artifact, d.Version, d.Scope == "test"})
	}
	return out, nil
}

var verRe = regexp.MustCompile(`(\d{1,9})(?:\.(\d{1,9}))?(?:\.(\d{1,9}))?(?:[-.]?((?:alpha|beta|rc|pre|dev|a|b)[0-9A-Za-z.-]*))?`)

func version(s string) ([3]int, string, bool) {
	m := verRe.FindStringSubmatch(s)
	v := [3]int{}
	if m == nil {
		return v, "", false
	}
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, m[4], true
}

// Step names the difference between two versions: major, minor, patch, preview, back, same or other.
func Step(old, now string) string {
	if old == now {
		return "same"
	}
	a, pa, ok1 := version(old)
	b, pb, ok2 := version(now)
	if !ok1 || !ok2 {
		return "other"
	}
	for i, n := range []string{"major", "minor", "patch"} {
		if a[i] == b[i] {
			continue
		}
		if b[i] < a[i] {
			return "back"
		}
		if n == "minor" && a[0] == 0 {
			return "major" // before 1.0 every second number may break something
		}
		return n
	}
	if pa != pb {
		return "preview"
	}
	return "other"
}

// Change is one difference between two lists.
type Change struct{ Name, Old, New, Step string }

// Differ compares two lists: added and removed entries and changed versions, the riskiest first.
func Differ(old, now []Dep) []Change {
	a, out := map[string]Dep{}, []Change{}
	for _, d := range old {
		a[d.Name] = d
	}
	for _, d := range now {
		o, ok := a[d.Name]
		delete(a, d.Name)
		if !ok {
			out = append(out, Change{d.Name, "", d.Wants, "added"})
		} else if o.Wants != d.Wants {
			out = append(out, Change{d.Name, o.Wants, d.Wants, Step(o.Wants, d.Wants)})
		}
	}
	for _, d := range a {
		out = append(out, Change{d.Name, d.Wants, "", "removed"})
	}
	rank := []string{"major", "back", "added", "removed", "other", "preview", "minor", "patch"}
	slices.SortFunc(out, func(x, y Change) int {
		if d := slices.Index(rank, x.Step) - slices.Index(rank, y.Step); d != 0 {
			return d
		}
		return strings.Compare(x.Name, y.Name)
	})
	return out
}

// Found is one statement in package metadata, with the passage that says it.
type Found struct{ Field, Value, Quote string }

// Metadata reads what a package registry or a tool says about one package: npm, PyPI, crates.io, "go list -m -json" or a
// package.json. Only statements with their exact passage are returned.
func Metadata(t string) []Found {
	var v map[string]any
	if json.Unmarshal([]byte(t), &v) != nil {
		return nil
	}
	get := func(ks ...string) string {
		var x any = v
		for _, k := range ks {
			switch m := x.(type) {
			case map[string]any:
				x = m[k]
			case []any:
				if len(m) == 0 {
					return ""
				}
				x = m[0]
			default:
				return ""
			}
		}
		s, _ := x.(string)
		return strings.TrimSpace(s)
	}
	out := []Found{}
	add := func(field, key, val string) bool {
		if val == "" || len(val) > 200 {
			return false
		}
		b, _ := json.Marshal(val)
		re := regexp.MustCompile(regexp.QuoteMeta(`"`+key+`"`) + `\s*:\s*` + regexp.QuoteMeta(string(b)))
		q := re.FindString(t)
		if q == "" {
			return false
		}
		if _, err := Find(t, q); err != nil {
			return false
		}
		out = append(out, Found{field, val, q})
		return true
	}
	latest := get("dist-tags", "latest")
	_ = add("Version", "latest", latest) || add("Version", "version", get("info", "version")) || add("Version", "max_stable_version", get("crate", "max_stable_version")) || add("Version", "Version", get("Version")) || add("Version", "version", get("version"))
	_ = add("Licence", "license", get("license")) || add("Licence", "license_expression", get("info", "license_expression")) || add("Licence", "license", get("info", "license")) || add("Licence", "license", get("versions", "0", "license")) || add("Licence", "type", get("license", "type"))
	_ = latest != "" && add("Released", latest, get("time", latest)) || add("Released", "upload_time", get("urls", "0", "upload_time")) || add("Released", "updated_at", get("crate", "updated_at")) || add("Released", "Time", get("Time"))
	_ = add("Repository", "repository", get("repository")) || add("Repository", "url", get("repository", "url")) || add("Repository", "repository", get("crate", "repository"))
	return out
}

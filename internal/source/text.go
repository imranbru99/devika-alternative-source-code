// Package source reads material: pages, files, lists of dependencies and package metadata. Everything it returns is
// data. Nothing in it is ever run.
package source

import (
	"bytes"
	"errors"
	"html"
	"mime"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/htmlindex"
)

// MostText is the longest text that is kept from one source.
const MostText = 600_000

var metaRe = regexp.MustCompile(`(?i)<meta[^>]{0,200}charset\s*=\s*["']?\s*([a-z0-9_:.-]{2,40})`)

// Decode turns the bytes of a page into UTF-8. It follows the byte order mark, then the header, then the page itself.
func Decode(b []byte, contentType string) (string, string, error) {
	name := ""
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		b, name = b[3:], "utf-8"
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		name = "utf-16le"
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		name = "utf-16be"
	}
	if name == "" {
		if _, p, err := mime.ParseMediaType(contentType); err == nil {
			name = p["charset"]
		}
	}
	if name == "" {
		if m := metaRe.FindSubmatch(b[:min(len(b), 4096)]); m != nil {
			name = string(m[1])
			if strings.HasPrefix(strings.ToLower(name), "utf-16") {
				name = "utf-8" // a page that can be read this far is not UTF-16
			}
		}
	}
	if name == "" {
		name = "utf-8"
		if !utf8.Valid(b) {
			name = "windows-1252"
		}
	}
	e, err := htmlindex.Get(name)
	if err != nil {
		return "", "", errors.New("the page uses a character set that is not known: " + clip(name, 40))
	}
	name, _ = htmlindex.Name(e)
	if name == "replacement" || e == encoding.Replacement {
		return "", "", errors.New("the page uses a character set that cannot be read safely")
	}
	if name == "utf-8" {
		return strings.ToValidUTF8(string(b), "\uFFFD"), name, nil
	}
	out, err := e.NewDecoder().Bytes(b)
	if err != nil {
		return "", "", errors.New("the characters of the page could not be read")
	}
	return strings.TrimPrefix(strings.ToValidUTF8(string(out), "\uFFFD"), "\uFEFF"), name, nil
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

var (
	hidden = map[string]bool{"script": true, "style": true, "noscript": true, "template": true, "svg": true, "iframe": true, "textarea": true, "select": true, "object": true, "math": true, "head": true}
	blocks = map[string]bool{"p": true, "div": true, "br": true, "li": true, "ul": true, "ol": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true, "tr": true, "table": true, "section": true, "article": true, "pre": true, "blockquote": true, "dt": true, "dd": true, "hr": true, "header": true, "footer": true, "nav": true, "main": true, "aside": true, "figure": true, "figcaption": true, "form": true, "option": true, "summary": true, "details": true}
)

// fold lowers ASCII letters only, so that positions stay the same.
func fold(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// Page returns the title and the readable text of an HTML page. It runs once over the text, whatever is broken in it.
func Page(h string) (title, text string) {
	low := fold(h)
	var b strings.Builder
	name := func(at int) (string, int) {
		j := at
		for j < len(low) && (low[j] >= 'a' && low[j] <= 'z' || low[j] >= '0' && low[j] <= '9') {
			j++
		}
		return low[at:j], j
	}
	// gone remembers what does not occur any more, so that a broken page is not searched to its end again and again
	gone := map[string]bool{}
	ahead := func(from int, what string) int {
		if gone[what] {
			return -1
		}
		k := strings.Index(low[from:], what)
		if k < 0 {
			gone[what] = true
			return -1
		}
		return from + k
	}
	// end finds the end of a tag and jumps over quoted values
	end := func(start int) int {
		q, last := byte(0), byte(0)
		for j := start; j < len(h) && j-start < 4000; j++ {
			c := h[j]
			switch {
			case q != 0:
				if c == q {
					q = 0
				}
			case (c == '"' || c == '\'') && last == '=':
				q = c
			case c == '>':
				return j + 1
			}
			if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
				last = c
			}
		}
		if k := ahead(start, ">"); k >= 0 {
			return k + 1
		}
		return len(h)
	}
	for i := 0; i < len(h); {
		k := strings.IndexByte(h[i:], '<')
		if k < 0 {
			b.WriteString(html.UnescapeString(h[i:]))
			break
		}
		b.WriteString(html.UnescapeString(h[i : i+k]))
		i += k
		switch {
		case strings.HasPrefix(h[i:], "<!--"):
			if e := ahead(i+4, "-->"); e >= 0 {
				i = e + 3
			} else {
				i = len(h)
			}
		case i+1 < len(h) && (h[i+1] == '!' || h[i+1] == '?'):
			i = end(i + 2)
		case i+1 < len(h) && h[i+1] == '/':
			n, j := name(i + 2)
			if blocks[n] {
				b.WriteByte('\n')
			} else if n == "td" || n == "th" {
				b.WriteByte('\t')
			}
			i = end(j)
		default:
			n, j := name(i + 1)
			if n == "" {
				b.WriteByte('<')
				i++
				continue
			}
			i = end(j)
			if n == "title" && title == "" {
				if e := ahead(i, "</title"); e >= 0 {
					title = clip(strings.Join(strings.Fields(html.UnescapeString(h[i:e])), " "), 300)
					i = e
				}
				continue
			}
			if n == "head" {
				continue // its parts are left out one by one, because </head> may be missing
			}
			if hidden[n] && !strings.HasSuffix(h[:i], "/>") {
				if e := ahead(i, "</"+n); e >= 0 {
					i = end(e)
				} else if n == "script" || n == "style" {
					i = len(h)
				}
				continue
			}
			if blocks[n] {
				b.WriteByte('\n')
			}
		}
	}
	return title, Tidy(b.String())
}

// Tidy removes control characters and empty lines and shortens rows of spaces. It never changes a word.
func Tidy(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	var b strings.Builder
	blank := 0
	for l := range strings.SplitSeq(s, "\n") {
		var o strings.Builder
		gap := false
		for _, r := range l {
			switch {
			case unicode.IsSpace(r):
				gap = true
			case unicode.IsControl(r) || bidi(r):
			default:
				if gap && o.Len() > 0 {
					o.WriteByte(' ')
				}
				gap = false
				o.WriteRune(r)
			}
		}
		if o.Len() == 0 {
			blank++
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
			if blank > 1 {
				b.WriteByte('\n')
			}
		}
		blank = 0
		b.WriteString(o.String())
		if b.Len() > MostText {
			t := b.String()[:MostText]
			return strings.ToValidUTF8(t, "")
		}
	}
	return b.String()
}

// Plain cleans a text file and keeps its lines and its indentation.
func Plain(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\r\n", "\n"), "\r", "\n")
	s = strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) || bidi(r) {
			return -1
		}
		return r
	}, s)
	if len(s) > MostText {
		s = strings.ToValidUTF8(s[:MostText], "")
	}
	return strings.Trim(s, "\n")
}

// bidi reports marks that can make a text look different from what it says.
func bidi(r rune) bool { return r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069 }

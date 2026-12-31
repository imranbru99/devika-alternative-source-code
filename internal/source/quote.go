package source

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Spot is a passage in a text, given in bytes.
type Spot struct{ From, To int }

// NotThere says that a quotation is not in the text. Near holds the passage that comes closest, if there is one.
type NotThere struct{ Near string }

func (e *NotThere) Error() string {
	if e.Near != "" {
		return "The source says it with other characters: “" + e.Near + "”. Copy it as it stands there."
	}
	return "These words are not in the source. A quotation has to be there word for word."
}

type form struct {
	src string // the original
	s   string
	at  []int // the position in the original for every byte of s, and one more for the end
}

// form1 joins every row of white space to one space and leaves out marks nobody sees. turn may replace a character.
func form1(t string, turn func(rune) rune) form {
	var b strings.Builder
	f, gap := form{src: t}, -1
	put := func(r rune, from int) {
		n := b.Len()
		b.WriteRune(r)
		for range b.Len() - n {
			f.at = append(f.at, from)
		}
	}
	for i, r := range t {
		switch {
		case unicode.IsSpace(r):
			if gap < 0 {
				gap = i
			}
		case r == 0x200B || r == 0x00AD || r == 0xFEFF:
		default:
			if gap >= 0 && b.Len() > 0 {
				put(' ', gap)
			}
			gap = -1
			if turn != nil {
				r = turn(r)
			}
			put(r, i)
		}
	}
	f.at = append(f.at, len(t))
	f.s = b.String()
	return f
}

// alike maps characters that are often exchanged when a text is typed again.
func alike(r rune) rune {
	switch r {
	case '“', '”', '„', '«', '»', '‟':
		return '"'
	case '‘', '’', '‚', '`', '´':
		return '\''
	case '–', '—', '‐', '‑', '−':
		return '-'
	}
	least := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		least = min(least, f)
	}
	return least
}

// spaced reports characters of scripts that part their words by spaces.
func spaced(r rune) bool {
	return unicode.IsDigit(r) || unicode.IsLetter(r) && unicode.In(r, unicode.Latin, unicode.Greek, unicode.Cyrillic, unicode.Arabic, unicode.Hebrew, unicode.Armenian, unicode.Georgian, unicode.Devanagari, unicode.Bengali, unicode.Hangul)
}

func search(t, q form) (Spot, bool) {
	first, _ := utf8.DecodeRuneInString(q.s)
	last, _ := utf8.DecodeLastRuneInString(q.s)
	for i := 0; i <= len(t.s)-len(q.s); {
		k := strings.Index(t.s[i:], q.s)
		if k < 0 {
			return Spot{}, false
		}
		a := i + k
		z := a + len(q.s)
		before, _ := utf8.DecodeLastRuneInString(t.s[:a])
		after, _ := utf8.DecodeRuneInString(t.s[z:])
		if !(a > 0 && spaced(before) && spaced(first)) && !(z < len(t.s) && spaced(after) && spaced(last)) {
			// the end is where the last character ends in the original
			_, size := utf8.DecodeLastRuneInString(t.s[:z])
			from := t.at[z-size]
			return Spot{t.at[a], from + runeLen(t, z-size)}, true
		}
		_, w := utf8.DecodeRuneInString(t.s[a:])
		i = a + w
	}
	return Spot{}, false
}

// runeLen returns the length of the original character at position k. A turned character can have another length.
func runeLen(t form, k int) int {
	_, n := utf8.DecodeRuneInString(t.src[t.at[k]:])
	return n
}

// Find looks for a quotation word for word. Only the width of white space may differ.
func Find(text, quote string) (Spot, error) {
	q := form1(quote, nil)
	if utf8.RuneCountInString(q.s) < 3 {
		return Spot{}, errors.New("quote at least three characters")
	}
	if len(q.s) > 4000 {
		return Spot{}, errors.New("the quotation is too long, quote the sentence that matters")
	}
	if s, ok := search(form1(text, nil), q); ok {
		return s, nil
	}
	if s, ok := search(form1(text, alike), form1(quote, alike)); ok {
		return Spot{}, &NotThere{Near: clip(strings.Join(strings.Fields(text[s.From:s.To]), " "), 400)}
	}
	return Spot{}, &NotThere{}
}

// Around returns the words before and after a passage, so that a missing “not” is seen.
func Around(text string, s Spot, n int) (string, string) {
	if s.From < 0 || s.To > len(text) || s.From > s.To {
		return "", ""
	}
	b := []rune(text[max(0, s.From-4*n):s.From])
	a := []rune(text[s.To:min(len(text), s.To+4*n)])
	pre, post := "", ""
	if len(b) > n {
		b, pre = b[len(b)-n:], "…"
	} else if s.From > 4*n {
		pre = "…"
	}
	if len(a) > n {
		a, post = a[:n], "…"
	}
	return pre + strings.ToValidUTF8(string(b), ""), strings.ToValidUTF8(string(a), "") + post
}

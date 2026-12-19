// @file words.go
// @description The household's words for dates, lists of names and weekdays, used by ask texts and prepared mails ("Friday 20 November", "Nina and Tim", "Tuesdays and Thursdays").
// Used by: asks.go, rules.go, sick.go, gaps.go, mailtext.go.
package care

import (
	"strings"
	"time"

	"harbour/internal/care/model"
)

// dateWords is "Friday 20 November".
func dateWords(d model.Date) string {
	t := d.Day()
	if t.IsZero() {
		return string(d)
	}
	return t.Weekday().String() + " " + itoa(t.Day()) + " " + t.Month().String()
}

// dayMonth is "4 January".
func dayMonth(d model.Date) string {
	t := d.Day()
	if t.IsZero() {
		return string(d)
	}
	return itoa(t.Day()) + " " + t.Month().String()
}

// weekdayName is "Tuesday" for 2.
func weekdayName(wd int) string {
	if wd < 1 || wd > 7 {
		return ""
	}
	return time.Weekday(wd % 7).String()
}

// weekdaysWords is "Tuesdays and Thursdays".
func weekdaysWords(wds []int) string {
	names := make([]string, 0, len(wds))
	for _, wd := range wds {
		names = append(names, weekdayName(wd)+"s")
	}
	return andList(names)
}

// andList is "a", "a and b", "a, b and c".
func andList(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// names is "Nina and Tim" for child ids, by their short names.
func (w *World) names(ids []string) string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, w.name(id))
	}
	return andList(out)
}

func (w *World) name(id string) string {
	if r := w.Person[id]; r != nil {
		return shortName(r.GetString("name"))
	}
	if c, ok := w.Contacts[id]; ok {
		return c.Short
	}
	return ""
}

func (w *World) fullName(id string) string {
	if r := w.Person[id]; r != nil {
		return r.GetString("name")
	}
	if c, ok := w.Contacts[id]; ok {
		return c.Name
	}
	return ""
}

func (w *World) placeName(id string) string {
	for _, p := range w.In.Places {
		if p.ID == id {
			return p.Name
		}
	}
	return ""
}

// withArticle puts "the" before a place's name in a sentence ("from the Pre-school group"), unless the name carries its
// own article (De Rozenhoek, Het Speelhoek, The Harbour School).
func withArticle(name string) string {
	f := strings.Fields(strings.ToLower(name))
	if len(f) > 0 && (f[0] == "the" || f[0] == "de" || f[0] == "het") {
		return name
	}
	return "the " + name
}

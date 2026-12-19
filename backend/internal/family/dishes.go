// @file dishes.go
// @description GET /api/family/dishes: the dishes the household has planned before, for Plan dinner's suggestions. Dish names only.
// Used by: routes.go.
//
// `meals` holds one row a day, so the rows are read once with a bound-parameter query and grouped in Go: SQLite's lower()
// folds only ASCII, and a household's dishes are not. A query matches the start of any word of the dish.
package family

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// Dish is one suggestion.
type Dish struct {
	Dish  string `json:"dish"`
	Last  string `json:"last"`
	Times int    `json:"times"`
}

// DefaultDishLimit and MaxDishLimit bound the number of suggestions.
const (
	DefaultDishLimit = 8
	MaxDishLimit     = 20
)

// Dishes lists the dishes matching q, most often made first, then most recently, then by name.
func (s *Service) Dishes(ctx context.Context, q string, limit int) ([]Dish, error) {
	if limit < 1 || limit > MaxDishLimit {
		return nil, &fieldError{"limit", fmt.Sprintf("must be 1 to %d", MaxDishLimit)}
	}
	var rows []struct {
		Dish string `db:"dish"`
		Date string `db:"date"`
	}
	err := s.app.DB().NewQuery("SELECT dish, date FROM meals WHERE dish IS NOT NULL AND TRIM(dish) != '' ORDER BY date").All(&rows)
	if err != nil {
		return nil, fmt.Errorf("read dishes: %w", err)
	}
	// Rows come oldest first, so the last spelling seen for a dish is the newest.
	byKey := map[string]*Dish{}
	var keys []string
	for _, r := range rows {
		name := strings.TrimSpace(r.Dish)
		key := strings.ToLower(name)
		a, ok := byKey[key]
		if !ok {
			a = &Dish{}
			byKey[key] = a
			keys = append(keys, key)
		}
		a.Dish, a.Last = name, r.Date
		a.Times++
	}
	prefix := strings.ToLower(strings.TrimSpace(q))
	out := []Dish{}
	for _, k := range keys {
		if prefix == "" || wordPrefix(k, prefix) {
			out = append(out, *byKey[k])
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Times != b.Times {
			return a.Times > b.Times
		}
		if a.Last != b.Last {
			return a.Last > b.Last
		}
		return strings.ToLower(a.Dish) < strings.ToLower(b.Dish)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// wordPrefix says whether prefix starts the dish or any of its words.
func wordPrefix(dish, prefix string) bool {
	if strings.HasPrefix(dish, prefix) {
		return true
	}
	words := strings.FieldsFunc(dish, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, w := range words {
		if strings.HasPrefix(w, prefix) {
			return true
		}
	}
	return false
}

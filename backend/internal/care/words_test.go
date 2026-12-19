// @file words_test.go
// @description The article a place's name gets in a sentence ("from the Pre-school group"), none when the name has its own.
// Used by: go test.
package care

import "testing"

func TestWithArticleAddsTheOnlyWhenTheNameHasNone(t *testing.T) {
	for name, want := range map[string]string{
		"Pre-school group":   "the Pre-school group",
		"De Rozenhoek":       "De Rozenhoek",
		"Het Speelhoek":      "Het Speelhoek",
		"the Harbour School": "the Harbour School",
		"Berkhof":            "the Berkhof",
		"Dehaan School":      "the Dehaan School",
	} {
		if got := withArticle(name); got != want {
			t.Errorf("withArticle(%q) = %q, want %q", name, got, want)
		}
	}
}

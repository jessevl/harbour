// @file free_lang_test.go
// @description Free times are written in the language of the draft named by `draft=<id>` (its subject and text), unless `lang` says otherwise, and in English for a draft that is not Dutch or not found.
// Used by: go test.
package mail_test

import (
	"fmt"
	"strings"
	"testing"
)

func TestFreeTimesFollowTheDraftsLanguage(t *testing.T) {
	c := newComposeE2E(t)
	orig := c.messageIDOf("Play date Saturday?")
	d := c.must("POST", "/api/mail/drafts", `{"kind":"reply","replyTo":"`+orig+`"}`)
	id := d["id"].(string)
	text := "Hallo Wil,\n\nHet is goed, wij komen graag zaterdag en we nemen de kinderen mee. Het is een leuk idee voor de middag.\n\nJelle"
	c.must("PUT", "/api/mail/drafts/"+id, fmt.Sprintf(`{"account":%q,"subject":"Re: Speelafspraak zaterdag","body":{"text":%q},"version":%v}`, d["account"], text, d["version"]))

	base := "/api/mail/free?from=2026-11-10&days=1&minutes=60"
	if got, _ := c.must("GET", base+"&draft="+id, "")["text"].(string); !strings.HasPrefix(got, "Ik ben vrij op dinsdag") {
		t.Errorf("Dutch draft: %q", got)
	}
	if got, _ := c.must("GET", base+"&draft="+id+"&lang=en", "")["text"].(string); !strings.HasPrefix(got, "I'm free on Tuesday") {
		t.Errorf("lang wins over the draft: %q", got)
	}
	if got, _ := c.must("GET", base+"&draft=missing", "")["text"].(string); !strings.HasPrefix(got, "I'm free on Tuesday") {
		t.Errorf("unknown draft: %q", got)
	}
}

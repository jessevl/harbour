// @file bodyterms.go
// @description Search over cached bodies without storing their words: a body's words (Unicode letters and digits, lower case, accents removed, 2 to 40 characters) are hashed with HMAC-SHA256 under a key derived from secret.key, cut to 12 bytes, and kept as hex in `mail_body_terms`. A query's words are hashed the same way, so body search matches whole words, not prefixes.
// Used by: cache.go (written and removed with a cache entry), search.go (matching).
//
// The table holds hashes only: with the data directory but not secret.key, no word of any mail can be read back, and
// with both, a hash still cannot be turned into text without guessing the word.
package mail

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"golang.org/x/text/unicode/norm"
)

const termPurpose = "mail-body-terms"

// tokenize splits text into the distinct searchable words.
func tokenize(text string) []string {
	seen := map[string]bool{}
	var out []string
	var b strings.Builder
	flush := func() {
		if n := b.Len(); n >= 2 && n <= 40 {
			w := b.String()
			if !seen[w] {
				seen[w] = true
				out = append(out, w)
			}
		}
		b.Reset()
	}
	for _, r := range norm.NFD.String(strings.ToLower(text)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			flush()
		}
	}
	flush()
	return out
}

// termHash is the keyed hash of one word.
func (s *Service) termHash(key []byte, word string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(word))
	return hex.EncodeToString(m.Sum(nil)[:12])
}

func (s *Service) termKey() ([]byte, error) {
	box, err := s.box()
	if err != nil {
		return nil, err
	}
	return box.Derive(termPurpose), nil
}

// writeTerms replaces the hashed words of a message.
func (s *Service) writeTerms(messageID, text string) error {
	key, err := s.termKey()
	if err != nil {
		return err
	}
	words := tokenize(text)
	return s.app.RunInTransaction(func(tx core.App) error {
		if _, err := tx.DB().NewQuery("DELETE FROM mail_body_terms WHERE message = {:m}").Bind(dbx.Params{"m": messageID}).Execute(); err != nil {
			return fmt.Errorf("clear terms of %s: %w", messageID, err)
		}
		for i := 0; i < len(words); i += 200 {
			end := min(i+200, len(words))
			var sb strings.Builder
			p := dbx.Params{"m": messageID}
			sb.WriteString("INSERT OR IGNORE INTO mail_body_terms (term, message) VALUES ")
			for j, w := range words[i:end] {
				if j > 0 {
					sb.WriteByte(',')
				}
				k := fmt.Sprintf("t%d", j)
				sb.WriteString("({:" + k + "}, {:m})")
				p[k] = s.termHash(key, w)
			}
			if _, err := tx.DB().NewQuery(sb.String()).Bind(p).Execute(); err != nil {
				return fmt.Errorf("write terms of %s: %w", messageID, err)
			}
		}
		return nil
	})
}

// messagesWithWords returns the ids of cached messages (from the given accounts) whose body holds every word of the
// query. Words shorter than two characters are ignored.
func (s *Service) messagesWithWords(query string, limit int) ([]string, error) {
	words := tokenize(query)
	if len(words) == 0 {
		return nil, nil
	}
	key, err := s.termKey()
	if err != nil {
		return nil, err
	}
	p := dbx.Params{"n": len(words), "limit": limit}
	var terms []string
	for i, w := range words {
		k := fmt.Sprintf("t%d", i)
		terms = append(terms, "{:"+k+"}")
		p[k] = s.termHash(key, w)
	}
	var ids []string
	err = s.app.DB().NewQuery(`SELECT t.message FROM mail_body_terms t
		JOIN mail_messages m ON m.id = t.message
		WHERE t.term IN (` + strings.Join(terms, ",") + `)
		GROUP BY t.message HAVING COUNT(*) = {:n} ORDER BY MAX(m.date) DESC LIMIT {:limit}`).Bind(p).Column(&ids)
	if err != nil {
		return nil, fmt.Errorf("search body terms: %w", err)
	}
	return ids, nil
}

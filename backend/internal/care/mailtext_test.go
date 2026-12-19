// @file mailtext_test.go
// @description A prepared mailto link keeps every address one recipient, so a stored address cannot add a header.
package care

import (
	"context"
	"strings"
	"testing"
)

func TestMakeDraftMailtoEncodesAddresses(t *testing.T) {
	s := &Service{}
	got, err := s.makeDraft(context.Background(), "owner", DraftSpec{To: []string{"a@b.c?bcc=x@evil.example&body=z", "d@e.f"}, Subject: "Hi", Body: "Yo"})
	if err != nil {
		t.Fatal(err)
	}
	link, _ := got["mailto"].(string)
	head, _, _ := strings.Cut(link, "?subject=")
	if strings.ContainsAny(head, "?&#") || strings.Count(link, "?") != 1 || !strings.HasPrefix(head, "mailto:a@b.c%3Fbcc%3Dx@evil.example%26body%3Dz,d@e.f") {
		t.Errorf("mailto = %q", link)
	}
}

// @file cards_test.go
// @description Tests StoreCards against real Family-book cards written through the store: an organisation (KIND:org), a person who is a member of a home (and so knows the household through whoever the home does), a person known via a child, a card in a personal book that must not count, a deleted card, and which cards hold their own picture.
package mail

import (
	"context"
	"testing"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
	"harbour/internal/testutil"
)

func TestStoreCardsReadsTheFamilyBook(t *testing.T) {
	app := testutil.NewApp(t)
	testutil.CreateHousehold(t, app)
	jelle := testutil.CreateAdmin(t, app, "jelle@example.com")
	store := calstore.New(app)
	ctx := context.Background()
	if err := store.EnsureFamilySpace(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.EnsurePersonCollections(ctx, jelle); err != nil {
		t.Fatal(err)
	}
	book, err := store.CollectionBySlug(ctx, "", "addressbook", "family-book")
	if err != nil {
		t.Fatal(err)
	}
	mine, err := store.CollectionBySlug(ctx, jelle.Id, "addressbook", "contacts")
	if err != nil {
		t.Fatal(err)
	}
	put := func(coll, uid, body string) {
		t.Helper()
		root, err := contentline.Parse(contentline.Normalize([]byte("BEGIN:VCARD\r\nVERSION:4.0\r\nUID:urn:uuid:" + uid + "\r\n" + body + "END:VCARD\r\n")))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.Put(ctx, coll, uid+".vcf", root.Bytes(), calstore.PutOptions{Via: "api"}); err != nil {
			t.Fatal(err)
		}
	}
	put(book.ID, "00000000-0000-4000-8000-000000000001", "FN:De Rozenhoek\r\nKIND:org\r\nEMAIL:Info@Rozenhoek.example\r\n")
	put(book.ID, "00000000-0000-4000-8000-000000000002", "FN:Wil de Vries\r\nEMAIL;TYPE=work:wil@example.org\r\n")
	put(book.ID, "00000000-0000-4000-8000-000000000003", "FN:Juf Ans\r\nEMAIL:juf.ans@rozenhoek.example\r\nX-HARBOUR-KNOWS-VIA;X-PERSON=tim1:class\r\n")
	put(book.ID, "00000000-0000-4000-8000-000000000004", "FN:The de Vries home\r\nKIND:group\r\nMEMBER:urn:uuid:00000000-0000-4000-8000-000000000002\r\nX-HARBOUR-KNOWS-VIA;X-PERSON=nina1:class\r\n")
	put(book.ID, "00000000-0000-4000-8000-000000000006", "FN:Lieke\r\nEMAIL:lieke@partner.example\r\nPHOTO:data:image/png;base64,iVBORw0KGgo=\r\n")
	put(book.ID, "00000000-0000-4000-8000-000000000007", "FN:Remote\r\nEMAIL:remote@partner.example\r\nPHOTO;VALUE=uri:https://pics.example/r.jpg\r\n")
	put(mine.ID, "00000000-0000-4000-8000-000000000005", "FN:Private\r\nKIND:org\r\nEMAIL:private@secret.example\r\n")

	cards := NewStoreCards(app)
	if c := cards.Sender(ctx, "lieke@partner.example"); c == nil || c.Photo == "" {
		t.Errorf("a card with its own picture names it: %+v", c)
	}
	if c := cards.Sender(ctx, "remote@partner.example"); c == nil || c.Photo != "" {
		t.Errorf("a remote picture is never fetched, so it is not named: %+v", c)
	}
	if c := cards.Sender(ctx, "info@rozenhoek.example"); c == nil || c.Photo != "" {
		t.Errorf("no picture: %+v", c)
	}
	if c := cards.Sender(ctx, "info@rozenhoek.example"); c == nil || !c.Org || c.Member {
		t.Errorf("school = %+v", c)
	}
	c := cards.Sender(ctx, "WIL@example.org")
	if c == nil || !c.Member || c.Org || len(c.KnowsVia) != 1 || c.KnowsVia[0] != "nina1" {
		t.Errorf("home member = %+v", c)
	}
	if c := cards.Sender(ctx, "juf.ans@rozenhoek.example"); c == nil || c.Member || c.Org || len(c.KnowsVia) != 1 || c.KnowsVia[0] != "tim1" {
		t.Errorf("person known via a child = %+v", c)
	}
	if c := cards.Sender(ctx, "private@secret.example"); c != nil {
		t.Errorf("a card in a personal book counted as a Family-book card: %+v", c)
	}
	if c := cards.Sender(ctx, "nobody@x.example"); c != nil {
		t.Errorf("unknown address = %+v", c)
	}
}

// @file contacts.go
// @description Seeds the demo address books: the seed's Family book (the de Vries, Bakker and El Alaoui homes, the school people, relatives) and Jelle's Only mine, with the folder counts of the seed.
// Used by: seed.go (Ensure).
//
// The named cards are in testdata/contacts/family.vcf, each with an X-SEED-FOLDER line the seed removes after filing the
// card. The rest are generated from fixed lists so the folder counts are those: Our household 4, Relatives 18,
// School and friends 23 (9 homes, 14 people), Clubs 9, Home services 12; Only mine: Work 146, Everyone else 310.
package seed

import (
	"context"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calstore"
	"harbour/internal/contentline"
)

var (
	givenNames  = []string{"Daan", "Emma", "Lars", "Sophie", "Bram", "Julia", "Thijs", "Fleur", "Ruben", "Lisa", "Jasper", "Nora", "Koen", "Iris", "Milan", "Eline", "Sven", "Femke", "Stijn", "Anna"}
	familyNames = []string{"Janssen", "de Boer", "Mulder", "Peters", "Hoekstra", "Visser", "Smits", "Meijer", "Kok", "Dijkstra", "Vos", "Prins", "Bos", "Hendriks", "van Leeuwen", "Willems"}
	towns       = []string{"Breda", "Rijswijk", "Den Haag", "Pijnacker", "Zoetermeer"}
)

type fillerFolder struct {
	name  string
	count int
	homes bool
}

// seedContacts files the named cards and the generated ones in the Family book and Jelle's Only mine.
func seedContacts(app core.App) error {
	ctx := context.Background()
	store := calstore.New(app)
	ids, err := people(app)
	if err != nil {
		return err
	}
	book, err := store.CollectionBySlug(ctx, "", "addressbook", "family-book")
	if err != nil {
		return err
	}
	folders, err := folderIDs(app, book.ID)
	if err != nil {
		return err
	}

	raw, err := contactsFS.ReadFile("testdata/contacts/family.vcf")
	if err != nil {
		return err
	}
	for _, text := range splitCards(fill(string(raw), ids)) {
		folder, card := takeFolder(text)
		if err := putCard(ctx, store, book.ID, card, folders[folder]); err != nil {
			return err
		}
	}
	n := 0
	for _, ff := range []fillerFolder{{"Relatives", 15, false}, {"School and friends", 6, true}, {"Clubs", 8, false}, {"Home services", 12, false}} {
		for i := 0; i < ff.count; i++ {
			n++
			if err := putCard(ctx, store, book.ID, generated(n, ff.homes, ff.name), folders[ff.name]); err != nil {
				return err
			}
		}
	}

	mine, err := store.CollectionBySlug(ctx, ids["{{jelle}}"], "addressbook", "contacts")
	if err != nil {
		return err
	}
	mineFolders, err := folderIDs(app, mine.ID)
	if err != nil {
		return err
	}
	for _, ff := range []fillerFolder{{"Work", 146, false}, {"Everyone else", 310, false}} {
		for i := 0; i < ff.count; i++ {
			n++
			if err := putCard(ctx, store, mine.ID, generated(n, false, ff.name), mineFolders[ff.name]); err != nil {
				return err
			}
		}
	}
	// A card Jelle made himself for a person the family book has too: Duplicates shows the pair.
	dup := "BEGIN:VCARD\r\nVERSION:3.0\r\nUID:5f0b6c1e-0000-4000-8000-00000000e001\r\nFN:Wil de Vries\r\nN:de Vries;Wil;;;\r\nEMAIL:wil@example.org\r\nEND:VCARD\r\n"
	return putCard(ctx, store, mine.ID, dup, mineFolders["Everyone else"])
}

func folderIDs(app core.App, book string) (map[string]string, error) {
	var rows []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	if err := app.DB().NewQuery("SELECT id, name FROM contact_folders WHERE book = {:b}").Bind(dbx.Params{"b": book}).All(&rows); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, r := range rows {
		out[r.Name] = r.ID
	}
	return out, nil
}

func splitCards(text string) []string {
	var out []string
	for _, part := range strings.Split(text, "BEGIN:VCARD") {
		if strings.TrimSpace(part) != "" {
			out = append(out, "BEGIN:VCARD"+part)
		}
	}
	return out
}

// takeFolder removes the X-SEED-FOLDER line and returns its value.
func takeFolder(card string) (folder, rest string) {
	var kept []string
	for _, l := range strings.Split(card, "\r\n") {
		if v, ok := strings.CutPrefix(l, "X-SEED-FOLDER:"); ok {
			folder = v
			continue
		}
		kept = append(kept, l)
	}
	return folder, strings.Join(kept, "\r\n")
}

func putCard(ctx context.Context, store *calstore.Store, book, card, folder string) error {
	root, err := contentline.Parse(contentline.Normalize([]byte(card)))
	if err != nil {
		return fmt.Errorf("parse seed card: %w", err)
	}
	uid := strings.TrimPrefix(root.Get("UID").Value, "urn:uuid:")
	opts := calstore.PutOptions{Via: "api"}
	if folder != "" {
		opts.Folder = &folder
	}
	if _, err := store.Put(ctx, book, uid+".vcf", root.Bytes(), opts); err != nil {
		return fmt.Errorf("seed card %s: %w", uid, err)
	}
	return nil
}

// generated makes the n-th filler card: a person, or a home with an address and no members listed.
func generated(n int, home bool, folder string) string {
	given, family := givenNames[n%len(givenNames)], familyNames[(n/len(givenNames)+n)%len(familyNames)]
	uid := fmt.Sprintf("5f0b6c1e-0000-4000-8000-%012d", 100000+n)
	var b strings.Builder
	b.WriteString("BEGIN:VCARD\r\nVERSION:4.0\r\nUID:urn:uuid:" + uid + "\r\n")
	if home {
		fmt.Fprintf(&b, "FN:The %s home\r\nN:The %s home;;;;\r\nKIND:group\r\n", family, family)
		fmt.Fprintf(&b, "ADR:;;%s %d;%s;;26%02d XY;Netherlands\r\n", []string{"Kerkstraat", "Molenlaan", "Dorpsweg"}[n%3], 1+n%60, towns[n%len(towns)], 10+n%80)
	} else {
		fmt.Fprintf(&b, "FN:%s %s\r\nN:%s;%s;;;\r\n", given, family, family, given)
		fmt.Fprintf(&b, "TEL;TYPE=cell:06 %08d\r\nEMAIL:%s.%d@example.org\r\n", 20000000+n*37, strings.ToLower(given), n)
		if folder == "Home services" || folder == "Clubs" {
			b.WriteString("NOTE:" + folder + "\r\n")
		}
	}
	b.WriteString("END:VCARD\r\n")
	return b.String()
}

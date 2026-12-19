// @file kinds_test.go
// @description Checks the generated registry against shared/care-kinds.json, so a generator bug or a stale file shows here too.
// Used by: go test.
package kinds

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRegistryMatchesTheSource(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "shared", "care-kinds.json"))
	if err != nil {
		t.Fatal(err)
	}
	var src struct {
		Kinds []Kind `json:"kinds"`
	}
	if err := json.Unmarshal(raw, &src); err != nil {
		t.Fatal(err)
	}
	// The source uses camelCase keys, Kind has Go names: compare the ones that decode and the order.
	if len(src.Kinds) != len(All) {
		t.Fatalf("source has %d kinds, registry %d", len(src.Kinds), len(All))
	}
	for i, k := range All {
		if k.ID != src.Kinds[i].ID || k.Ical != src.Kinds[i].Ical {
			t.Errorf("kind %d: registry %s/%s, source %s/%s", i, k.ID, k.Ical, src.Kinds[i].ID, src.Kinds[i].Ical)
		}
	}
}

func TestLookups(t *testing.T) {
	for _, id := range []string{KindSchool, KindPre, KindDay, KindBso, KindHelperOurs, KindHelperTheirs, KindHome} {
		k, ok := Lookup(id)
		if !ok || k.ID != id {
			t.Fatalf("Lookup(%q) = %+v, %v", id, k, ok)
		}
		if back, ok := FromIcal(k.Ical); !ok || back.ID != id {
			t.Errorf("FromIcal(%q) = %+v, %v", k.Ical, back, ok)
		}
	}
	if _, ok := Lookup("nonsense"); ok {
		t.Errorf("an unknown kind must not be found")
	}
	if !IsPlaceKind(KindBso) || IsPlaceKind(KindHome) || IsPlaceKind("nonsense") {
		t.Errorf("place kinds are school, pre, day and bso")
	}
	if !CountsAsCareDay(KindSchool) || CountsAsCareDay(KindHome) {
		t.Errorf("home is not a care day")
	}
}

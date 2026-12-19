package connectors

import (
	"reflect"
	"testing"
)

func TestLANHostsOnlyForAnAllowedSignIn(t *testing.T) {
	extra := map[string]string{"caldav": "https://nas.home:5232/dav/", "carddav": "https://cards.home/"}
	if got := LANHosts(&Tokens{Extra: extra}); got != nil {
		t.Errorf("without lan: %v", got)
	}
	extra["lan"] = "1"
	if got := LANHosts(&Tokens{Extra: extra}); !reflect.DeepEqual(got, []string{"nas.home", "cards.home"}) {
		t.Errorf("with lan: %v", got)
	}
	if LANHosts(nil) != nil {
		t.Error("nil tokens")
	}
}

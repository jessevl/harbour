// @file videolink_test.go
// @description Every case of shared/video-vectors.json (the frontend runs the same file), and the conference data of a connected Google and Outlook event, of RFC 7986 and of other clients' lines.
package videolink

import (
	"encoding/json"
	"os"
	"testing"

	"harbour/internal/contentline"
)

type vector struct {
	Name string `json:"name"`
	In   struct {
		Conference  string `json:"conference"`
		URL         string `json:"url"`
		Location    string `json:"location"`
		Description string `json:"description"`
	} `json:"in"`
	Out *Link `json:"out"`
}

func TestVectors(t *testing.T) {
	raw, err := os.ReadFile("../../../shared/video-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []vector `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) < 10 {
		t.Fatalf("too few cases: %d", len(file.Cases))
	}
	for _, c := range file.Cases {
		got := Find(c.In.Conference, c.In.URL, c.In.Location, c.In.Description)
		want := Link{}
		if c.Out != nil {
			want = *c.Out
		}
		if got != want {
			t.Errorf("%s: got %+v, want %+v", c.Name, got, want)
		}
	}
}

func event(t *testing.T, lines string) *contentline.Component {
	t.Helper()
	root, err := contentline.Parse([]byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//t//t//EN\r\nBEGIN:VEVENT\r\nUID:a\r\nDTSTART:20261110T090000Z\r\n" + lines + "END:VEVENT\r\nEND:VCALENDAR\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	return root.Children[0]
}

func TestOf(t *testing.T) {
	cases := []struct {
		name, lines string
		want        Link
	}{
		{"google hangoutLink", "X-HARBOUR-GOOGLE;X-FIELD=hangoutLink:\"https://meet.google.com/abc-defg-hij\"\r\n", Link{"https://meet.google.com/abc-defg-hij", "Meet"}},
		{"google conferenceData", "X-HARBOUR-GOOGLE;X-FIELD=conferenceData:{\"entryPoints\":[{\"entryPointType\":\"phone\"\\,\"uri\":\"tel:+31-20\"}\\,{\"entryPointType\":\"video\"\\,\"uri\":\"https://acme.zoom.us/j/1\"}]}\r\n", Link{"https://acme.zoom.us/j/1", "Zoom"}},
		{"graph onlineMeeting", "X-HARBOUR-GRAPH;X-FIELD=onlineMeeting:{\"joinUrl\":\"https://teams.microsoft.com/l/meetup-join/x\"}\r\n", Link{"https://teams.microsoft.com/l/meetup-join/x", "Teams"}},
		{"RFC 7986 CONFERENCE", "CONFERENCE;VALUE=URI;FEATURE=VIDEO:https://meet.jit.si/room\r\n", Link{"https://meet.jit.si/room", "Jitsi"}},
		{"Outlook's own line", "X-MICROSOFT-SKYPETEAMSMEETINGURL:https://teams.microsoft.com/l/meetup-join/y\r\n", Link{"https://teams.microsoft.com/l/meetup-join/y", "Teams"}},
		{"the conference before the notes", "DESCRIPTION:https://zoom.us/j/2\r\nX-HARBOUR-GOOGLE;X-FIELD=hangoutLink:\"https://meet.google.com/zzz-zzzz-zzz\"\r\n", Link{"https://meet.google.com/zzz-zzzz-zzz", "Meet"}},
		{"escaped notes", "DESCRIPTION:Call\\, https://whereby.com/oma\\nBye\r\n", Link{"https://whereby.com/oma", "Whereby"}},
		{"nothing", "LOCATION:De Mussen\r\n", Link{}},
		{"an unreadable extra", "X-HARBOUR-GRAPH;X-FIELD=onlineMeeting:not json\r\n", Link{}},
	}
	for _, c := range cases {
		if got := Of(event(t, c.lines)); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

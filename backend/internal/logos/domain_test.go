// @file domain_test.go
// @description Tests the organisation domain of an address, the personal-provider list and the strict domain check.
package logos

import "testing"

func TestOrgDomain(t *testing.T) {
	cases := map[string]string{
		"news@mail.bol.com":           "bol.com",
		"Service@News.BOL.com":        "bol.com",
		"info@bol.com":                "bol.com",
		"orders@shop.example.co.uk":   "example.co.uk",
		"noreply@post.example.com.au": "example.com.au",
		"info@rozenhoek.example":      "rozenhoek.example",
		"koos@gmail.com":              "gmail.com",
		"bol.com":                     "bol.com",
		"a@[127.0.0.1]":               "",
		"a@127.0.0.1":                 "",
		"a@com":                       "",
		"a@co.uk":                     "",
		"no-at-sign":                  "",
		"":                            "",
		"a@-bad-.com":                 "",
		"a@x_y.com":                   "",
	}
	for in, want := range cases {
		if got := OrgDomain(in); got != want {
			t.Errorf("OrgDomain(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFreemail(t *testing.T) {
	for _, d := range []string{"gmail.com", "googlemail.com", "hotmail.com", "hotmail.nl", "outlook.com", "live.nl", "yahoo.co.uk", "gmx.de", "icloud.com", "proton.me", "kpnmail.nl", "ziggo.nl", "telenet.be", "web.de"} {
		if !Freemail(d) {
			t.Errorf("%s is a personal provider", d)
		}
	}
	for _, d := range []string{"bol.com", "ah.nl", "rozenhoek.example", "mailchimp.com"} {
		if Freemail(d) {
			t.Errorf("%s is an organisation", d)
		}
	}
}

func TestValidDomain(t *testing.T) {
	for _, d := range []string{"bol.com", "example.co.uk", "rozenhoek.example", "xn--bcher-kva.de"} {
		if !ValidDomain(d) {
			t.Errorf("%s must be valid", d)
		}
	}
	for _, d := range []string{"", "BOL.com", "news.bol.com", "gmail.com", "hotmail.nl", "com", "co.uk", "127.0.0.1", "1.2.3.4", "bol.com.", "../etc", "bol..com", "bol.com/x", "b%6fl.com", "bol_x.com", "localhost"} {
		if ValidDomain(d) {
			t.Errorf("%q must be refused", d)
		}
	}
}

func TestReserved(t *testing.T) {
	if !Reserved("rozenhoek.example") || !Reserved("nas.lan") || !Reserved("printer.local") || Reserved("bol.com") {
		t.Fatal("reserved names are the local and documentation ones")
	}
}

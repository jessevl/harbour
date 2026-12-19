// @file providers.go
// @description The providers discover knows without asking: their mail domains and MX suffixes, and the settings of those that need no probing. Gmail is here too, so it can be refused.
// Used by: discover.go (step 1 and the MX step).
package discover

import (
	"strings"

	"harbour/internal/mailsrc"
)

// provider is one entry of the list.
type provider struct {
	name    string
	domains []string
	mx      []string // MX host suffixes, with the leading dot
	refuse  string   // a non-empty reason refuses the address (Gmail)
	dav     DAV      // the provider's calendar and contacts servers, when it has them
	set     Settings
}

// GmailRefusal is the answer for Gmail and Google Workspace addresses.
const GmailRefusal = "Gmail comes later. Google calendars and contacts can be connected now."

var providers = []provider{
	{
		name:    "microsoft",
		domains: []string{"outlook.com", "hotmail.com", "live.com", "msn.com", "outlook.nl", "hotmail.nl", "live.nl", "office365.com"},
		mx:      []string{".mail.protection.outlook.com", ".outlook.com"},
		set: Settings{
			Protocol: "imap", SentCopy: "auto",
			IMAP: mailsrc.Endpoint{Host: "outlook.office365.com", Port: 993, Security: mailsrc.SecurityTLS},
			SMTP: mailsrc.Endpoint{Host: "smtp.office365.com", Port: 587, Security: mailsrc.SecuritySTARTTLS},
			Note: "Microsoft has turned off password sign-in for most accounts. If the test is refused, an app password is needed.",
		},
	},
	{
		name:    "icloud",
		domains: []string{"icloud.com", "me.com", "mac.com"},
		mx:      []string{".mail.icloud.com", ".icloud.com"},
		dav:     DAV{CalDAV: "https://caldav.icloud.com/", CardDAV: "https://contacts.icloud.com/", Source: "provider"},
		set: Settings{
			Protocol: "imap", SentCopy: "auto",
			IMAP: mailsrc.Endpoint{Host: "imap.mail.me.com", Port: 993, Security: mailsrc.SecurityTLS},
			SMTP: mailsrc.Endpoint{Host: "smtp.mail.me.com", Port: 587, Security: mailsrc.SecuritySTARTTLS},
			Note: "iCloud needs an app-specific password from your Apple account.",
		},
	},
	{
		name:    "fastmail",
		domains: []string{"fastmail.com", "fastmail.fm", "fastmail.nl", "messagingengine.com"},
		mx:      []string{".messagingengine.com"},
		dav:     DAV{CalDAV: "https://caldav.fastmail.com/dav/", CardDAV: "https://carddav.fastmail.com/dav/", Source: "provider"},
		set: Settings{
			Protocol: "jmap", SentCopy: "auto", JMAPURL: "https://api.fastmail.com/jmap/session",
			IMAP: mailsrc.Endpoint{Host: "imap.fastmail.com", Port: 993, Security: mailsrc.SecurityTLS},
			SMTP: mailsrc.Endpoint{Host: "smtp.fastmail.com", Port: 465, Security: mailsrc.SecurityTLS},
			Note: "Fastmail needs an app password.",
		},
	},
	{
		name:    "kpn",
		domains: []string{"kpnmail.nl", "kpnplanet.nl", "planet.nl", "hetnet.nl"},
		set: Settings{
			Protocol: "imap",
			IMAP:     mailsrc.Endpoint{Host: "imap.kpnmail.nl", Port: 993, Security: mailsrc.SecurityTLS},
			SMTP:     mailsrc.Endpoint{Host: "smtp.kpnmail.nl", Port: 465, Security: mailsrc.SecurityTLS},
		},
	},
	{
		name:    "ziggo",
		domains: []string{"ziggo.nl", "casema.nl", "chello.nl"},
		set: Settings{
			Protocol: "imap",
			IMAP:     mailsrc.Endpoint{Host: "imap.ziggo.nl", Port: 993, Security: mailsrc.SecurityTLS},
			SMTP:     mailsrc.Endpoint{Host: "smtp.ziggo.nl", Port: 587, Security: mailsrc.SecuritySTARTTLS},
		},
	},
	{
		name:    "xs4all",
		domains: []string{"xs4all.nl"},
		set: Settings{
			Protocol: "imap",
			IMAP:     mailsrc.Endpoint{Host: "imap.xs4all.nl", Port: 993, Security: mailsrc.SecurityTLS},
			SMTP:     mailsrc.Endpoint{Host: "smtp.xs4all.nl", Port: 465, Security: mailsrc.SecurityTLS},
		},
	},
	{
		name:    "gmail",
		domains: []string{"gmail.com", "googlemail.com"},
		mx:      []string{".google.com", ".googlemail.com"},
		refuse:  GmailRefusal,
	},
}

// byDomain finds the provider of a mail domain.
func byDomain(domain string) *provider {
	domain = strings.ToLower(domain)
	for i := range providers {
		for _, d := range providers[i].domains {
			if domain == d {
				return &providers[i]
			}
		}
	}
	return nil
}

// byMX finds the provider whose MX suffix the host ends with.
func byMX(host string) *provider {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for i := range providers {
		for _, suffix := range providers[i].mx {
			if strings.HasSuffix(host, suffix) {
				return &providers[i]
			}
		}
	}
	return nil
}

// byName finds a provider by its name ("icloud").
func byName(name string) *provider {
	for i := range providers {
		if name != "" && providers[i].name == name {
			return &providers[i]
		}
	}
	return nil
}

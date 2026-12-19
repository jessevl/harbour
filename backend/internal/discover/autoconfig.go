// @file autoconfig.go
// @description Parses Thunderbird's autoconfig XML (config-v1.1.xml): the first IMAP and SMTP servers, with %EMAILADDRESS%, %EMAILLOCALPART% and %EMAILDOMAIN% filled in.
// Used by: discover.go (the autoconfig step).
package discover

import (
	"encoding/xml"
	"fmt"
	"strings"

	"harbour/internal/mailsrc"
)

type server struct {
	Type       string `xml:"type,attr"`
	Hostname   string `xml:"hostname"`
	Port       int    `xml:"port"`
	SocketType string `xml:"socketType"`
	Username   string `xml:"username"`
}

type clientConfig struct {
	Provider struct {
		Incoming []server `xml:"incomingServer"`
		Outgoing []server `xml:"outgoingServer"`
	} `xml:"emailProvider"`
}

// parseAutoconfig reads the XML for an address. It needs an IMAP server; the SMTP server may be missing.
func parseAutoconfig(data []byte, address string) (Settings, error) {
	var cfg clientConfig
	if err := xml.Unmarshal(data, &cfg); err != nil {
		return Settings{}, fmt.Errorf("parse autoconfig: %w", err)
	}
	local, domain, _ := strings.Cut(address, "@")
	fill := strings.NewReplacer("%EMAILADDRESS%", address, "%EMAILLOCALPART%", local, "%EMAILDOMAIN%", domain)
	endpoint := func(s server) mailsrc.Endpoint {
		sec := mailsrc.SecurityNone
		switch strings.ToUpper(strings.TrimSpace(s.SocketType)) {
		case "SSL", "TLS":
			sec = mailsrc.SecurityTLS
		case "STARTTLS":
			sec = mailsrc.SecuritySTARTTLS
		}
		return mailsrc.Endpoint{Host: strings.TrimSpace(fill.Replace(s.Hostname)), Port: s.Port, Security: sec}
	}
	var out Settings
	for _, s := range cfg.Provider.Incoming {
		if strings.EqualFold(s.Type, "imap") && s.Hostname != "" {
			out.IMAP, out.Username = endpoint(s), strings.TrimSpace(fill.Replace(s.Username))
			break
		}
	}
	if out.IMAP.Host == "" {
		return Settings{}, fmt.Errorf("autoconfig has no IMAP server")
	}
	for _, s := range cfg.Provider.Outgoing {
		if strings.EqualFold(s.Type, "smtp") && s.Hostname != "" {
			out.SMTP = endpoint(s)
			break
		}
	}
	out.Protocol = "imap"
	return out, nil
}

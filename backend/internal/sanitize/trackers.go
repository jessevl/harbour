// @file trackers.go
// @description The tracker rules: which images are pixels, which hosts only exist to
// count opens, which link wrappers are unwrapped and which query parameters are dropped.
// The lists are data on purpose: adding a host is a one-line change plus a test row.
// Used by: walk.go (images and links), text.go (links in plain text).
package sanitize

import (
	"net/url"
	"strings"
)

// trackerHosts are hosts whose images are open counters. An entry matches the host and
// every subdomain of it. An entry with a path matches only URLs under that path.
var trackerHosts = []string{
	"google-analytics.com",
	"doubleclick.net",
	"facebook.com/tr",
	"list-manage.com/track/open",
	"mandrillapp.com/track/open",
	"sendgrid.net/wf/open",
	"mailtrack.io",
	"yesware.com",
	"bl-1.com",
	"ret.io",
	"returnpath.net",
	"rs6.net/on.jsp",
	"hubspot.com/__ptq.gif",
	"hs-analytics.net",
	"emltrk.com",
	"pixel.watch",
	"exct.net",
	"customeriomail.com/e/o",
	"links.iterable.com/e/o",
	"cmail19.com/t/",
	"createsend.com/t/",
	"open.convertkit-mail.com",
	"pixel.mailchimp.com",
	"track.customer.io",
	"sparkpostmail.com/q/",
	"mixpanel.com",
	"segment.io",
}

// isTrackerHost reports whether u points at one of the open-counting hosts.
func isTrackerHost(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	path := strings.ToLower(u.EscapedPath())
	for _, entry := range trackerHosts {
		h, p, hasPath := strings.Cut(entry, "/")
		if host != h && !strings.HasSuffix(host, "."+h) {
			continue
		}
		if !hasPath || strings.HasPrefix(path, "/"+p) {
			return true
		}
	}
	return false
}

// wrapper describes a redirect wrapper: the target is the value of one of the query keys.
type wrapper struct {
	host string // host or host suffix
	path string // required path prefix, "" for any
	keys []string
}

var wrappers = []wrapper{
	{"safelinks.protection.outlook.com", "", []string{"url"}},
	{"www.google.com", "/url", []string{"q", "url"}},
	{"google.com", "/url", []string{"q", "url"}},
	{"l.facebook.com", "/l.php", []string{"u"}},
	{"lm.facebook.com", "/l.php", []string{"u"}},
	{"www.youtube.com", "/redirect", []string{"q"}},
	{"youtube.com", "/redirect", []string{"q"}},
	{"slack-redir.net", "/link", []string{"url"}},
}

// opaqueTrackers are click wrappers whose target lives only on the sender's server: they are
// counted as tracking links but cannot be unwrapped.
var opaqueTrackers = []string{
	"list-manage.com/track/click",
	"mandrillapp.com/track/click",
	"sendgrid.net/ls/click",
	"ct.sendgrid.net",
	"links.iterable.com/a/",
	"click.convertkit-mail.com",
	"cmail19.com/t/",
	"createsend.com/t/",
	"email.mg.",
}

// trackingParams are dropped from the query of ordinary links. Names ending in "_" match as
// prefixes (utm_source, utm_medium, ...).
var trackingParams = []string{
	"utm_", "mc_eid", "mc_cid", "fbclid", "gclid", "dclid", "gbraid", "wbraid", "msclkid",
	"yclid", "_hsenc", "_hsmi", "__hssc", "__hstc", "mkt_tok", "igshid", "vero_id", "vero_conv",
	"oly_enc_id", "oly_anon_id", "s_cid", "mc_tc", "_ke", "trk", "trkcampaign", "sc_campaign",
}

func isTrackingParam(name string) bool {
	n := strings.ToLower(name)
	for _, p := range trackingParams {
		if strings.HasSuffix(p, "_") && p != "_" {
			if strings.HasPrefix(n, p) {
				return true
			}
		} else if n == p {
			return true
		}
	}
	return false
}

// cleanLink unwraps known redirect wrappers (up to three levels) and removes tracking
// parameters. It returns the cleaned URL and whether anything was tracking.
func cleanLink(raw string) (string, bool) {
	changed := false
	cur := raw
	for range 3 {
		u, err := url.Parse(cur)
		if err != nil || u.Host == "" {
			break
		}
		target, ok := unwrapRedirect(u)
		if !ok {
			break
		}
		cur, changed = target, true
	}
	u, err := url.Parse(cur)
	if err != nil || u.Host == "" {
		return cur, changed
	}
	if isOpaqueTracker(u) {
		return cur, true
	}
	if u.RawQuery != "" {
		q := strings.Split(u.RawQuery, "&")
		kept := q[:0:0]
		for _, kv := range q {
			name, _, _ := strings.Cut(kv, "=")
			if dn, err := url.QueryUnescape(name); err == nil {
				name = dn
			}
			if isTrackingParam(name) {
				changed = true
				continue
			}
			kept = append(kept, kv)
		}
		if len(kept) != len(q) {
			u.RawQuery = strings.Join(kept, "&")
			cur = u.String()
		}
	}
	return cur, changed
}

func unwrapRedirect(u *url.URL) (string, bool) {
	host := strings.ToLower(u.Hostname())
	for _, w := range wrappers {
		if host != w.host && !strings.HasSuffix(host, "."+w.host) {
			continue
		}
		if w.path != "" && !strings.HasPrefix(u.Path, w.path) {
			continue
		}
		q := u.Query()
		for _, k := range w.keys {
			t := q.Get(k)
			if tu, err := url.Parse(t); err == nil && (tu.Scheme == "http" || tu.Scheme == "https") && tu.Host != "" {
				return t, true
			}
		}
	}
	return "", false
}

func isOpaqueTracker(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	path := strings.ToLower(u.EscapedPath())
	for _, entry := range opaqueTrackers {
		h, p, hasPath := strings.Cut(entry, "/")
		if !strings.HasSuffix(entry, ".") {
			if host != h && !strings.HasSuffix(host, "."+h) {
				continue
			}
		} else if !strings.HasPrefix(host, h) {
			continue
		}
		if !hasPath || strings.HasPrefix(path, "/"+p) {
			return true
		}
	}
	return false
}

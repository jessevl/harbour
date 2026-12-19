// @file sanitize.go
// @description Turns a mail's HTML (or plain text) into a safe fragment for the reader's
// sandboxed iframe: parse, walk (rewrite images, clean links, filter styles, fold quotes),
// render, then bluemonday as the net. Remote images are never emitted: each one is handed to
// Options.ImageURL, which the mail package implements as "sign a proxy token for message m,
// image n" and which answers the /api/mail/img/{token} URL to put in the page.
// Used by: mail (read.go), the tests in this package.
package sanitize

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// MaxHTML is the largest body that is sanitized; the rest is cut and Truncated is set.
const MaxHTML = 2 << 20

// Options carries what the caller knows and the sanitizer does not.
type Options struct {
	// ImageURL turns the n-th distinct remote image (original URL raw) into the URL the page
	// should load, normally /api/mail/img/<token>. Returning "" drops the image. Nil drops
	// every remote image. It is called at most once per distinct URL, in document order.
	ImageURL func(n int, raw string) string
	// CID resolves a cid: reference (without the "cid:" prefix, as written in the page) to a
	// URL for that part. ok false drops the image. Nil drops every cid: image.
	CID func(cid string) (url string, ok bool)
}

// Image is one remote image found in the page, in order of first appearance.
type Image struct {
	URL    string // the original URL, for the proxy to fetch
	Width  int    // declared size in pixels, 0 when not declared
	Height int
}

// Result is a sanitized message body.
type Result struct {
	HTML      string  // a fragment (one div); the reader wraps it in the document
	Text      string  // the body as text, for extract and the snippet
	Images    []Image // remote images; index n is the n given to Options.ImageURL
	Trackers  Trackers
	Truncated bool // the source was over MaxHTML and was cut
	Quoted    bool // at least one quote block was folded into <details>
}

// Trackers counts what was removed: pixels are images, links are wrapped or tagged links.
type Trackers struct {
	Pixels int
	Links  int
}

// HTML sanitizes an HTML body. It does not fail on bad input; the error is reserved for the
// caller's contract and is nil today.
func HTML(src []byte, opt Options) (Result, error) {
	var res Result
	if len(src) > MaxHTML {
		src = src[:MaxHTML]
		for len(src) > 0 && !utf8.Valid(src) {
			src = src[:len(src)-1]
		}
		res.Truncated = true
	}
	root, err := html.Parse(bytes.NewReader(src))
	if err != nil {
		return textResult(string(src), res), nil
	}
	w := &walker{opt: opt, imgIdx: map[string]int{}}
	w.walk(root, 0, false)
	res.Images, res.Trackers, res.Quoted = w.images, Trackers{Pixels: w.pixels, Links: w.links}, w.quoted
	res.Text = nodeText(root)

	var buf bytes.Buffer
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		if err := html.Render(&buf, c); err != nil {
			return textResult(res.Text, res), nil
		}
	}
	out := policy().Sanitize(buf.String())
	if violates(out) {
		// Cannot happen when walk and policy agree; if it does, show the text, not the HTML.
		return textResult(res.Text, res), nil
	}
	res.HTML = out
	return res, nil
}

// textResult fills r from plain text, keeping the counters already set.
func textResult(text string, r Result) Result {
	p := PlainText(text)
	r.HTML, r.Text, r.Quoted = p.HTML, p.Text, p.Quoted
	r.Images = nil
	r.Trackers.Links += p.Trackers.Links
	return r
}

// violates is the last check on rendered output: it must hold no active element.
func violates(out string) bool {
	l := strings.ToLower(out)
	for _, bad := range []string{
		"<script", "<iframe", "<frame", "<object", "<embed", "<applet", "<form", "<input",
		"<button", "<textarea", "<select", "<base", "<meta", "<link", "<svg", "<math",
		"<template", "<video", "<audio", "javascript:", "vbscript:", "data:text",
	} {
		if strings.Contains(l, bad) {
			return true
		}
	}
	return false
}

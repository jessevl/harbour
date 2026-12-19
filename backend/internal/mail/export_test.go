// @file export_test.go
// @description Hooks for the external test package: announce threads in realtime.
package mail

import "time"

// NotifyForTest announces changed threads of an account as the worker does.
func (s *Service) NotifyForTest(account string, changed []string) { s.notify(account, changed, nil) }

// FlushAndClose drops waiting realtime messages and ignores later ones (a test's app is about to go).
func (s *Service) FlushAndClose() { s.pub.stop() }

// EstimateHeight exposes the height estimate to the reader tests.
var EstimateHeight = estimateHeight

// SignImgForTest signs an image token with an expiry of the test's choosing (part "" for a remote image).
func (s *Service) SignImgForTest(user, message string, i int, part string, expires time.Time) string {
	tok, _ := s.signImg(imgToken{U: user, M: message, I: i, P: part, E: expires.Unix()})
	return tok
}

// ParseListUnsubscribe exposes the List-Unsubscribe parser to the unsubscribe tests.
var ParseListUnsubscribe = parseListUnsubscribe

// PublicDNSName exposes the DKIM lookup name check to the unsubscribe tests.
var PublicDNSName = publicDNSName

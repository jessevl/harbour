// @file export_test.go
// @description Hands the package's test helpers (the output invariants, the golden writer's clip) to the corpus test, which lives in the external test package sanitize_test because it runs through the mail package's reader, and mail imports sanitize.
// Used by: hostile_test.go.
package sanitize

var (
	CheckInvariants = checkInvariants
	CheckRaw        = checkRaw
	Clip            = clip
)

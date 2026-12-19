// utf16.go: the one place where UTF-8 byte offsets become UTF-16 code-unit offsets, because the chip spans are indices
// into a JavaScript string. An invalid byte counts as one unit, like the lone surrogate it would be in JavaScript.

package when

import "unicode/utf8"

// utf16Offsets returns, for every byte index 0..len(s), the UTF-16 offset of the rune that byte belongs to.
func utf16Offsets(s string) []int {
	out := make([]int, len(s)+1)
	unit := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		for k := 0; k < size; k++ {
			out[i+k] = unit
		}
		i += size
		if r >= 0x10000 {
			unit += 2
		} else {
			unit++
		}
	}
	out[len(s)] = unit
	return out
}

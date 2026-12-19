// @file address_test.go
// @description Tests where an admin may point Compass: only the household's own network.
package compass_test

import (
	"testing"

	"harbour/internal/compass"
)

func TestCheckAddress(t *testing.T) {
	for raw, ok := range map[string]bool{
		"http://compass:8040": true, "http://compass.lan": true, "https://ai.home.arpa": true, "http://box.local:8040": true,
		"http://192.168.1.40:8040": true, "http://10.0.0.2": true, "http://[fd00::2]:8040": true, "http://127.0.0.1:9": true,
		"http://localhost:8040": true, "http://169.254.10.1": true, "http://COMPASS.LAN.": true,
		"https://compass.example.com": false, "http://8.8.8.8": false, "http://[2a00:1450::1]": false, "http://100.64.0.1": false,
		"http://.lan": false, "ftp://compass": false, "compass:8040": false, "http://u:p@compass": false, "http://": false,
	} {
		if err := compass.CheckAddress(raw); (err == nil) != ok {
			t.Errorf("CheckAddress(%q) = %v, want ok=%v", raw, err, ok)
		}
	}
}

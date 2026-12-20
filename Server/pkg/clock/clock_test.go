package clock

import "testing"

// "24:00" = đóng cửa lúc nửa đêm (openapi pattern 2[0-4], Valid tới 1440, app giữ "24:00"): SV-STORE-025
func TestParse(t *testing.T) {
	for s, want := range map[string]Clock{"00:00": 0, "06:30": 390, "23:59": 1439, "24:00": 1440} {
		if got, err := Parse(s); err != nil || got != want {
			t.Errorf("Parse(%q) = %d, %v; want %d", s, got, err, want)
		}
	}
	for _, s := range []string{"24:01", "25:00", "7:5", "abc", ""} {
		if _, err := Parse(s); err == nil {
			t.Errorf("Parse(%q) phai loi", s)
		}
	}
	if got := Clock(1440).String(); got != "24:00" {
		t.Errorf("String() = %q", got)
	}
}

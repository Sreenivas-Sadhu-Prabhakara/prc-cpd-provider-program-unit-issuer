package cpd

import (
	"encoding/json"
	"testing"
)

func TestParseHundredthsAcceptsOnlyWellFormedGrouping(t *testing.T) {
	good := map[string]Hundredths{
		"3": 300, "1.5": 150, "0.25": 25, "2.50": 250, "1,500": 150000, "100,000": 10000000,
		"1,00,000": 10000000, "12,34,567.89": 123456789, "P1,500.00": 150000, "₱ 750": 75000, " 4 ": 400,
	}
	for in, want := range good {
		got, err := ParseHundredths(in)
		if err != nil || got != want {
			t.Errorf("ParseHundredths(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	// A decimal comma, a misplaced group, three decimals, a sign, nothing at all.
	for _, in := range []string{"1,5", "80,50", "1,00,00", "10,00", "1.505", "-3", "", "abc", "1.2.3", ",500"} {
		if got, err := ParseHundredths(in); err == nil {
			t.Errorf("ParseHundredths(%q) = %d, want an error", in, got)
		}
	}
}

func TestHundredthsRoundTripThroughItsOwnParser(t *testing.T) {
	for _, h := range []Hundredths{0, 5, 150, 300, 25, 150000, 123456789} {
		for _, s := range []string{h.String(), h.Units(), h.Peso()[4:]} {
			back, err := ParseHundredths(s)
			if err != nil || back != h {
				t.Errorf("%d written as %q read back as %d, %v", h, s, back, err)
			}
		}
	}
	if got := Hundredths(150).Units(); got != "1.5" {
		t.Errorf("Units() = %q", got)
	}
	if got := Hundredths(123456789).Peso(); got != "PHP 1,234,567.89" {
		t.Errorf("Peso() = %q", got)
	}
}

func TestParseClock(t *testing.T) {
	good := map[string]Clock{"09:00": 540, "9:00": 540, "13:30": 810, "9:00 AM": 540, "12:00 PM": 720,
		"12:00 AM": 0, "12:30 am": 30, "1:15 p.m.": 795, "00:00": 0, "23:59": 1439}
	for in, want := range good {
		if got, err := ParseClock(in); err != nil || got != want {
			t.Errorf("ParseClock(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"13:00 PM", "24:00", "9", "9:60", "0:30 AM", "noon", ""} {
		if got, err := ParseClock(in); err == nil {
			t.Errorf("ParseClock(%q) = %d, want an error", in, got)
		}
	}
	for _, c := range []Clock{0, 30, 540, 720, 795, 1439} {
		if back, err := ParseClock(c.TwelveHour()); err != nil || back != c {
			t.Errorf("%d as %q read back as %d, %v", c, c.TwelveHour(), back, err)
		}
		if back, err := ParseClock(c.String()); err != nil || back != c {
			t.Errorf("%d as %q read back as %d, %v", c, c.String(), back, err)
		}
	}
}

func TestParseDateRefusesImpossibleDays(t *testing.T) {
	for _, in := range []string{"2026-02-30", "2026-13-01", "29/12/2026", "", "1999-12-31"} {
		if _, err := ParseDate(in); err == nil {
			t.Errorf("ParseDate(%q) accepted", in)
		}
	}
}

func TestOverlap(t *testing.T) {
	cases := []struct {
		a1, a2, b1, b2 Clock
		want           int
	}{
		{420, 720, 480, 720, 240}, // arrived early: only the session counts
		{480, 600, 480, 720, 120}, // left early
		{300, 400, 480, 720, 0},   // before the session
		{500, 700, 480, 720, 200},
	}
	for _, c := range cases {
		if got := Overlap(c.a1, c.a2, c.b1, c.b2); got != c.want {
			t.Errorf("Overlap(%d,%d,%d,%d) = %d, want %d", c.a1, c.a2, c.b1, c.b2, got, c.want)
		}
	}
}

func TestJSONCarriesExactStrings(t *testing.T) {
	type box struct {
		U Hundredths `json:"u"`
		C Clock      `json:"c"`
	}
	raw, _ := json.Marshal(box{U: 150, C: 540})
	if string(raw) != `{"u":"1.50","c":"09:00"}` {
		t.Errorf("marshalled %s", raw)
	}
	var b box
	if err := json.Unmarshal(raw, &b); err != nil || b.U != 150 || b.C != 540 {
		t.Errorf("round trip %+v %v", b, err)
	}
	for _, bad := range []string{`{"u":1.5}`, `{"u":"1,5"}`, `{"c":"25:00"}`} {
		if err := json.Unmarshal([]byte(bad), &b); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

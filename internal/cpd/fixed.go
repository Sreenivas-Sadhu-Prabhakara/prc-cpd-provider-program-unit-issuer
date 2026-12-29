package cpd

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Hundredths is an exact amount with two decimal places, held as an integer
// count of hundredths. CPD units (1.5 units is 150) and pesos (P1,500.00 is
// 150000 centavos) both use it, so neither ever passes through a binary float.
type Hundredths int64

// A typed number may carry commas only as well-formed thousands separators:
// international grouping (100,000) or Indian grouping (1,00,000). Anything
// else — a decimal comma "1,5", a stray group "1,00,00" — is refused rather
// than having its commas stripped, which would turn 1,5 into 15.
var (
	plainNumber   = regexp.MustCompile(`^\d+(\.\d{1,2})?$`)
	intlGrouping  = regexp.MustCompile(`^\d{1,3}(,\d{3})+(\.\d{1,2})?$`)
	indianGroupin = regexp.MustCompile(`^\d{1,2}(,\d{2})*,\d{3}(\.\d{1,2})?$`)
)

// ParseHundredths reads a non-negative number with at most two decimals. The
// empty string is an error: an amount nobody typed is not zero.
func ParseHundredths(raw string) (Hundredths, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "₱")
	s = strings.TrimPrefix(s, "P")
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("no number was typed")
	}
	if strings.Contains(s, ",") {
		if !intlGrouping.MatchString(s) && !indianGroupin.MatchString(s) {
			return 0, fmt.Errorf("%q is not a number this tool can read: a comma is accepted only between groups of thousands (1,500 or 1,00,000), never as a decimal point — write 1.5, not 1,5", raw)
		}
		s = strings.ReplaceAll(s, ",", "")
	}
	if !plainNumber.MatchString(s) {
		return 0, fmt.Errorf("%q is not a number with at most two decimal places", raw)
	}
	whole, frac, _ := strings.Cut(s, ".")
	for len(frac) < 2 {
		frac += "0"
	}
	if len(whole) > 12 {
		return 0, fmt.Errorf("%q is too large", raw)
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a number: %w", raw, err)
	}
	f, _ := strconv.ParseInt(frac, 10, 64)
	return Hundredths(w*100 + f), nil
}

// String writes the plain form, "1.50" — the form ParseHundredths reads back,
// so a value the tool puts into one of its own inputs always saves again.
func (h Hundredths) String() string {
	sign := ""
	v := int64(h)
	if v < 0 {
		sign, v = "-", -v
	}
	return fmt.Sprintf("%s%d.%02d", sign, v/100, v%100)
}

// Units writes CPD units without trailing zeros: 3, 1.5, 0.25.
func (h Hundredths) Units() string {
	s := h.String()
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// Peso writes an amount of money for print, P1,500.00, grouped in thousands.
func (h Hundredths) Peso() string {
	s := h.String()
	whole, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return "PHP " + b.String() + "." + frac
}

// MarshalJSON writes the plain string form, "1.50", so the data file and the
// interface hold the exact value and never a float.
func (h Hundredths) MarshalJSON() ([]byte, error) { return json.Marshal(h.String()) }

// UnmarshalJSON reads through ParseHundredths, the same strict parser a typed
// value goes through. An empty string is nought: an optional field left blank.
func (h *Hundredths) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("an amount must be sent as text such as \"1.50\"")
	}
	if strings.TrimSpace(s) == "" {
		*h = 0
		return nil
	}
	v, err := ParseHundredths(s)
	if err != nil {
		return err
	}
	*h = v
	return nil
}

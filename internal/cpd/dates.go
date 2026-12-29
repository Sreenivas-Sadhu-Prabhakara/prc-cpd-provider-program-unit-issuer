package cpd

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Manila is Philippine Standard Time. The Philippines keeps no daylight saving,
// so a fixed zone is exact and needs no timezone database on the machine.
var Manila = time.FixedZone("PHT", 8*60*60)

// Now is the clock the tool reads. Tests replace it.
var Now = func() time.Time { return time.Now().In(Manila) }

// Today is the date in Manila at the moment of asking, never cached, so a page
// left open overnight does not offer yesterday.
func Today() string { return Now().Format(DateLayout) }

// DateLayout is the only date form the tool stores: 2026-12-29.
const DateLayout = "2006-01-02"

// ParseDate reads a YYYY-MM-DD date and refuses anything else, including
// impossible days such as 2026-02-30.
func ParseDate(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, fmt.Errorf("no date was given")
	}
	t, err := time.ParseInLocation(DateLayout, s, Manila)
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date in the form YYYY-MM-DD", raw)
	}
	if t.Year() < 2000 || t.Year() > 2100 {
		return time.Time{}, fmt.Errorf("%q is outside the years this tool works with", raw)
	}
	return t, nil
}

// Calendar knows which days are working days: Monday to Friday, less the
// holidays the provider has entered. It ships with no holidays, because the
// Philippine list is proclaimed year by year and includes special days a
// shipped table would get wrong.
type Calendar struct {
	holidays map[string]bool
}

// NewCalendar builds a calendar from YYYY-MM-DD holiday dates. A bad date is an
// error, not a silent skip: a skipped holiday makes a deadline look later than
// it is.
func NewCalendar(holidays []string) (Calendar, error) {
	c := Calendar{holidays: map[string]bool{}}
	for _, h := range holidays {
		t, err := ParseDate(h)
		if err != nil {
			return Calendar{}, fmt.Errorf("holiday list: %w", err)
		}
		c.holidays[t.Format(DateLayout)] = true
	}
	return c, nil
}

// HolidayCount is how many holidays the calendar holds.
func (c Calendar) HolidayCount() int { return len(c.holidays) }

// IsWorkingDay is true for a weekday that is not an entered holiday.
func (c Calendar) IsWorkingDay(t time.Time) bool {
	if wd := t.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return false
	}
	return !c.holidays[t.Format(DateLayout)]
}

// AddWorkingDays moves n working days from t: forwards for a positive n,
// backwards for a negative one. The starting day itself is never counted, so
// "15 working days after Friday" begins with the next Monday.
func (c Calendar) AddWorkingDays(t time.Time, n int) time.Time {
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	for n > 0 {
		t = t.AddDate(0, 0, step)
		if c.IsWorkingDay(t) {
			n--
		}
	}
	return t
}

// Clock is a time of day in minutes after midnight.
type Clock int

var clockForm = regexp.MustCompile(`^(\d{1,2}):(\d{2})(?:\s*([AaPp])\.?[Mm]\.?)?$`)

// ParseClock reads 09:00, 9:00, 13:30, 9:00 AM or 12:00 PM. A twelve-hour time
// needs its AM or PM; 13:00 PM is refused rather than guessed at.
func ParseClock(raw string) (Clock, error) {
	m := clockForm.FindStringSubmatch(strings.TrimSpace(raw))
	if m == nil {
		return 0, fmt.Errorf("%q is not a time such as 09:00 or 9:00 AM", raw)
	}
	h, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	if mi > 59 {
		return 0, fmt.Errorf("%q has more than 59 minutes", raw)
	}
	if m[3] != "" {
		if h < 1 || h > 12 {
			return 0, fmt.Errorf("%q: a time with AM or PM runs from 1 to 12", raw)
		}
		pm := strings.EqualFold(m[3], "p")
		if h == 12 {
			h = 0
		}
		if pm {
			h += 12
		}
	} else if h > 23 {
		return 0, fmt.Errorf("%q has more than 23 hours", raw)
	}
	return Clock(h*60 + mi), nil
}

// String is the 24-hour form an HTML time input uses, 09:00.
func (c Clock) String() string { return fmt.Sprintf("%02d:%02d", int(c)/60, int(c)%60) }

// TwelveHour is the form the CPDAS attendance template shows, 09:00 AM.
func (c Clock) TwelveHour() string {
	h, m := int(c)/60, int(c)%60
	suffix := "AM"
	if h >= 12 {
		suffix = "PM"
	}
	h %= 12
	if h == 0 {
		h = 12
	}
	return fmt.Sprintf("%02d:%02d %s", h, m, suffix)
}

// Overlap is how many minutes [a1,a2) and [b1,b2) share.
func Overlap(a1, a2, b1, b2 Clock) int {
	lo, hi := max(a1, b1), min(a2, b2)
	if hi <= lo {
		return 0
	}
	return int(hi - lo)
}

// MarshalJSON writes "09:00".
func (c Clock) MarshalJSON() ([]byte, error) { return json.Marshal(c.String()) }

// UnmarshalJSON reads through ParseClock; "24:00" is accepted as the end of the day.
func (c *Clock) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("a time must be sent as text such as \"09:00\"")
	}
	if strings.TrimSpace(s) == "24:00" {
		*c = 24 * 60
		return nil
	}
	v, err := ParseClock(s)
	if err != nil {
		return err
	}
	*c = v
	return nil
}

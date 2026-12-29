package cpd

import (
	"strings"
	"testing"
)

// Worked by hand: 1 January 2027 is a Friday, so 1 February, 1 March and
// 15 March 2027 are Mondays.
func TestWorkingDaysBackFromTheFirstDate(t *testing.T) {
	cal, _ := NewCalendar(nil)
	first, _ := ParseDate("2027-03-15")
	if got := cal.AddWorkingDays(first, -30).Format(DateLayout); got != "2027-02-01" {
		t.Errorf("30 working days before 2027-03-15 = %s, want 2027-02-01", got)
	}
	// A holiday inside the span moves the filing date one working day earlier.
	cal, _ = NewCalendar([]string{"2027-02-25"})
	if got := cal.AddWorkingDays(first, -30).Format(DateLayout); got != "2027-01-29" {
		t.Errorf("with a holiday on 2027-02-25: %s, want 2027-01-29", got)
	}
}

func TestPostActivityDeadlines(t *testing.T) {
	r, g := fixture(t)
	g.Sessions = []Session{{ID: g.Sessions[0].ID, Date: "2027-03-18", Start: 480, End: 720}, {ID: g.Sessions[1].ID, Date: "2027-03-19", Start: 480, End: 720}}
	rep := r.BuildReport(g, "2027-03-22")
	want := map[string]string{RuleAttendanceSheet: "2027-03-29", RuleCertificates: "2027-04-09", RuleCompletion: "2027-04-18"}
	for _, d := range rep.Deadlines {
		if d.Due != want[d.Rule.Key] {
			t.Errorf("%s due %s, want %s", d.Rule.Key, d.Due, want[d.Rule.Key])
		}
		if d.Passed {
			t.Errorf("%s shows passed on 2027-03-22", d.Rule.Key)
		}
	}
	r.Holidays = []string{"2027-03-25", "2027-03-26"}
	for _, d := range r.BuildReport(g, "2027-03-22").Deadlines {
		if d.Rule.Key == RuleCertificates && d.Due != "2027-04-13" {
			t.Errorf("certificates with Holy Week holidays due %s, want 2027-04-13", d.Due)
		}
	}
	for _, d := range r.BuildReport(g, "2027-04-19").Deadlines {
		if !d.Passed {
			t.Errorf("%s not shown passed on 2027-04-19", d.Rule.Key)
		}
	}
}

func TestPackWarnsWhenNoHolidaysAreEntered(t *testing.T) {
	r, g := fixture(t)
	pk := r.BuildPack(g, "NRS", "2027-01-04")
	if pk.FileBy == "" || !containsText(pk.Warnings, "no holidays are entered") {
		t.Fatalf("pack without holidays: fileBy %q warnings %v", pk.FileBy, pk.Warnings)
	}
	r.Holidays = []string{"2027-02-25"}
	if pk := r.BuildPack(g, "NRS", "2027-01-04"); containsText(pk.Warnings, "no holidays") {
		t.Errorf("warning still shown with a holiday entered: %v", pk.Warnings)
	}
	if pk := r.BuildPack(g, "NRS", "2027-03-01"); !containsText(pk.Warnings, "has passed") {
		t.Errorf("a passed filing date is not reported: %v", pk.Warnings)
	}
}

func containsText(list []string, sub string) bool {
	for _, s := range list {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

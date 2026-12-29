package cpd

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// fixture is a made-up provider and a two-morning nursing program, 18 and 19
// March 2027, 08:00 to 12:00: 480 scheduled minutes. Today is 22 March 2027.
func fixture(t *testing.T) (*Register, *Program) {
	t.Helper()
	at := time.Date(2027, 3, 22, 10, 0, 0, 0, Manila)
	Now = func() time.Time { return at }
	t.Cleanup(func() { Now = func() time.Time { return time.Now().In(Manila) } })

	r := New()
	if err := r.SetProvider(Provider{Name: "Sample Training Co.", CertPrefix: "TST", FocalPerson: "A. Santos", Contact: "0917", Email: "a@example.test",
		Accreditations: []ProviderAccreditation{{Profession: "NRS", Number: "SAMPLE-PROV-1", Expires: "2028-12-31"}}}); err != nil {
		t.Fatal(err)
	}
	if err := r.SetRules([]Rule{{Key: RuleAttendShare, Value: 90, Confirmed: true}}, nil); err != nil {
		t.Fatal(err)
	}
	g, err := r.SaveProgram(Program{
		Title: "Wound care update", Nature: "seminar", Mode: "face-to-face",
		Sessions: []Session{{Date: "2027-03-18", Start: 480, End: 720}, {Date: "2027-03-19", Start: 480, End: 720}},
		Accreditations: []ProgramAccreditation{{Profession: "NRS", ProposedUnits: 600, Status: StatusApproved,
			Number: "SAMPLE-NRS-001", ApprovedUnits: 400, ApprovedOn: "2027-02-20"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	p, _ := r.Program(g.ID)
	return r, p
}

func addPerson(t *testing.T, r *Register, g *Program, first, last, prof, lic string) Participant {
	t.Helper()
	p, err := r.SaveParticipant(Participant{ProgramID: g.ID, First: first, Last: last, Profession: prof, Licence: lic})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func attend(t *testing.T, r *Register, g *Program, p Participant, in1, out1, in2, out2 string) {
	t.Helper()
	for i, io := range [][2]string{{in1, out1}, {in2, out2}} {
		if io[0] == "" {
			continue
		}
		if _, err := r.RecordAttendance(g.ID, g.Sessions[i].ID, []AttendanceInput{{ParticipantID: p.ID, In: io[0], Out: io[1]}}); err != nil {
			t.Fatal(err)
		}
	}
}

// Hazard 1: units on a certificate that PRC did not approve.
func TestUnitsComeOnlyFromThePRCApproval(t *testing.T) {
	r, g := fixture(t)
	p := addPerson(t, r, g, "Ana", "Reyes", "NRS", "0123456")
	attend(t, r, g, p, "08:00", "12:00", "08:00", "12:00")
	made, refused := r.Issue([]string{p.ID})
	if len(made) != 1 || len(refused) != 0 {
		t.Fatalf("made %v refused %v", made, refused)
	}
	if made[0].Units != 400 || made[0].AccreditationNo != "SAMPLE-NRS-001" {
		t.Fatalf("certificate carries %s units under %q; want the approved 4, never the proposed 6", made[0].Units.Units(), made[0].AccreditationNo)
	}

	// A program only submitted, or provisionally approved, awards nothing.
	for _, st := range []string{StatusSubmitted, StatusProvisional, StatusDisapproved, StatusDraft} {
		r2, g2 := fixture(t)
		g2.Accreditations[0].Status = st
		if _, err := r2.SaveProgram(*g2); err != nil {
			t.Fatal(err)
		}
		q := addPerson(t, r2, g2, "Ben", "Cruz", "NRS", "222")
		attend(t, r2, g2, q, "08:00", "12:00", "08:00", "12:00")
		v := r2.Evaluate(q.ID, Today())
		if v.CanIssue || v.Units != 0 || !containsText(v.Reasons, "not approved") {
			t.Errorf("status %s: canIssue %v units %d reasons %v", st, v.CanIssue, v.Units, v.Reasons)
		}
	}

	// Approved with no units typed is refused at save: the tool never works units out.
	bad := *g
	bad.Accreditations = []ProgramAccreditation{{Profession: "NRS", Status: StatusApproved, Number: "X", ApprovedOn: "2027-02-20"}}
	if _, err := r.SaveProgram(bad); err == nil || !strings.Contains(err.Error(), "never works them out") {
		t.Errorf("approval with no units saved: %v", err)
	}

	// A profession the program was not applied for cannot even be registered.
	if _, err := r.SaveParticipant(Participant{ProgramID: g.ID, First: "C", Last: "D", Profession: "PHA", Licence: "333"}); err == nil {
		t.Error("a pharmacist was registered on a nursing-only program")
	}

	// Changing the approved units later does not touch the issued certificate, and it is named.
	g.Accreditations[0].ApprovedUnits = 350
	if _, err := r.SaveProgram(*g); err != nil {
		t.Fatal(err)
	}
	if r.Certificates[0].Units != 400 {
		t.Error("an edit to the program rewrote an issued certificate")
	}
	stale := r.StaleCertificates()
	if len(stale) != 1 || stale[0].Number != made[0].Number || !containsText(stale[0].Why, "issued at 4 units") {
		t.Errorf("stale certificates = %+v", stale)
	}
}

// Hazard 2: a certificate for too little attendance.
func TestAttendanceThresholdIsExactAndCountsOnlyTheSession(t *testing.T) {
	r, g := fixture(t)
	// 90% of 480 is exactly 432 minutes.
	exact := addPerson(t, r, g, "Exact", "One", "NRS", "1001")
	attend(t, r, g, exact, "08:00", "12:00", "08:00", "11:12") // 240 + 192 = 432
	short := addPerson(t, r, g, "Short", "Two", "NRS", "1002")
	attend(t, r, g, short, "08:00", "12:00", "08:00", "11:11") // 431
	early := addPerson(t, r, g, "Early", "Three", "NRS", "1003")
	attend(t, r, g, early, "06:00", "12:00", "08:00", "10:00") // 240 + 120 = 360: the two early hours do not count
	one := addPerson(t, r, g, "Day", "Four", "NRS", "1004")
	attend(t, r, g, one, "08:00", "12:00", "", "") // 240

	for _, c := range []struct {
		p    Participant
		min  int
		want bool
	}{{exact, 432, true}, {short, 431, false}, {early, 360, false}, {one, 240, false}} {
		v := r.Evaluate(c.p.ID, Today())
		if v.AttendedMinutes != c.min || v.CanIssue != c.want {
			t.Errorf("%s: attended %d canIssue %v, want %d %v (%v)", v.Name, v.AttendedMinutes, v.CanIssue, c.min, c.want, v.Reasons)
		}
	}

	// An unconfirmed rule blocks every certificate, even a full attendance.
	if err := r.SetRules([]Rule{{Key: RuleAttendShare, Value: 90, Confirmed: false}}, nil); err != nil {
		t.Fatal(err)
	}
	if v := r.Evaluate(exact.ID, Today()); v.CanIssue || !containsText(v.Reasons, "not been confirmed") {
		t.Errorf("unconfirmed rule still issues: %v", v.Reasons)
	}
	// Changing the figure clears a confirmation.
	_ = r.SetRules([]Rule{{Key: RuleAttendShare, Value: 90, Confirmed: true}}, nil)
	_ = r.SetRules([]Rule{{Key: RuleAttendShare, Value: 80, Confirmed: true}}, nil)
	x, _ := r.rule(RuleAttendShare)
	if !x.Confirmed {
		t.Error("confirming together with the change should hold")
	}
	_ = r.SetRules([]Rule{{Key: RuleAttendShare, Value: 75}}, nil)
	if x, _ := r.rule(RuleAttendShare); x.Confirmed {
		t.Error("a changed figure kept its old confirmation")
	}

	// Time out before time in is refused, not counted as zero or negative.
	if _, err := r.RecordAttendance(g.ID, g.Sessions[0].ID, []AttendanceInput{{ParticipantID: exact.ID, In: "11:00", Out: "09:00"}}); err == nil {
		t.Error("time out before time in was recorded")
	}
}

// Hazard 3: a certificate for an activity outside what was accredited.
func TestScopeOfAccreditationIsEnforced(t *testing.T) {
	r, g := fixture(t)
	p := addPerson(t, r, g, "Ana", "Reyes", "NRS", "555")
	attend(t, r, g, p, "08:00", "12:00", "08:00", "12:00")

	// The program has not finished yet.
	if v := r.Evaluate(p.ID, "2027-03-18"); v.CanIssue || !containsText(v.Reasons, "runs until 2027-03-19") {
		t.Errorf("issued before the program ended: %v", v.Reasons)
	}
	// The provider's accreditation for the council lapsed before the last date.
	r.Provider.Accreditations[0].Expires = "2027-03-18"
	if v := r.Evaluate(p.ID, Today()); v.CanIssue || !containsText(v.Reasons, "expired on 2027-03-18") {
		t.Errorf("expired provider accreditation: %v", v.Reasons)
	}
	r.Provider.Accreditations[0].Expires = "2028-12-31"

	// A session date the approval did not cover. Add a third morning without
	// re-recording the approval.
	g.Sessions = append(g.Sessions, Session{Date: "2027-03-20", Start: 480, End: 720})
	if _, err := r.SaveProgram(*g); err != nil {
		t.Fatal(err)
	}
	if v := r.Evaluate(p.ID, "2027-03-22"); v.CanIssue || !containsText(v.Reasons, "2027-03-20 is not among the dates") {
		t.Errorf("unapproved date: %v", v.Reasons)
	}
}

// Hazard 4: one person typed two ways.
func TestSameLicenceTypedTwoWaysIsOnePerson(t *testing.T) {
	r, g := fixture(t)
	addPerson(t, r, g, "Juan", "Dela Cruz", "NRS", "0123456")
	_, err := r.SaveParticipant(Participant{ProgramID: g.ID, First: "JUAN", Last: "dela cruz", Profession: "NRS", Licence: "123456"})
	if err == nil || !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("same licence without its leading zero was registered: %v", err)
	}
	for _, bad := range []string{"012-3456", "A123", "12 34", "0000", "=1+2"} {
		if _, err := r.SaveParticipant(Participant{ProgramID: g.ID, First: "X", Last: "Y", Profession: "NRS", Licence: bad}); err == nil {
			t.Errorf("licence %q accepted", bad)
		}
	}
	if _, err := r.SaveParticipant(Participant{ProgramID: g.ID, First: "=HYPERLINK(1)", Last: "Y", Profession: "NRS", Licence: "9"}); err == nil {
		t.Error("a name that a spreadsheet would run as a formula was accepted")
	}
	// Same name, different licence: allowed, but shown side by side.
	b := addPerson(t, r, g, "juan", "Dela  Cruz.", "NRS", "7654321")
	looks := r.LookAlikes(g.ID)
	if len(looks) != 1 || looks[0][1] != b.ID {
		t.Errorf("look-alikes = %v", looks)
	}
}

// Hazard 5: a register that can be rewritten.
func TestCertificateRegisterIsAppendOnly(t *testing.T) {
	r, g := fixture(t)
	a := addPerson(t, r, g, "Ana", "Reyes", "NRS", "11")
	b := addPerson(t, r, g, "Ben", "Cruz", "NRS", "22")
	for _, p := range []Participant{a, b} {
		attend(t, r, g, p, "08:00", "12:00", "08:00", "12:00")
	}
	made, _ := r.Issue([]string{a.ID, b.ID})
	if len(made) != 2 || made[0].Number != "TST-2027-00001" || made[1].Number != "TST-2027-00002" {
		t.Fatalf("numbers %v", made)
	}
	if again, refused := r.Issue([]string{a.ID}); len(again) != 0 || !containsText(refused[0].Reasons, "already issued") {
		t.Error("a second certificate was issued to the same participant")
	}
	if err := r.Revoke(made[1].Number, ""); err == nil {
		t.Error("revoked with no reason")
	}
	if err := r.Revoke(made[1].Number, "attendance sheet error"); err != nil {
		t.Fatal(err)
	}
	if r.CertStatus(made[1].Number) != "revoked" || len(r.Certificates) != 2 {
		t.Error("revocation removed or failed to mark the certificate")
	}
	// Correct a name, then reissue: new number, old one superseded, both kept.
	a.First = "Anna"
	if _, err := r.SaveParticipant(a); err != nil {
		t.Fatal(err)
	}
	if st := r.StaleCertificates(); len(st) != 1 || !containsText(st[0].Why, `printed name "Ana Reyes"`) {
		t.Errorf("name correction not named against the issued certificate: %+v", st)
	}
	re, err := r.Reissue(made[0].Number, "name misspelt")
	if err != nil {
		t.Fatal(err)
	}
	if re.Number != "TST-2027-00003" || re.Supersedes != made[0].Number || re.Name != "Anna Reyes" {
		t.Errorf("reissue = %+v", re)
	}
	if r.CertStatus(made[0].Number) != "superseded" || r.CertStatus(re.Number) != "live" {
		t.Error("statuses after reissue are wrong")
	}
	if _, err := r.Reissue(made[0].Number, "again"); err == nil {
		t.Error("a superseded certificate was reissued")
	}
	// The revoked participant can be issued afresh, under a new number: 2 is never reused.
	again, _ := r.Issue([]string{b.ID})
	if len(again) != 1 || again[0].Number != "TST-2027-00004" {
		t.Errorf("after revocation: %v", again)
	}
	// Attendance taken against a session pins that session's schedule.
	moved := *g
	moved.Sessions = append([]Session(nil), g.Sessions...)
	moved.Sessions[0].Start = 540
	if _, err := r.SaveProgram(moved); err == nil {
		t.Error("a session with attendance was moved")
	}
}

// Hazard 5, continued: a correction typed late gives the same answer as one in order.
func TestCorrectionOrderDoesNotChangeTheResult(t *testing.T) {
	r, g := fixture(t)
	p := addPerson(t, r, g, "Ana", "Reyes", "NRS", "11")
	attend(t, r, g, p, "08:00", "09:00", "08:00", "12:00") // 60 + 240 = 300: short
	if r.Evaluate(p.ID, Today()).CanIssue {
		t.Fatal("short attendance issued")
	}
	attend(t, r, g, p, "08:00", "12:00", "", "") // the corrected morning
	if n := len(r.Attendance); n != 3 || r.Attendance[2].Supersedes != r.Attendance[0].ID {
		t.Fatalf("correction did not append a superseding entry: %+v", r.Attendance)
	}
	inOrder := r.Evaluate(p.ID, Today())

	// The same entries, filed in the reverse order.
	raw, _ := json.Marshal(r)
	var shuffled Register
	_ = json.Unmarshal(raw, &shuffled)
	for i, j := 0, len(shuffled.Attendance)-1; i < j; i, j = i+1, j-1 {
		shuffled.Attendance[i], shuffled.Attendance[j] = shuffled.Attendance[j], shuffled.Attendance[i]
	}
	reversed := shuffled.Evaluate(p.ID, Today())
	if inOrder.AttendedMinutes != 480 || reversed.AttendedMinutes != 480 || !reversed.CanIssue {
		t.Errorf("in order %d, reversed %d (%v)", inOrder.AttendedMinutes, reversed.AttendedMinutes, reversed.Reasons)
	}
	// Typing the same times again appends nothing.
	if n, _ := r.RecordAttendance(g.ID, g.Sessions[0].ID, []AttendanceInput{{ParticipantID: p.ID, In: "8:00 AM", Out: "12:00 PM"}}); n != 0 {
		t.Errorf("an unchanged row appended %d entries", n)
	}
}

func TestAttendanceCSVUsesTheCPDASColumns(t *testing.T) {
	r, g := fixture(t)
	p, _ := r.SaveParticipant(Participant{ProgramID: g.ID, First: "Juan", Middle: "Cruz", Last: "Dela Cruz", Profession: "NRS", Licence: "0123456"})
	attend(t, r, g, p, "08:00", "12:00", "08:00", "12:00")
	q := addPerson(t, r, g, "Ben", "Short", "NRS", "99")
	attend(t, r, g, q, "08:00", "09:00", "", "")
	var b strings.Builder
	if err := r.WriteAttendanceCSV(&b, g, g.Sessions[0].ID, Today()); err != nil {
		t.Fatal(err)
	}
	want := "First name,Middle name,Last name,Profession Code,License No.,Time in,Time out,Unit/s Earned\n" +
		"Juan,Cruz,Dela Cruz,NRS,0123456,08:00 AM,12:00 PM,4\n" +
		"Ben,,Short,NRS,99,08:00 AM,09:00 AM,0\n"
	if b.String() != want {
		t.Errorf("CSV =\n%s\nwant\n%s", b.String(), want)
	}
	// With the rule unconfirmed nobody can be issued, so nobody is shown as having earned units.
	_ = r.SetRules([]Rule{{Key: RuleAttendShare, Value: 90}}, nil)
	b.Reset()
	_ = r.WriteAttendanceCSV(&b, g, g.Sessions[0].ID, Today())
	if strings.Contains(b.String(), ",4\n") {
		t.Errorf("units shown as earned while issuing is blocked:\n%s", b.String())
	}
}

func TestApprovalNeedsTheDatesFirst(t *testing.T) {
	r := New()
	_, err := r.SaveProgram(Program{Title: "x", Accreditations: []ProgramAccreditation{{Profession: "NRS", Status: StatusApproved, Number: "N", ApprovedUnits: 300, ApprovedOn: "2027-01-05"}}})
	if err == nil || !strings.Contains(err.Error(), "enter the dates PRC approved") {
		t.Fatalf("approval with no dates saved: %v", err)
	}
}

func TestPackListsWhatIsMissing(t *testing.T) {
	r, g := fixture(t)
	pk := r.BuildPack(g, "NRS", "2027-01-04")
	for _, want := range []string{"learning outcomes", "program description", "program of activities", "checklist: Instructional Design"} {
		if !containsText(pk.Missing, want) {
			t.Errorf("missing list lacks %q: %v", want, pk.Missing)
		}
	}
	if containsText(pk.Missing, "Special Temporary Permit") || containsText(pk.Missing, "videoconferencing") {
		t.Errorf("items that do not apply are demanded: %v", pk.Missing)
	}
	g.Mode = "online"
	g.ResourcePersons = []ResourcePerson{{Name: "Dr. Visitor", Foreign: true}}
	g.Topics = []Topic{{Title: "Dressings", ResourcePerson: "Someone Else", Minutes: 600}}
	pk = r.BuildPack(g, "NRS", "2027-01-04")
	for _, want := range []string{"Special Temporary Permit", "videoconferencing", "the online link", "Someone Else", "resume of Dr. Visitor"} {
		if !containsText(pk.Missing, want) {
			t.Errorf("missing list lacks %q: %v", want, pk.Missing)
		}
	}
	if pk.TopicMinutes != 600 || pk.ScheduledMinutes != 480 || !containsText(pk.Warnings, "only 8h 00m") {
		t.Errorf("hours: topics %d scheduled %d warnings %v", pk.TopicMinutes, pk.ScheduledMinutes, pk.Warnings)
	}
}

func TestVideoOnDemandIsNotAMode(t *testing.T) {
	r := New()
	if _, err := r.SaveProgram(Program{Title: "x", Mode: "video-on-demand"}); err == nil {
		t.Error("a video-on-demand program was accepted")
	}
}

// Review, MSME-712: a time out corrected after the certificate was issued must
// flag that certificate, and say when the participant is now below the rule.
func TestLateAttendanceCorrectionFlagsTheCertificate(t *testing.T) {
	r, g := fixture(t)
	p := addPerson(t, r, g, "Ana", "Reyes", "NRS", "0123456")
	attend(t, r, g, p, "08:00", "12:00", "08:00", "12:00") // 480 of 480
	if made, _ := r.Issue([]string{p.ID}); len(made) != 1 {
		t.Fatal("not issued")
	}
	if st := r.StaleCertificates(); len(st) != 0 {
		t.Fatalf("fresh certificate already stale: %v", st)
	}
	// The sign-out sheet shows she left day 2 at 09:00: 240 + 60 = 300 of 480 (62.5%), under 90%.
	if _, err := r.RecordAttendance(g.ID, g.Sessions[1].ID, []AttendanceInput{{ParticipantID: p.ID, In: "08:00", Out: "09:00"}}); err != nil {
		t.Fatal(err)
	}
	st := r.StaleCertificates()
	if len(st) != 1 || !strings.Contains(strings.Join(st[0].Why, ";"), "issued on 480 attended minutes, the attendance register now says 300 of 480 (62.5%), below the 90%") {
		t.Fatalf("late correction left the certificate unflagged: %v", st)
	}

	// A day added to the schedule after issue makes the printed dates differ.
	r2, g2 := fixture(t)
	q := addPerson(t, r2, g2, "Ben", "Cruz", "NRS", "222")
	attend(t, r2, g2, q, "08:00", "12:00", "08:00", "12:00")
	r2.Issue([]string{q.ID})
	g2.Sessions = append(g2.Sessions, Session{Date: "2027-03-20", Start: 480, End: 720})
	if _, err := r2.SaveProgram(*g2); err != nil {
		t.Fatal(err)
	}
	if st := r2.StaleCertificates(); len(st) != 1 || !strings.Contains(strings.Join(st[0].Why, ";"), "printed dates 2027-03-18, 2027-03-19, the program now runs on 2027-03-18, 2027-03-19, 2027-03-20") {
		t.Fatalf("an added day left the certificate unflagged: %v", st)
	}
}

// Review, MSME-712: a day the approval covered and the schedule no longer has is
// a change of date. Approved for two days, run for one, it must not issue the
// full units.
func TestDroppedApprovedDayBlocksIssue(t *testing.T) {
	r, g := fixture(t)
	g.Sessions = g.Sessions[:1] // 19 March cancelled, no CPD Council approval recorded
	if _, err := r.SaveProgram(*g); err != nil {
		t.Fatal(err)
	}
	p := addPerson(t, r, g, "Ana", "Reyes", "NRS", "0123456")
	attend(t, r, g, p, "08:00", "12:00", "", "")
	made, refused := r.Issue([]string{p.ID})
	if len(made) != 0 || len(refused) != 1 || !strings.Contains(strings.Join(refused[0].Reasons, ";"), "covered 2027-03-19, which is no longer in the schedule") {
		t.Fatalf("made %v refused %v", made, refused)
	}
	// Once the user records that PRC approved the new dates, it issues.
	g.Accreditations[0].ApprovedDates = nil
	if _, err := r.SaveProgram(*g); err != nil {
		t.Fatal(err)
	}
	if made, refused := r.Issue([]string{p.ID}); len(made) != 1 {
		t.Fatalf("after recording the approved change: refused %v", refused)
	}
}

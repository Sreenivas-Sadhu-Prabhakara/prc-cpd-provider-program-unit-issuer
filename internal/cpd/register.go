package cpd

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// New is an empty register with the default rule figures.
func New() *Register {
	r := &Register{}
	r.Normalise()
	return r
}

// Normalise fills nil lists and any rule a newer version of the tool added, so
// an older data file opens cleanly.
func (r *Register) Normalise() {
	if r.Holidays == nil {
		r.Holidays = []string{}
	}
	if r.Programs == nil {
		r.Programs = []Program{}
	}
	if r.Participants == nil {
		r.Participants = []Participant{}
	}
	if r.Attendance == nil {
		r.Attendance = []AttendanceEntry{}
	}
	if r.Certificates == nil {
		r.Certificates = []Certificate{}
	}
	if r.Revocations == nil {
		r.Revocations = []Revocation{}
	}
	if r.Provider.Accreditations == nil {
		r.Provider.Accreditations = []ProviderAccreditation{}
	}
	for _, d := range DefaultRules() {
		if _, ok := r.rule(d.Key); !ok {
			r.Rules = append(r.Rules, d)
		}
	}
	for i := range r.Programs {
		p := &r.Programs[i]
		if p.Checklist == nil {
			p.Checklist = map[string]string{}
		}
		for _, l := range []*[]string{&p.LearningOutcomes} {
			if *l == nil {
				*l = []string{}
			}
		}
		if p.Sessions == nil {
			p.Sessions = []Session{}
		}
		if p.Topics == nil {
			p.Topics = []Topic{}
		}
		if p.ResourcePersons == nil {
			p.ResourcePersons = []ResourcePerson{}
		}
		if p.Accreditations == nil {
			p.Accreditations = []ProgramAccreditation{}
		}
	}
}

func (r *Register) newID(prefix string) string {
	r.NextID++
	return prefix + strconv.Itoa(r.NextID)
}

func (r *Register) rule(key string) (Rule, bool) {
	for _, x := range r.Rules {
		if x.Key == key {
			return x, true
		}
	}
	return Rule{}, false
}

// RuleValue is the operator's current value for a rule key.
func (r *Register) RuleValue(key string) int {
	x, _ := r.rule(key)
	return x.Value
}

// Calendar is the working-day calendar from the entered holidays.
func (r *Register) Calendar() Calendar {
	c, err := NewCalendar(r.Holidays)
	if err != nil { // holidays are validated on save; an unreadable list counts weekends only
		c, _ = NewCalendar(nil)
	}
	return c
}

// Program finds a program by ID.
func (r *Register) Program(id string) (*Program, bool) {
	for i := range r.Programs {
		if r.Programs[i].ID == id {
			return &r.Programs[i], true
		}
	}
	return nil, false
}

// Participant finds a participant by ID.
func (r *Register) Participant(id string) (*Participant, bool) {
	for i := range r.Participants {
		if r.Participants[i].ID == id {
			return &r.Participants[i], true
		}
	}
	return nil, false
}

// ---------- provider and rules ----------

var prefixForm = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{0,15}$`)

// SetProvider validates and saves the provider's details.
func (r *Register) SetProvider(p Provider) error {
	p.Name = clean(p.Name)
	p.CertPrefix = strings.ToUpper(strings.TrimSpace(p.CertPrefix))
	if p.CertPrefix != "" && !prefixForm.MatchString(p.CertPrefix) {
		return fmt.Errorf("certificate prefix %q: use capital letters, digits and hyphens only, up to 16", p.CertPrefix)
	}
	seen := map[string]bool{}
	for i := range p.Accreditations {
		a := &p.Accreditations[i]
		a.Number = clean(a.Number)
		if _, ok := ProfessionName(a.Profession); !ok {
			return fmt.Errorf("provider accreditation %d: %q is not a CPDAS profession code", i+1, a.Profession)
		}
		if seen[a.Profession] {
			return fmt.Errorf("provider accreditation for %s is listed twice", a.Profession)
		}
		seen[a.Profession] = true
		if a.Number == "" {
			return fmt.Errorf("provider accreditation for %s has no accreditation number", a.Profession)
		}
		if _, err := ParseDate(a.Expires); err != nil {
			return fmt.Errorf("provider accreditation for %s, expiry: %w", a.Profession, err)
		}
	}
	if p.Accreditations == nil {
		p.Accreditations = []ProviderAccreditation{}
	}
	r.Provider = p
	return nil
}

// SetRules saves the operator's rule values and holiday list. Changing a value
// clears its confirmation: a new figure has not been confirmed by anybody.
func (r *Register) SetRules(in []Rule, holidays []string) error {
	if _, err := NewCalendar(holidays); err != nil {
		return err
	}
	for _, x := range in {
		cur, ok := r.rule(x.Key)
		if !ok {
			return fmt.Errorf("%q is not a rule this tool knows", x.Key)
		}
		limit := 365
		if cur.Unit == "per cent" {
			limit = 100
		}
		if x.Value < 1 || x.Value > limit {
			return fmt.Errorf("%s: %d is outside 1 to %d %s", cur.Label, x.Value, limit, cur.Unit)
		}
		for i := range r.Rules {
			if r.Rules[i].Key == x.Key {
				if r.Rules[i].Value != x.Value {
					r.Rules[i].Value = x.Value
					r.Rules[i].Confirmed = false
				}
				if x.Confirmed {
					r.Rules[i].Confirmed = true
				} else {
					r.Rules[i].Confirmed = false
				}
			}
		}
	}
	norm := []string{}
	for _, h := range holidays {
		t, _ := ParseDate(h)
		d := t.Format(DateLayout)
		if !slices.Contains(norm, d) {
			norm = append(norm, d)
		}
	}
	sort.Strings(norm)
	r.Holidays = norm
	return nil
}

// ---------- programs ----------

// SaveProgram adds a program (empty ID) or replaces one. Sessions that already
// have attendance against them cannot be moved or removed, because the
// recorded times were taken against the old schedule. The result lists the
// live certificates that were issued from values this save changes, so the
// caller can show them before committing.
func (r *Register) SaveProgram(in Program) (Program, error) {
	if err := r.validateProgram(&in); err != nil {
		return Program{}, err
	}
	if in.ID == "" {
		in.ID = r.newID("g")
		for i := range in.Sessions {
			in.Sessions[i].ID = r.newID("s")
		}
		r.Programs = append(r.Programs, in)
		return in, nil
	}
	cur, ok := r.Program(in.ID)
	if !ok {
		return Program{}, fmt.Errorf("no program %q", in.ID)
	}
	keep := map[string]Session{}
	for _, s := range in.Sessions {
		if s.ID != "" {
			keep[s.ID] = s
		}
	}
	for _, old := range cur.Sessions {
		if !r.sessionHasAttendance(old.ID) {
			continue
		}
		now, still := keep[old.ID]
		if !still {
			return Program{}, fmt.Errorf("the session on %s has attendance recorded against it and cannot be removed", old.Date)
		}
		if now.Date != old.Date || now.Start != old.Start || now.End != old.End {
			return Program{}, fmt.Errorf("the session on %s has attendance recorded against it, so its date and times cannot change: the recorded times were taken against %s–%s", old.Date, old.Start, old.End)
		}
	}
	for i := range in.Sessions {
		if in.Sessions[i].ID == "" {
			in.Sessions[i].ID = r.newID("s")
		} else if !slices.ContainsFunc(cur.Sessions, func(s Session) bool { return s.ID == in.Sessions[i].ID }) {
			return Program{}, fmt.Errorf("session %q does not belong to this program", in.Sessions[i].ID)
		}
	}
	*cur = in
	return in, nil
}

// StaleCertificates lists the live certificates whose printed details no
// longer match the current records: units or accreditation number changed on
// the program, or the participant's name, profession or licence corrected.
// They stay valid as issued until revoked or reissued; this names them so the
// difference is never silent.
func (r *Register) StaleCertificates() []StaleCert {
	out := []StaleCert{}
	for _, c := range r.Certificates {
		if r.CertStatus(c.Number) != "live" {
			continue
		}
		var why []string
		if g, ok := r.Program(c.ProgramID); ok {
			if a, ok := g.accreditation(c.Profession); ok {
				if a.ApprovedUnits != c.Units {
					why = append(why, fmt.Sprintf("issued at %s units, the accreditation now says %s", c.Units.Units(), a.ApprovedUnits.Units()))
				}
				if a.Number != c.AccreditationNo {
					why = append(why, fmt.Sprintf("issued under accreditation no. %s, the program now says %s", c.AccreditationNo, a.Number))
				}
			} else {
				why = append(why, "the program no longer has an accreditation for "+c.Profession)
			}
			// A late attendance correction changes what the certificate was issued on.
			if att, sched := r.minutes(g, c.ParticipantID); att != c.AttendedMinutes {
				s := fmt.Sprintf("issued on %d attended minutes, the attendance register now says %d of %d", c.AttendedMinutes, att, sched)
				if att*100 < sched*c.RequiredPercent {
					s += fmt.Sprintf(" (%s), below the %d%% it was issued under", percent(att, sched), c.RequiredPercent)
				}
				why = append(why, s)
			}
			dates := []string{}
			for _, s := range g.Sessions {
				dates = append(dates, s.Date)
			}
			if !slices.Equal(dates, c.Dates) {
				why = append(why, fmt.Sprintf("printed dates %s, the program now runs on %s", strings.Join(c.Dates, ", "), strings.Join(dates, ", ")))
			}
		}
		if p, ok := r.Participant(c.ParticipantID); ok {
			if p.FullName() != c.Name {
				why = append(why, fmt.Sprintf("printed name %q, the participant record now says %q", c.Name, p.FullName()))
			}
			if p.Licence != c.Licence || p.Profession != c.Profession {
				why = append(why, "the participant's licence number or profession was corrected after issue")
			}
		}
		if len(why) > 0 {
			out = append(out, StaleCert{Number: c.Number, Why: why})
		}
	}
	return out
}

// StaleCert is one live certificate that differs from the current records.
type StaleCert struct {
	Number string   `json:"number"`
	Why    []string `json:"why"`
}

func (r *Register) sessionHasAttendance(id string) bool {
	return slices.ContainsFunc(r.Attendance, func(a AttendanceEntry) bool { return a.SessionID == id })
}

func (g *Program) accreditation(code string) (*ProgramAccreditation, bool) {
	for i := range g.Accreditations {
		if g.Accreditations[i].Profession == code {
			return &g.Accreditations[i], true
		}
	}
	return nil, false
}

func (r *Register) validateProgram(g *Program) error {
	g.Title = clean(g.Title)
	if g.Title == "" {
		return errors.New("the program needs a title")
	}
	if g.Nature != "" && !slices.Contains(ActivityTypes, g.Nature) {
		return fmt.Errorf("%q is not one of the activity types in sec. 3 of Res. No. 1948 s. 2025", g.Nature)
	}
	if g.Mode != "" && !slices.Contains(Modes, g.Mode) {
		return fmt.Errorf("%q is not face-to-face or online (video-on-demand is no longer accepted under sec. 9 of Res. No. 1948 s. 2025)", g.Mode)
	}
	if g.TargetParticipants < 0 || g.Fee < 0 {
		return errors.New("participants and fee cannot be negative")
	}
	outcomes := []string{}
	for _, o := range g.LearningOutcomes {
		if o = clean(o); o != "" {
			outcomes = append(outcomes, o)
		}
	}
	g.LearningOutcomes = outcomes
	dates := map[string]bool{}
	for i := range g.Sessions {
		s := &g.Sessions[i]
		t, err := ParseDate(s.Date)
		if err != nil {
			return fmt.Errorf("session %d: %w", i+1, err)
		}
		s.Date = t.Format(DateLayout)
		if s.End <= s.Start || s.Start < 0 || s.End > 24*60 {
			return fmt.Errorf("session on %s ends at %s, which is not after it starts at %s", s.Date, s.End, s.Start)
		}
		if dates[s.Date] {
			return fmt.Errorf("two sessions on %s: enter one session per day, from the first start to the last finish", s.Date)
		}
		dates[s.Date] = true
	}
	sort.SliceStable(g.Sessions, func(i, j int) bool { return g.Sessions[i].Date < g.Sessions[j].Date })
	for i := range g.Topics {
		t := &g.Topics[i]
		t.Title, t.ResourcePerson = clean(t.Title), clean(t.ResourcePerson)
		if t.Title == "" {
			return fmt.Errorf("topic %d has no title", i+1)
		}
		if t.Minutes < 1 || t.Minutes > 24*60 {
			return fmt.Errorf("topic %q: %d minutes is not a duration", t.Title, t.Minutes)
		}
	}
	for i := range g.ResourcePersons {
		p := &g.ResourcePersons[i]
		p.Name = clean(p.Name)
		if p.Name == "" {
			return fmt.Errorf("resource person %d has no name", i+1)
		}
		if p.Licence != "" {
			if _, err := checkLicence(p.Licence); err != nil {
				return fmt.Errorf("resource person %s: %w", p.Name, err)
			}
		}
	}
	seen := map[string]bool{}
	for i := range g.Accreditations {
		a := &g.Accreditations[i]
		if _, ok := ProfessionName(a.Profession); !ok {
			return fmt.Errorf("%q is not a CPDAS profession code", a.Profession)
		}
		if seen[a.Profession] {
			return fmt.Errorf("the program lists %s twice", a.Profession)
		}
		seen[a.Profession] = true
		a.Number = clean(a.Number)
		if a.Status == "" {
			a.Status = StatusDraft
		}
		switch a.Status {
		case StatusDraft, StatusSubmitted, StatusProvisional, StatusDisapproved:
		case StatusApproved:
			if a.Number == "" {
				return fmt.Errorf("%s: an approved program needs the accreditation number from PRC's notice", a.Profession)
			}
			if a.ApprovedUnits <= 0 {
				return fmt.Errorf("%s: type the CPD units PRC approved; the tool never works them out", a.Profession)
			}
			if _, err := ParseDate(a.ApprovedOn); err != nil {
				return fmt.Errorf("%s, approval date: %w", a.Profession, err)
			}
			if len(g.Sessions) == 0 {
				return fmt.Errorf("%s: enter the dates PRC approved before recording the approval, so the approval covers those dates and no others", a.Profession)
			}
			for _, d := range a.ApprovedDates {
				if _, err := ParseDate(d); err != nil {
					return fmt.Errorf("%s, approved dates: %w", a.Profession, err)
				}
			}
			if len(a.ApprovedDates) == 0 {
				// An approval recorded now covers the schedule as it stands now.
				for _, s := range g.Sessions {
					a.ApprovedDates = append(a.ApprovedDates, s.Date)
				}
			}
		default:
			return fmt.Errorf("%q is not a status", a.Status)
		}
		if a.Status != StatusApproved {
			a.ApprovedUnits, a.ApprovedDates = 0, nil
		}
	}
	if g.Checklist == nil {
		g.Checklist = map[string]string{}
	}
	for k := range g.Checklist {
		if !slices.ContainsFunc(ProgramChecklist, func(c ChecklistItem) bool { return c.Key == k }) {
			return fmt.Errorf("%q is not a checklist item", k)
		}
	}
	return nil
}

// ---------- participants ----------

var licenceForm = regexp.MustCompile(`^\d{1,10}$`)

// checkLicence accepts a PRC registration number as digits, keeping any
// leading zeros as typed, and returns the matching key with them removed, so
// 0123456 and 123456 are recognised as the same licence.
func checkLicence(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if !licenceForm.MatchString(s) {
		return "", fmt.Errorf("licence number %q: type the digits on the PRC card only, with no letters, spaces or dashes", raw)
	}
	k := strings.TrimLeft(s, "0")
	if k == "" {
		return "", fmt.Errorf("licence number %q is all zeros", raw)
	}
	return k, nil
}

func personKey(profession, licence string) string {
	k, _ := checkLicence(licence)
	return profession + "/" + k
}

// nameKey folds case, spaces and punctuation so "Dela Cruz" and "dela cruz."
// compare equal.
func nameKey(p Participant) string {
	var b strings.Builder
	for _, r := range strings.ToLower(p.First + p.Last) {
		if r >= 'a' && r <= 'z' || r > 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func checkName(label, s string, required bool) (string, error) {
	s = clean(s)
	if required && s == "" {
		return "", fmt.Errorf("%s is required", label)
	}
	if s != "" && strings.ContainsAny(s[:1], "=+-@") {
		return "", fmt.Errorf("%s %q cannot start with %q", label, s, s[:1])
	}
	return s, nil
}

// SaveParticipant registers a participant (empty ID) or corrects one. The same
// licence under the same profession cannot be registered twice for one
// program, however it was typed.
func (r *Register) SaveParticipant(in Participant) (Participant, error) {
	var err error
	if in.First, err = checkName("first name", in.First, true); err != nil {
		return Participant{}, err
	}
	if in.Middle, err = checkName("middle name", in.Middle, false); err != nil {
		return Participant{}, err
	}
	if in.Last, err = checkName("last name", in.Last, true); err != nil {
		return Participant{}, err
	}
	if _, ok := ProfessionName(in.Profession); !ok {
		return Participant{}, fmt.Errorf("%q is not a CPDAS profession code", in.Profession)
	}
	if _, err := checkLicence(in.Licence); err != nil {
		return Participant{}, err
	}
	in.Licence = strings.TrimSpace(in.Licence)
	g, ok := r.Program(in.ProgramID)
	if !ok {
		return Participant{}, fmt.Errorf("no program %q", in.ProgramID)
	}
	if _, ok := g.accreditation(in.Profession); !ok {
		return Participant{}, fmt.Errorf("this program has no application for %s: add that profession to the program first", in.Profession)
	}
	key := personKey(in.Profession, in.Licence)
	for _, p := range r.Participants {
		if p.ProgramID == in.ProgramID && p.ID != in.ID && personKey(p.Profession, p.Licence) == key {
			return Participant{}, fmt.Errorf("%s licence %s is already registered for this program as %s (licence typed %s)", in.Profession, in.Licence, p.FullName(), p.Licence)
		}
	}
	if in.ID == "" {
		in.ID = r.newID("p")
		in.RegisteredAt = Now().Format(time.RFC3339)
		r.Participants = append(r.Participants, in)
		return in, nil
	}
	cur, ok := r.Participant(in.ID)
	if !ok || cur.ProgramID != in.ProgramID {
		return Participant{}, fmt.Errorf("no participant %q in this program", in.ID)
	}
	in.RegisteredAt = cur.RegisteredAt
	*cur = in
	return in, nil
}

// LookAlikes lists pairs of participants in a program whose names fold to the
// same letters but whose licence numbers differ — one person typed twice, or
// two people with the same name. Either way a human should look.
func (r *Register) LookAlikes(programID string) [][2]string {
	out := [][2]string{}
	byName := map[string]Participant{}
	for _, p := range r.Participants {
		if p.ProgramID != programID {
			continue
		}
		k := nameKey(p)
		if q, ok := byName[k]; ok {
			out = append(out, [2]string{q.ID, p.ID})
			continue
		}
		byName[k] = p
	}
	return out
}

// ---------- attendance ----------

// AttendanceInput is one row typed on the attendance sheet.
type AttendanceInput struct {
	ParticipantID string `json:"participantId"`
	In            string `json:"in"`
	Out           string `json:"out"`
	Absent        bool   `json:"absent"`
}

// RecordAttendance appends what was typed for one session. A row identical to
// what is already effective adds nothing; a different row is appended as a
// correction that supersedes the current entry. Returns how many entries were
// appended.
func (r *Register) RecordAttendance(programID, sessionID string, rows []AttendanceInput) (int, error) {
	g, ok := r.Program(programID)
	if !ok {
		return 0, fmt.Errorf("no program %q", programID)
	}
	if !slices.ContainsFunc(g.Sessions, func(s Session) bool { return s.ID == sessionID }) {
		return 0, fmt.Errorf("no session %q in this program", sessionID)
	}
	type parsed struct {
		pid     string
		in, out Clock
		absent  bool
	}
	var todo []parsed
	for _, row := range rows {
		p, ok := r.Participant(row.ParticipantID)
		if !ok || p.ProgramID != programID {
			return 0, fmt.Errorf("participant %q is not registered for this program", row.ParticipantID)
		}
		x := parsed{pid: p.ID, absent: row.Absent}
		if !row.Absent {
			var err error
			if x.in, err = ParseClock(row.In); err != nil {
				return 0, fmt.Errorf("%s, time in: %w", p.FullName(), err)
			}
			if x.out, err = ParseClock(row.Out); err != nil {
				return 0, fmt.Errorf("%s, time out: %w", p.FullName(), err)
			}
			if x.out <= x.in {
				return 0, fmt.Errorf("%s: time out %s is not after time in %s", p.FullName(), x.out, x.in)
			}
		}
		todo = append(todo, x)
	}
	effective := r.EffectiveAttendance(programID)
	added := 0
	now := Now().Format(time.RFC3339)
	for _, x := range todo {
		cur, has := effective[[2]string{x.pid, sessionID}]
		if has && cur.Absent == x.absent && (x.absent || cur.In == x.in && cur.Out == x.out) {
			continue
		}
		e := AttendanceEntry{ID: r.newID("a"), ProgramID: programID, ParticipantID: x.pid, SessionID: sessionID,
			In: x.in, Out: x.out, Absent: x.absent, RecordedAt: now}
		if has {
			e.Supersedes = cur.ID
		}
		r.Attendance = append(r.Attendance, e)
		added++
	}
	return added, nil
}

// EffectiveAttendance is, for each participant and session, the entry no other
// entry supersedes. It depends only on which entry supersedes which, never on
// the order the entries sit in the file, so a correction typed late gives the
// same answer as one typed in order.
func (r *Register) EffectiveAttendance(programID string) map[[2]string]AttendanceEntry {
	superseded := map[string]bool{}
	for _, a := range r.Attendance {
		if a.Supersedes != "" {
			superseded[a.Supersedes] = true
		}
	}
	out := map[[2]string]AttendanceEntry{}
	for _, a := range r.Attendance {
		if a.ProgramID != programID || superseded[a.ID] {
			continue
		}
		k := [2]string{a.ParticipantID, a.SessionID}
		if prev, dup := out[k]; dup && idNum(prev.ID) > idNum(a.ID) {
			continue
		}
		out[k] = a
	}
	return out
}

// ---------- helpers ----------

// idNum is the counter inside an ID such as "a12".
func idNum(id string) int {
	n, _ := strconv.Atoi(strings.TrimLeft(id, "abcdefghijklmnopqrstuvwxyz"))
	return n
}

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

func joinNonEmpty(parts ...string) string {
	var keep []string
	for _, p := range parts {
		if p = clean(p); p != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, " ")
}

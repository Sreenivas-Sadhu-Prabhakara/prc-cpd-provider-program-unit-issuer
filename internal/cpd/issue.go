package cpd

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Verdict says whether one participant can be issued a certificate now, and
// every reason they cannot. It is never a bare yes or no: the units, the
// accreditation and the attendance it rests on travel with it.
type Verdict struct {
	ParticipantID    string     `json:"participantId"`
	Name             string     `json:"name"`
	Profession       string     `json:"profession"`
	Licence          string     `json:"licence"`
	AttendedMinutes  int        `json:"attendedMinutes"`
	ScheduledMinutes int        `json:"scheduledMinutes"`
	RequiredPercent  int        `json:"requiredPercent"`
	RuleConfirmed    bool       `json:"ruleConfirmed"`
	MetAttendance    bool       `json:"metAttendance"`
	Units            Hundredths `json:"units"`
	UnitsText        string     `json:"unitsText"`
	AccreditationNo  string     `json:"accreditationNo"`
	LiveCertificate  string     `json:"liveCertificate"`
	CanIssue         bool       `json:"canIssue"`
	Reasons          []string   `json:"reasons"`
}

// Evaluate works out the verdict for one participant as of today.
func (r *Register) Evaluate(pid string, today string) Verdict {
	p, ok := r.Participant(pid)
	if !ok {
		return Verdict{ParticipantID: pid, Reasons: []string{"no such participant"}}
	}
	g, _ := r.Program(p.ProgramID)
	v := Verdict{ParticipantID: p.ID, Name: p.FullName(), Profession: p.Profession, Licence: p.Licence, Reasons: []string{}}
	no := func(f string, a ...any) { v.Reasons = append(v.Reasons, fmt.Sprintf(f, a...)) }

	share, _ := r.rule(RuleAttendShare)
	v.RequiredPercent, v.RuleConfirmed = share.Value, share.Confirmed
	if !share.Confirmed {
		no("the attendance rule (%d%% of the scheduled minutes) has not been confirmed under Rules & holidays; no certificate is issued on an unconfirmed rule", share.Value)
	}

	v.AttendedMinutes, v.ScheduledMinutes = r.minutes(g, p.ID)
	if len(g.Sessions) == 0 {
		no("the program has no sessions")
	} else {
		// Whole-minute integers on both sides: no rounding can lift a participant over the line.
		v.MetAttendance = v.AttendedMinutes*100 >= v.ScheduledMinutes*share.Value
		if !v.MetAttendance {
			no("attended %d of %d scheduled minutes (%s); the rule asks for %d%%", v.AttendedMinutes, v.ScheduledMinutes, percent(v.AttendedMinutes, v.ScheduledMinutes), share.Value)
		}
		last := g.Sessions[len(g.Sessions)-1].Date
		if today < last {
			no("the program runs until %s; certificates are issued after it has been conducted", last)
		}
	}

	a, ok := g.accreditation(p.Profession)
	switch {
	case !ok:
		no("the program has no application for %s", p.Profession)
	case a.Status != StatusApproved:
		no("the %s application is %s, not approved: units can be awarded only on PRC's approval", p.Profession, a.Status)
	default:
		v.Units, v.UnitsText, v.AccreditationNo = a.ApprovedUnits, a.ApprovedUnits.Units(), a.Number
		for _, s := range g.Sessions {
			if !slices.Contains(a.ApprovedDates, s.Date) {
				no("the session on %s is not among the dates the %s approval covered (%s); a change of date needs the CPD Council's approval (Res. No. 1553 s. 2022)", s.Date, p.Profession, strings.Join(a.ApprovedDates, ", "))
			}
		}
		// A day dropped from the schedule is a change of date too: the units were approved for the whole program.
		for _, d := range a.ApprovedDates {
			if !slices.ContainsFunc(g.Sessions, func(s Session) bool { return s.Date == d }) {
				no("the %s approval covered %s, which is no longer in the schedule; the approved units are for the program as approved, and a change of date needs the CPD Council's approval (Res. No. 1553 s. 2022)", p.Profession, d)
			}
		}
	}

	if pa, ok := r.providerAccreditation(p.Profession); !ok {
		no("the provider has no accreditation recorded with the %s CPD Council", p.Profession)
	} else if len(g.Sessions) > 0 && pa.Expires < g.Sessions[len(g.Sessions)-1].Date {
		no("the provider's %s accreditation %s expired on %s, before the program ended", p.Profession, pa.Number, pa.Expires)
	}

	key := personKey(p.Profession, p.Licence)
	for _, q := range r.Participants {
		if q.ProgramID == p.ProgramID && q.ID != p.ID && personKey(q.Profession, q.Licence) == key {
			no("the same licence is registered twice in this program (%s)", q.FullName())
		}
	}
	if r.Provider.Name == "" || r.Provider.CertPrefix == "" {
		no("enter the provider's name and certificate prefix under Provider")
	}
	if n := r.liveCertificateFor(p.ID); n != "" {
		v.LiveCertificate = n
		no("certificate %s is already issued to this participant", n)
	}
	v.CanIssue = len(v.Reasons) == 0
	return v
}

// minutes is what one participant attended inside the sessions, and the total
// scheduled, from the effective attendance.
func (r *Register) minutes(g *Program, pid string) (attended, scheduled int) {
	effective := r.EffectiveAttendance(g.ID)
	for _, s := range g.Sessions {
		scheduled += s.Minutes()
		if e, ok := effective[[2]string{pid, s.ID}]; ok && !e.Absent {
			attended += Overlap(e.In, e.Out, s.Start, s.End)
		}
	}
	return attended, scheduled
}

func percent(a, b int) string {
	if b == 0 {
		return "0%"
	}
	// One decimal place, truncated, from integers.
	t := a * 1000 / b
	return fmt.Sprintf("%d.%d%%", t/10, t%10)
}

func (r *Register) providerAccreditation(code string) (ProviderAccreditation, bool) {
	for _, a := range r.Provider.Accreditations {
		if a.Profession == code {
			return a, true
		}
	}
	return ProviderAccreditation{}, false
}

// CertStatus is "live", "revoked", "superseded" or "" for an unknown number.
func (r *Register) CertStatus(number string) string {
	if !slices.ContainsFunc(r.Certificates, func(c Certificate) bool { return c.Number == number }) {
		return ""
	}
	if slices.ContainsFunc(r.Revocations, func(x Revocation) bool { return x.Number == number }) {
		return "revoked"
	}
	if slices.ContainsFunc(r.Certificates, func(c Certificate) bool { return c.Supersedes == number }) {
		return "superseded"
	}
	return "live"
}

func (r *Register) liveCertificateFor(pid string) string {
	for _, c := range r.Certificates {
		if c.ParticipantID == pid && r.CertStatus(c.Number) == "live" {
			return c.Number
		}
	}
	return ""
}

// Issue issues a certificate to each named participant who can have one, and
// returns the certificates made and the verdicts of those refused. Numbers run
// in one sequence per year of issue and are never reused: a revoked number
// stays taken.
func (r *Register) Issue(pids []string) ([]Certificate, []Verdict) {
	today := Today()
	made, refused := []Certificate{}, []Verdict{}
	for _, pid := range pids {
		v := r.Evaluate(pid, today)
		if !v.CanIssue {
			refused = append(refused, v)
			continue
		}
		made = append(made, r.mint(pid, v, "", ""))
	}
	return made, refused
}

func (r *Register) mint(pid string, v Verdict, supersedes, reason string) Certificate {
	now := Now()
	p, _ := r.Participant(pid)
	g, _ := r.Program(p.ProgramID)
	pa, _ := r.providerAccreditation(p.Profession)
	name, _ := ProfessionName(p.Profession)
	year := now.Year()
	seq := 1
	for _, c := range r.Certificates {
		if c.Year == year && c.Seq >= seq {
			seq = c.Seq + 1
		}
	}
	c := Certificate{
		Number: fmt.Sprintf("%s-%d-%05d", r.Provider.CertPrefix, year, seq), Year: year, Seq: seq,
		ProgramID: g.ID, ParticipantID: p.ID, Name: p.FullName(), Profession: p.Profession, ProfessionName: name,
		Licence: p.Licence, ProgramTitle: g.Title, Nature: g.Nature, Mode: g.Mode, Venue: strings.Join(slices.DeleteFunc([]string{clean(g.Venue), clean(g.Address)}, func(x string) bool { return x == "" }), ", "),
		AccreditationNo: v.AccreditationNo, Units: v.Units, ProviderName: r.Provider.Name, ProviderAccNo: pa.Number,
		Signatory: r.Provider.Signatory, SignatoryTitle: r.Provider.SignatoryTitle,
		AttendedMinutes: v.AttendedMinutes, ScheduledMinutes: v.ScheduledMinutes, RequiredPercent: v.RequiredPercent,
		IssuedOn: now.Format(DateLayout), RecordedAt: now.Format(time.RFC3339), Supersedes: supersedes, Reason: reason,
	}
	for _, s := range g.Sessions {
		c.Dates = append(c.Dates, s.Date)
	}
	if g.Mode == "online" {
		c.Venue = "online"
	}
	r.Certificates = append(r.Certificates, c)
	return c
}

// Revoke withdraws a live certificate. The certificate stays on the register.
func (r *Register) Revoke(number, reason string) error {
	reason = clean(reason)
	if reason == "" {
		return errors.New("say why the certificate is revoked")
	}
	switch r.CertStatus(number) {
	case "":
		return fmt.Errorf("no certificate %q", number)
	case "live":
	default:
		return fmt.Errorf("certificate %s is already %s", number, r.CertStatus(number))
	}
	r.Revocations = append(r.Revocations, Revocation{Number: number, Reason: reason, RecordedAt: Now().Format(time.RFC3339)})
	return nil
}

// Reissue replaces a live certificate with a new one, under a new number, made
// from the records as they stand now — after a name or licence correction, say.
// The participant must still qualify on every rule.
func (r *Register) Reissue(number, reason string) (Certificate, error) {
	reason = clean(reason)
	if reason == "" {
		return Certificate{}, errors.New("say why the certificate is reissued")
	}
	if st := r.CertStatus(number); st != "live" {
		if st == "" {
			return Certificate{}, fmt.Errorf("no certificate %q", number)
		}
		return Certificate{}, fmt.Errorf("certificate %s is %s and cannot be reissued", number, st)
	}
	var old Certificate
	for _, c := range r.Certificates {
		if c.Number == number {
			old = c
		}
	}
	v := r.Evaluate(old.ParticipantID, Today())
	// The only acceptable reason left is the live certificate being replaced.
	rest := slices.DeleteFunc(slices.Clone(v.Reasons), func(s string) bool { return v.LiveCertificate != "" && strings.Contains(s, v.LiveCertificate) })
	if len(rest) > 0 {
		return Certificate{}, fmt.Errorf("cannot reissue %s: %s", number, strings.Join(rest, "; "))
	}
	return r.mint(old.ParticipantID, v, number, reason), nil
}

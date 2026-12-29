package cpd

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
)

// Deadline is one post-activity period counted from the program's last date.
type Deadline struct {
	Rule   Rule   `json:"rule"`
	Due    string `json:"due"`
	Passed bool   `json:"passed"`
	Done   string `json:"done"`
}

// Report is the post-activity report: what the completion report in CPDAS asks
// for (program schedule, actual total number of participants, executive
// summary, proceedings — CPDAS provider manual, March 2024), the deadlines that
// run from the last date, and the counts and lists behind the certificates.
type Report struct {
	Dates           []string         `json:"dates"`
	Deadlines       []Deadline       `json:"deadlines"`
	Registered      int              `json:"registered"`
	Attended        int              `json:"attended"`
	Qualified       int              `json:"qualified"`
	Issued          int              `json:"issued"`
	ByProfession    []ProfessionLine `json:"byProfession"`
	NotIssued       []Verdict        `json:"notIssued"`
	NoAttendance    []string         `json:"noAttendance"`
	HolidaysEntered int              `json:"holidaysEntered"`
}

// ProfessionLine is one row of the per-profession summary.
type ProfessionLine struct {
	Profession    string `json:"profession"`
	Accreditation string `json:"accreditation"`
	Units         string `json:"units"`
	Registered    int    `json:"registered"`
	Attended      int    `json:"attended"`
	Issued        int    `json:"issued"`
}

// BuildReport assembles the post-activity report for a program.
func (r *Register) BuildReport(g *Program, today string) Report {
	rep := Report{Dates: []string{}, Deadlines: []Deadline{}, ByProfession: []ProfessionLine{}, NotIssued: []Verdict{}, NoAttendance: []string{}}
	for _, s := range g.Sessions {
		rep.Dates = append(rep.Dates, s.Date)
	}
	cal := r.Calendar()
	rep.HolidaysEntered = cal.HolidayCount()
	if len(rep.Dates) > 0 {
		last, _ := ParseDate(rep.Dates[len(rep.Dates)-1])
		for _, key := range []string{RuleAttendanceSheet, RuleCertificates, RuleCompletion} {
			x, _ := r.rule(key)
			due := last.AddDate(0, 0, x.Value)
			if x.Unit == "working days" {
				due = cal.AddWorkingDays(last, x.Value)
			}
			d := Deadline{Rule: x, Due: due.Format(DateLayout)}
			d.Passed = today > d.Due
			rep.Deadlines = append(rep.Deadlines, d)
		}
	}

	effective := r.EffectiveAttendance(g.ID)
	lines := map[string]*ProfessionLine{}
	for _, a := range g.Accreditations {
		l := &ProfessionLine{Profession: a.Profession, Accreditation: a.Number}
		if a.Status == StatusApproved {
			l.Units = a.ApprovedUnits.Units()
		}
		lines[a.Profession] = l
	}
	for _, p := range r.Participants {
		if p.ProgramID != g.ID {
			continue
		}
		rep.Registered++
		l := lines[p.Profession]
		if l != nil {
			l.Registered++
		}
		came := false
		for _, s := range g.Sessions {
			if e, ok := effective[[2]string{p.ID, s.ID}]; ok && !e.Absent && Overlap(e.In, e.Out, s.Start, s.End) > 0 {
				came = true
			}
		}
		if came {
			rep.Attended++
			if l != nil {
				l.Attended++
			}
		} else {
			rep.NoAttendance = append(rep.NoAttendance, p.FullName())
		}
		v := r.Evaluate(p.ID, today)
		if v.MetAttendance {
			rep.Qualified++
		}
		if v.LiveCertificate != "" {
			rep.Issued++
			if l != nil {
				l.Issued++
			}
		} else if came {
			rep.NotIssued = append(rep.NotIssued, v)
		}
	}
	for _, l := range lines {
		rep.ByProfession = append(rep.ByProfession, *l)
	}
	sort.Slice(rep.ByProfession, func(i, j int) bool { return rep.ByProfession[i].Profession < rep.ByProfession[j].Profession })
	return rep
}

// AttendanceHeader is the column order of the CPDAS attendance upload
// template, as the CPDAS provider manual (March 2024) shows it. CPDAS asks for
// an .xls file; this tool writes the same columns as CSV, which the provider
// opens in a spreadsheet and saves as .xls. This is the only place the layout
// is written down.
var AttendanceHeader = []string{"First name", "Middle name", "Last name", "Profession Code", "License No.", "Time in", "Time out", "Unit/s Earned"}

// WriteAttendanceCSV writes one session's attendance in the CPDAS column order.
// Absent participants are left out. Unit/s Earned is the units on the
// participant's live certificate, or the approved units if one could be issued
// now, and 0 otherwise.
func (r *Register) WriteAttendanceCSV(w io.Writer, g *Program, sessionID string, today string) error {
	i := slices.IndexFunc(g.Sessions, func(s Session) bool { return s.ID == sessionID })
	if i < 0 {
		return errors.New("no such session in this program")
	}
	effective := r.EffectiveAttendance(g.ID)
	out := csv.NewWriter(w)
	if err := out.Write(AttendanceHeader); err != nil {
		return err
	}
	for _, p := range r.Participants {
		if p.ProgramID != g.ID {
			continue
		}
		e, ok := effective[[2]string{p.ID, sessionID}]
		if !ok || e.Absent {
			continue
		}
		// Units only where a certificate is live or could be issued now: meeting
		// the attendance share alone is not enough while any other check fails.
		units := "0"
		if v := r.Evaluate(p.ID, today); v.LiveCertificate != "" {
			for _, c := range r.Certificates {
				if c.Number == v.LiveCertificate {
					units = c.Units.Units()
				}
			}
		} else if v.CanIssue {
			units = v.Units.Units()
		}
		if err := out.Write([]string{p.First, p.Middle, p.Last, p.Profession, p.Licence, e.In.TwelveHour(), e.Out.TwelveHour(), units}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// WriteCertificatesCSV writes the certificate register for one program, every
// certificate ever issued, with its status.
func (r *Register) WriteCertificatesCSV(w io.Writer, programID string) error {
	out := csv.NewWriter(w)
	_ = out.Write([]string{"Certificate No.", "Status", "Issued on", "Name", "Profession Code", "License No.", "Program accreditation No.", "CPD units", "Supersedes", "Reason", "Recorded at"})
	for _, c := range r.Certificates {
		if c.ProgramID != programID {
			continue
		}
		if err := out.Write([]string{c.Number, r.CertStatus(c.Number), c.IssuedOn, c.Name, c.Profession, c.Licence, c.AccreditationNo, c.Units.Units(), c.Supersedes, c.Reason, c.RecordedAt}); err != nil {
			return err
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return fmt.Errorf("writing the certificate register: %w", err)
	}
	return nil
}

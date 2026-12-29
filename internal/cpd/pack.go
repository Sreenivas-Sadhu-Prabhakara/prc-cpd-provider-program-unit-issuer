package cpd

import (
	"fmt"
	"slices"
)

// Pack is the application pack for one program and one profession's CPD
// Council: the Annex C fields, the program of activities, the hours set beside
// the proposed units, the checklist, the filing deadline and what is missing.
// It is a working draft to copy into CPDAS, which is where the application is
// actually filed (Res. No. 1948 s. 2025, sec. 1(4)).
type Pack struct {
	Profession       string          `json:"profession"`
	ProfessionName   string          `json:"professionName"`
	ProviderAccNo    string          `json:"providerAccNo"`
	ProviderExpires  string          `json:"providerExpires"`
	Dates            []string        `json:"dates"`
	ScheduledMinutes int             `json:"scheduledMinutes"`
	TopicMinutes     int             `json:"topicMinutes"`
	ProposedUnits    string          `json:"proposedUnits"`
	Status           string          `json:"status"`
	FileBy           string          `json:"fileBy"`
	DaysToFile       int             `json:"daysToFile"`
	LeadRule         Rule            `json:"leadRule"`
	HolidaysEntered  int             `json:"holidaysEntered"`
	Checklist        []PackChecklist `json:"checklist"`
	Missing          []string        `json:"missing"`
	Warnings         []string        `json:"warnings"`
}

// PackChecklist is one checklist line with the provider's document reference.
type PackChecklist struct {
	ChecklistItem
	Ref     string `json:"ref"`
	Applies bool   `json:"applies"`
}

// BuildPack assembles the pack for one profession of one program.
func (r *Register) BuildPack(g *Program, code string, today string) Pack {
	name, _ := ProfessionName(code)
	pk := Pack{Profession: code, ProfessionName: name, Missing: []string{}, Warnings: []string{}, Checklist: []PackChecklist{}}
	miss := func(f string, a ...any) { pk.Missing = append(pk.Missing, fmt.Sprintf(f, a...)) }
	warn := func(f string, a ...any) { pk.Warnings = append(pk.Warnings, fmt.Sprintf(f, a...)) }

	a, _ := g.accreditation(code)
	if a != nil {
		pk.Status = a.Status
		if a.ProposedUnits > 0 {
			pk.ProposedUnits = a.ProposedUnits.Units()
		}
	}
	for _, s := range g.Sessions {
		pk.Dates = append(pk.Dates, s.Date)
		pk.ScheduledMinutes += s.Minutes()
	}
	for _, t := range g.Topics {
		pk.TopicMinutes += t.Minutes
	}

	if pa, ok := r.providerAccreditation(code); ok {
		pk.ProviderAccNo, pk.ProviderExpires = pa.Number, pa.Expires
		if len(pk.Dates) > 0 && pa.Expires < pk.Dates[len(pk.Dates)-1] {
			miss("the provider's %s accreditation expires on %s, before the program's last date", code, pa.Expires)
		}
	} else {
		miss("no provider accreditation recorded with the %s CPD Council (Annex A of Res. No. 1948 s. 2025)", code)
	}
	if r.Provider.Name == "" {
		miss("name of provider")
	}
	if r.Provider.FocalPerson == "" {
		miss("name of CPD focal person")
	}
	if r.Provider.Contact == "" || r.Provider.Email == "" {
		miss("focal person's contact number and e-mail address")
	}
	if g.Nature == "" {
		miss("nature of the program (conference, convention, forum, seminar, training, workshop or educational tour)")
	}
	switch g.Mode {
	case "face-to-face":
		if g.Venue == "" || g.Address == "" {
			miss("venue and address")
		}
	case "online":
		if g.OnlineLink == "" {
			miss("the online link")
		}
	default:
		miss("face-to-face or online")
	}
	if g.Description == "" {
		miss("program description")
	}
	if len(g.LearningOutcomes) == 0 {
		miss("learning outcomes")
	}
	if g.TargetParticipants == 0 {
		miss("number of target participants")
	}
	if len(g.Sessions) == 0 {
		miss("dates to be offered")
	}
	if len(g.Topics) == 0 {
		miss("program of activities: the topics, each with its duration and resource person")
	}
	if pk.ProposedUnits == "" {
		miss("the units you propose for %s", code)
	}
	names := []string{}
	for _, p := range g.ResourcePersons {
		names = append(names, p.Name)
		if p.ResumeRef == "" {
			miss("resume of %s", p.Name)
		}
	}
	for _, t := range g.Topics {
		if t.ResourcePerson == "" {
			miss("resource person for the topic %q", t.Title)
		} else if !slices.Contains(names, t.ResourcePerson) {
			miss("%s, resource person for %q, is not in the list of resource persons", t.ResourcePerson, t.Title)
		}
	}
	if pk.TopicMinutes > pk.ScheduledMinutes && pk.ScheduledMinutes > 0 {
		warn("the topics add up to %s but the sessions are scheduled for only %s", hm(pk.TopicMinutes), hm(pk.ScheduledMinutes))
	}

	foreign := slices.ContainsFunc(g.ResourcePersons, func(p ResourcePerson) bool { return p.Foreign })
	for _, item := range ProgramChecklist {
		applies := item.OnlyIf == "" || item.OnlyIf == "foreign" && foreign || item.OnlyIf == "online" && g.Mode == "online"
		ref := g.Checklist[item.Key]
		pk.Checklist = append(pk.Checklist, PackChecklist{ChecklistItem: item, Ref: ref, Applies: applies})
		if applies && ref == "" {
			miss("checklist: %s", item.Text)
		}
	}

	lead, _ := r.rule(RuleApplicationLead)
	pk.LeadRule = lead
	cal := r.Calendar()
	pk.HolidaysEntered = cal.HolidayCount()
	if len(pk.Dates) > 0 {
		first, _ := ParseDate(pk.Dates[0])
		fileBy := cal.AddWorkingDays(first, -lead.Value)
		pk.FileBy = fileBy.Format(DateLayout)
		if t, err := ParseDate(today); err == nil {
			pk.DaysToFile = int(fileBy.Sub(t).Hours() / 24)
		}
		if today > pk.FileBy {
			warn("the filing date %s has passed: %d working days before %s cannot now be met. Move the program or ask the CPD Council", pk.FileBy, lead.Value, pk.Dates[0])
		}
		if pk.HolidaysEntered == 0 {
			warn("no holidays are entered, so the filing date counts only weekends. A holiday in between makes the real date earlier: enter the proclaimed holidays under Rules & holidays")
		}
	}
	return pk
}

func hm(min int) string { return fmt.Sprintf("%dh %02dm", min/60, min%60) }

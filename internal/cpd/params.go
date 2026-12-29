package cpd

// Every rule figure this tool uses lives in this file. Each carries the
// issuance it was read from and the date it was read. The operator can change
// every one of them inside the tool and must confirm each before it stops being
// shown as unconfirmed. The figure that decides who gets units — the share of
// the program a participant must attend — has no published source this tool
// could find, ships unconfirmed, and blocks certificate issue until the
// operator sets and confirms it.
//
// Read on 29 December 2026 from:
//   - PRC Resolution No. 1948 s. 2025, Revised Guidelines on the Processing of
//     Applications for Accreditation of CPD Providers and their CPD Programs,
//     done 6 February 2025, effective 1 March 2025 (scanned text and annexes).
//   - PRC Resolution No. 1553 s. 2022, New Prescriptive Periods for CPD
//     Transactions, done 5 September 2022, effective 14 November 2022.
//   - CPDAS provider manual (cpdas.prc.gov.ph/documents/manual.provider.pdf),
//     slide deck dated 22 March 2024.

const (
	src1948    = "PRC Res. No. 1948 s. 2025, sec. 1(3) (effective 1 March 2025); same period in Res. No. 1553 s. 2022"
	src1553    = "PRC Res. No. 1553 s. 2022, table of prescriptive periods (effective 14 November 2022)"
	urlRes1948 = "https://www.prc.gov.ph/sites/default/files/2025-1948%20%20published%20Revised%20Guidelines%20On%20The%20Processing%20Of%20Applications%20For%20Accreditation_merged.pdf"
	urlRes1553 = "https://www.pap.ph/file/documents/prc-2022-1553.pdf"
)

// Rule is one figure with where it came from.
type Rule struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Value     int    `json:"value"`
	Unit      string `json:"unit"` // "working days", "calendar days", "per cent"
	Source    string `json:"source"`
	SourceURL string `json:"sourceUrl"`
	// Sourced is false where this tool found no published figure.
	Sourced bool `json:"sourced"`
	// Confirmed is the operator's own confirmation that the value is current.
	Confirmed bool `json:"confirmed"`
}

// Rule keys.
const (
	RuleApplicationLead = "application-lead"
	RuleAttendanceSheet = "attendance-upload"
	RuleCertificates    = "certificate-issue"
	RuleCompletion      = "completion-report"
	RuleAttendShare     = "attendance-share"
)

// DefaultRules is the starting set.
func DefaultRules() []Rule {
	return []Rule{
		{Key: RuleApplicationLead, Label: "File the program application at least this long before the first date offered",
			Value: 30, Unit: "working days", Source: src1948, SourceURL: urlRes1948, Sourced: true},
		{Key: RuleAttendanceSheet, Label: "Upload or encode the attendance sheet in CPDAS within",
			Value: 10, Unit: "calendar days", Source: src1553 + "; face-to-face and online", SourceURL: urlRes1553, Sourced: true},
		{Key: RuleCertificates, Label: "Issue certificates of attendance within",
			Value: 15, Unit: "working days", Source: src1553, SourceURL: urlRes1553, Sourced: true},
		{Key: RuleCompletion, Label: "Submit the completion report and supporting documents within",
			Value: 30, Unit: "calendar days", Source: src1553 + "; the CPDAS manual (March 2024) also asks for a hard copy at the nearest PRC office", SourceURL: urlRes1553, Sourced: true},
		{Key: RuleAttendShare, Label: "Share of the scheduled minutes a participant must attend to be awarded the units",
			Value: 100, Unit: "per cent", Source: "No published figure found. Your CPD Council's rule: check current rules and set it yourself.", Sourced: false},
	}
}

// ActivityTypes are the non-formal learning activities that may be applied for,
// face-to-face or online — Res. No. 1948 s. 2025, sec. 3. Video-on-demand is no
// longer accepted for program accreditation (sec. 9 of the same resolution), so
// it is not offered.
var ActivityTypes = []string{"conference", "convention", "forum", "seminar", "training", "workshop", "educational tour"}

// Modes are the two ways sec. 3 allows a program to be conducted.
var Modes = []string{"face-to-face", "online"}

// Profession is one entry of the CPDAS profession code reference.
type Profession struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// ProfessionSource says where the code list came from. CPDAS may add or rename
// codes; the attendance upload must use the code CPDAS shows today.
const ProfessionSource = "CPDAS provider manual, Profession Code Reference slide (deck dated 22 March 2024). Check the code against the reference inside CPDAS before you upload."

// Professions is the CPDAS profession code reference exactly as the manual
// shows it, including codes that look irregular (OCE for civil engineering,
// NAME for naval architecture).
var Professions = []Profession{
	{"ACC", "Accountancy"}, {"AER", "Aeronautical Engineering"}, {"AGE", "Agricultural and Biosystems Engineering"},
	{"AGR", "Agriculture"}, {"ARC", "Architecture"}, {"CHE", "Chemical Engineering"}, {"CHM", "Chemistry"},
	{"OCE", "Civil Engineering"}, {"CRM", "Criminology"}, {"OCB", "Customs Broker"}, {"DNT", "Dentistry"},
	{"OEE", "Electrical Engineering"}, {"ECE", "Electronics Engineering"}, {"OEP", "Environmental Planning"},
	{"FIS", "Fisheries Technologists"}, {"FRT", "Foresters"}, {"OGE", "Geodetic Engineering"}, {"GEO", "Geology"},
	{"OGC", "Guidance and Counseling"}, {"OID", "Interior Design"}, {"OLA", "Landscape Architecture"},
	{"LIB", "Librarianship"}, {"OMP", "Master Plumbing"}, {"MEE", "Mechanical Engineering"},
	{"OMT", "Medical Technology"}, {"MED", "Medicine"}, {"OME", "Metallurgical Engineering"}, {"MDW", "Midwifery"},
	{"MIN", "Mining Engineering"}, {"NAME", "Naval Architecture"}, {"NRS", "Nursing"}, {"NAD", "Nutrition & Dietetics"},
	{"OCT", "Occupational Therapy"}, {"OPT", "Optometry"}, {"PHA", "Pharmacy"}, {"PHT", "Physical Therapy"},
	{"PTR", "Professional Teachers"}, {"PSYCH", "Psychology"}, {"RAD", "Radiologic Technology"},
	{"RAE", "Real Estate Service"}, {"RES", "Respiratory Therapy"}, {"SAN", "Sanitary Engineering"},
	{"OSW", "Social Work"}, {"VET", "Veterinary Medicine"},
}

// ProfessionName returns the name for a code, and whether the code is known.
func ProfessionName(code string) (string, bool) {
	for _, p := range Professions {
		if p.Code == code {
			return p.Name, true
		}
	}
	return "", false
}

// ProgramChecklist is the checklist of requirements printed on Annex C of
// Res. No. 1948 s. 2025 (form CPDD-02, page 2). Items marked "prescribed PRC
// template" on the form must be prepared on PRC's own template, which this tool
// does not have and does not imitate.
var ProgramChecklist = []ChecklistItem{
	{Key: "instructional-design", Text: "Instructional Design as prescribed by the concerned CPD Council", Template: true},
	{Key: "evaluation-tools", Text: "Evaluation methods and tools that measure the learning gained by the participants, specific and appropriate to the learning outcomes set"},
	{Key: "program-of-activities", Text: "Program of Activities showing the time duration per topic and the resource person/s (this tool drafts it from your topics)"},
	{Key: "financial-plan", Text: "Financial Plan for the conduct of the CPD program", Template: true},
	{Key: "resumes", Text: "Resume of resource persons relevant to the program, with a copy of each one's valid Professional Identification Card if registered, otherwise a government-issued or company ID", Template: true},
	{Key: "special-permit", Text: "Valid Special Temporary Permit if a resource person is a foreigner and the engagement is more than three days or involves physical contact with patients (medical and allied professions)", OnlyIf: "foreign"},
	{Key: "platform-declaration", Text: "For online learning, declaration of the specifications and capacity of the videoconferencing platform", OnlyIf: "online"},
	{Key: "documentary-stamps", Text: "Documentary stamps to be affixed to the Certificate of Accreditation"},
}

// ChecklistItem is one line of the Annex C checklist.
type ChecklistItem struct {
	Key      string `json:"key"`
	Text     string `json:"text"`
	Template bool   `json:"template"`
	OnlyIf   string `json:"onlyIf,omitempty"`
}

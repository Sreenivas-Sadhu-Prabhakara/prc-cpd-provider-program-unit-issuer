package cpd

// Register is everything one provider keeps: who they are, the rule figures
// they work to, their programs, the people registered for them, the attendance
// taken, and the certificates issued.
//
// Attendance and certificates are append-only. Nothing in this package edits
// or deletes an entry in either list: a corrected time is a new attendance
// entry that supersedes the old one, a revoked certificate stays on the
// register with its revocation beside it, and a reissued certificate gets a
// new number that names the one it replaces.
type Register struct {
	Provider     Provider          `json:"provider"`
	Rules        []Rule            `json:"rules"`
	Holidays     []string          `json:"holidays"`
	Programs     []Program         `json:"programs"`
	Participants []Participant     `json:"participants"`
	Attendance   []AttendanceEntry `json:"attendance"`
	Certificates []Certificate     `json:"certificates"`
	Revocations  []Revocation      `json:"revocations"`
	NextID       int               `json:"nextId"`
}

// Provider is the accredited CPD provider using the tool.
type Provider struct {
	Name           string                  `json:"name"`
	FocalPerson    string                  `json:"focalPerson"`
	Contact        string                  `json:"contact"`
	Email          string                  `json:"email"`
	Address        string                  `json:"address"`
	CertPrefix     string                  `json:"certPrefix"`
	Signatory      string                  `json:"signatory"`
	SignatoryTitle string                  `json:"signatoryTitle"`
	Accreditations []ProviderAccreditation `json:"accreditations"`
}

// ProviderAccreditation is the provider's accreditation with one profession's
// CPD Council. Annex A of Res. No. 1948 s. 2025 is filed per council, so a
// provider accredited for nursing is not thereby accredited for pharmacy.
type ProviderAccreditation struct {
	Profession string `json:"profession"`
	Number     string `json:"number"`
	Expires    string `json:"expires"`
}

// Program is one CPD program, with the fields of the Annex C application.
type Program struct {
	ID                 string                 `json:"id"`
	Title              string                 `json:"title"`
	Nature             string                 `json:"nature"`
	Mode               string                 `json:"mode"`
	Venue              string                 `json:"venue"`
	Address            string                 `json:"address"`
	OnlineLink         string                 `json:"onlineLink"`
	Description        string                 `json:"description"`
	LearningOutcomes   []string               `json:"learningOutcomes"`
	TargetParticipants int                    `json:"targetParticipants"`
	Fee                Hundredths             `json:"feeCentavos"`
	Sessions           []Session              `json:"sessions"`
	Topics             []Topic                `json:"topics"`
	ResourcePersons    []ResourcePerson       `json:"resourcePersons"`
	Accreditations     []ProgramAccreditation `json:"accreditations"`
	Checklist          map[string]string      `json:"checklist"`
	ExecutiveSummary   string                 `json:"executiveSummary"`
	Proceedings        string                 `json:"proceedings"`
}

// Session is one sitting of the program on one day.
type Session struct {
	ID    string `json:"id"`
	Date  string `json:"date"`
	Start Clock  `json:"start"`
	End   Clock  `json:"end"`
}

// Minutes is the scheduled length of the session.
func (s Session) Minutes() int { return int(s.End - s.Start) }

// Topic is one line of the program of activities.
type Topic struct {
	Title          string `json:"title"`
	ResourcePerson string `json:"resourcePerson"`
	Minutes        int    `json:"minutes"`
}

// ResourcePerson is a speaker or facilitator.
type ResourcePerson struct {
	Name       string `json:"name"`
	Licence    string `json:"licence"`
	Profession string `json:"profession"`
	Foreign    bool   `json:"foreign"`
	ResumeRef  string `json:"resumeRef"`
}

// Accreditation statuses, following the actions open to a CPD Council under
// sec. 4 of Res. No. 1948 s. 2025 (approve, provisionally approve, disapprove).
const (
	StatusDraft       = "draft"
	StatusSubmitted   = "submitted"
	StatusProvisional = "provisional"
	StatusApproved    = "approved"
	StatusDisapproved = "disapproved"
)

// ProgramAccreditation is the program's application to, and decision from, one
// profession's CPD Council. ProposedUnits is the provider's own proposal and is
// never printed on a certificate. ApprovedUnits is the figure on PRC's notice,
// typed in by the provider. ApprovedDates is the set of session dates the
// approval covered, captured when the approval is recorded.
type ProgramAccreditation struct {
	Profession    string     `json:"profession"`
	ProposedUnits Hundredths `json:"proposedUnits"`
	Status        string     `json:"status"`
	Number        string     `json:"number"`
	ApprovedUnits Hundredths `json:"approvedUnits"`
	ApprovedOn    string     `json:"approvedOn"`
	ApprovedDates []string   `json:"approvedDates"`
}

// Participant is one licensed professional registered for a program.
type Participant struct {
	ID           string `json:"id"`
	ProgramID    string `json:"programId"`
	First        string `json:"first"`
	Middle       string `json:"middle"`
	Last         string `json:"last"`
	Profession   string `json:"profession"`
	Licence      string `json:"licence"`
	RegisteredAt string `json:"registeredAt"`
}

// FullName is "Juan Cruz Dela Cruz".
func (p Participant) FullName() string {
	return joinNonEmpty(p.First, p.Middle, p.Last)
}

// AttendanceEntry is one recorded time in and time out for one participant at
// one session. RecordedAt is when it was typed into this tool; the times are
// what the provider asserts happened. A correction supersedes an earlier entry
// by its ID and never changes it.
type AttendanceEntry struct {
	ID            string `json:"id"`
	ProgramID     string `json:"programId"`
	ParticipantID string `json:"participantId"`
	SessionID     string `json:"sessionId"`
	In            Clock  `json:"in"`
	Out           Clock  `json:"out"`
	Absent        bool   `json:"absent"`
	Supersedes    string `json:"supersedes,omitempty"`
	RecordedAt    string `json:"recordedAt"`
}

// Certificate is one issued certificate. Every field a reader sees is copied in
// at the moment of issue, so a later edit to the program, the participant or
// the provider cannot change what an issued certificate says.
type Certificate struct {
	Number           string     `json:"number"`
	Year             int        `json:"year"`
	Seq              int        `json:"seq"`
	ProgramID        string     `json:"programId"`
	ParticipantID    string     `json:"participantId"`
	Name             string     `json:"name"`
	Profession       string     `json:"profession"`
	ProfessionName   string     `json:"professionName"`
	Licence          string     `json:"licence"`
	ProgramTitle     string     `json:"programTitle"`
	Nature           string     `json:"nature"`
	Mode             string     `json:"mode"`
	Venue            string     `json:"venue"`
	Dates            []string   `json:"dates"`
	AccreditationNo  string     `json:"accreditationNo"`
	Units            Hundredths `json:"units"`
	ProviderName     string     `json:"providerName"`
	ProviderAccNo    string     `json:"providerAccNo"`
	Signatory        string     `json:"signatory"`
	SignatoryTitle   string     `json:"signatoryTitle"`
	AttendedMinutes  int        `json:"attendedMinutes"`
	ScheduledMinutes int        `json:"scheduledMinutes"`
	RequiredPercent  int        `json:"requiredPercent"`
	IssuedOn         string     `json:"issuedOn"`
	RecordedAt       string     `json:"recordedAt"`
	Supersedes       string     `json:"supersedes,omitempty"`
	Reason           string     `json:"reason,omitempty"`
}

// Revocation withdraws a certificate without removing it from the register.
type Revocation struct {
	Number     string `json:"number"`
	Reason     string `json:"reason"`
	RecordedAt string `json:"recordedAt"`
}

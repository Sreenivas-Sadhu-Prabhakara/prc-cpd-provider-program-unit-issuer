package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/prc-cpd-provider-program-unit-issuer/internal/cpd"
)

// maxBodyBytes caps every request body. A program with a few hundred
// participants' attendance is far inside it.
const maxBodyBytes = 4 << 20

// Server wires the local interface and the JSON API over one Store. The
// interface is served from the binary and talks only to /api on the same
// loopback address.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/program", s.handleProgram)
	s.mux.HandleFunc("GET /api/attendance.csv", s.handleAttendanceCSV)
	s.mux.HandleFunc("GET /api/certificates.csv", s.handleCertificatesCSV)
	s.mux.HandleFunc("PUT /api/provider", s.handleProvider)
	s.mux.HandleFunc("PUT /api/rules", s.handleRules)
	s.mux.HandleFunc("PUT /api/program", s.handlePutProgram)
	s.mux.HandleFunc("POST /api/participant", s.handleParticipant)
	s.mux.HandleFunc("POST /api/attendance", s.handleAttendance)
	s.mux.HandleFunc("POST /api/issue", s.handleIssue)
	s.mux.HandleFunc("POST /api/revoke", s.handleRevoke)
	s.mux.HandleFunc("POST /api/reissue", s.handleReissue)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	// No login, so: answer only a loopback name or an IP address (a rebinding DNS
	// name cannot reach the register), and take writes only as JSON, which a page
	// on another site cannot send without a CORS preflight this server never grants.
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host != "localhost" && net.ParseIP(strings.Trim(host, "[]")) == nil {
		http.Error(w, "this tool answers only on 127.0.0.1, localhost or an IP address", http.StatusMisdirectedRequest)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, errors.New("send the request as application/json"))
			return
		}
	}
	s.mux.ServeHTTP(w, r)
}

// ---------- reads ----------

type programSummary struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Dates []string `json:"dates"`
}

type stateResponse struct {
	Today            string              `json:"today"`
	DataFile         string              `json:"dataFile"`
	Provider         cpd.Provider        `json:"provider"`
	Rules            []cpd.Rule          `json:"rules"`
	Holidays         []string            `json:"holidays"`
	Programs         []programSummary    `json:"programs"`
	Professions      []cpd.Profession    `json:"professions"`
	ProfessionSource string              `json:"professionSource"`
	ActivityTypes    []string            `json:"activityTypes"`
	Modes            []string            `json:"modes"`
	Checklist        []cpd.ChecklistItem `json:"checklist"`
	Stale            []cpd.StaleCert     `json:"stale"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{Today: cpd.Today(), DataFile: s.store.Path(), Programs: []programSummary{},
		Professions: cpd.Professions, ProfessionSource: cpd.ProfessionSource, ActivityTypes: cpd.ActivityTypes,
		Modes: cpd.Modes, Checklist: cpd.ProgramChecklist}
	s.store.Read(func(reg *cpd.Register) {
		out.Provider, out.Rules, out.Holidays = reg.Provider, reg.Rules, reg.Holidays
		for _, g := range reg.Programs {
			sum := programSummary{ID: g.ID, Title: g.Title, Dates: []string{}}
			for _, ses := range g.Sessions {
				sum.Dates = append(sum.Dates, ses.Date)
			}
			out.Programs = append(out.Programs, sum)
		}
		out.Stale = reg.StaleCertificates()
	})
	writeJSON(w, http.StatusOK, out)
}

type participantRow struct {
	Participant cpd.Participant `json:"participant"`
	Verdict     cpd.Verdict     `json:"verdict"`
}

type certRow struct {
	Certificate cpd.Certificate `json:"certificate"`
	Status      string          `json:"status"`
	Revocation  *cpd.Revocation `json:"revocation"`
	Stale       []string        `json:"stale"`
}

type programResponse struct {
	Today        string                `json:"today"`
	Program      cpd.Program           `json:"program"`
	Packs        []cpd.Pack            `json:"packs"`
	Participants []participantRow      `json:"participants"`
	LookAlikes   [][2]string           `json:"lookAlikes"`
	Attendance   []cpd.AttendanceEntry `json:"attendance"`
	History      int                   `json:"history"`
	Certificates []certRow             `json:"certificates"`
	Report       cpd.Report            `json:"report"`
	Header       []string              `json:"attendanceHeader"`
}

func (s *Server) handleProgram(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	today := cpd.Today()
	var out programResponse
	found := false
	s.store.Read(func(reg *cpd.Register) {
		g, ok := reg.Program(id)
		if !ok {
			return
		}
		found = true
		out = programResponse{Today: today, Program: *g, Packs: []cpd.Pack{}, Participants: []participantRow{},
			Attendance: []cpd.AttendanceEntry{}, Certificates: []certRow{}, Header: cpd.AttendanceHeader}
		for _, a := range g.Accreditations {
			out.Packs = append(out.Packs, reg.BuildPack(g, a.Profession, today))
		}
		for _, p := range reg.Participants {
			if p.ProgramID == g.ID {
				out.Participants = append(out.Participants, participantRow{p, reg.Evaluate(p.ID, today)})
			}
		}
		out.LookAlikes = reg.LookAlikes(g.ID)
		for _, e := range reg.EffectiveAttendance(g.ID) {
			out.Attendance = append(out.Attendance, e)
		}
		for _, e := range reg.Attendance {
			if e.ProgramID == g.ID {
				out.History++
			}
		}
		stale := map[string][]string{}
		for _, st := range reg.StaleCertificates() {
			stale[st.Number] = st.Why
		}
		for _, c := range reg.Certificates {
			if c.ProgramID != g.ID {
				continue
			}
			row := certRow{Certificate: c, Status: reg.CertStatus(c.Number), Stale: stale[c.Number]}
			for i := range reg.Revocations {
				if reg.Revocations[i].Number == c.Number {
					row.Revocation = &reg.Revocations[i]
				}
			}
			out.Certificates = append(out.Certificates, row)
		}
		out.Report = reg.BuildReport(g, today)
	})
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("no program %q", id))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAttendanceCSV(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var body []byte
	var name string
	var err error
	s.store.Read(func(reg *cpd.Register) {
		g, ok := reg.Program(q.Get("program"))
		if !ok {
			err = errors.New("no such program")
			return
		}
		var b bytesBuffer
		if err = reg.WriteAttendanceCSV(&b, g, q.Get("session"), cpd.Today()); err == nil {
			body = b
			for _, ses := range g.Sessions {
				if ses.ID == q.Get("session") {
					name = "attendance-" + ses.Date + ".csv"
				}
			}
		}
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeCSV(w, name, body)
}

func (s *Server) handleCertificatesCSV(w http.ResponseWriter, r *http.Request) {
	var body bytesBuffer
	var err error
	found := false
	s.store.Read(func(reg *cpd.Register) {
		if _, ok := reg.Program(r.URL.Query().Get("program")); ok {
			found = true
			err = reg.WriteCertificatesCSV(&body, r.URL.Query().Get("program"))
		}
	})
	if !found {
		writeError(w, http.StatusNotFound, errors.New("no such program"))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeCSV(w, "certificate-register.csv", body)
}

// ---------- writes ----------

func (s *Server) handleProvider(w http.ResponseWriter, r *http.Request) {
	var in cpd.Provider
	if !decode(w, r, &in) {
		return
	}
	s.write(w, r, false, func(reg *cpd.Register) error { return reg.SetProvider(in) })
}

type rulesRequest struct {
	Rules    []cpd.Rule `json:"rules"`
	Holidays []string   `json:"holidays"`
}

func (s *Server) handleRules(w http.ResponseWriter, r *http.Request) {
	var in rulesRequest
	if !decode(w, r, &in) {
		return
	}
	s.write(w, r, false, func(reg *cpd.Register) error { return reg.SetRules(in.Rules, in.Holidays) })
}

type programRequest struct {
	Program      cpd.Program `json:"program"`
	ConfirmStale bool        `json:"confirmStale"`
}

func (s *Server) handlePutProgram(w http.ResponseWriter, r *http.Request) {
	var in programRequest
	if !decode(w, r, &in) {
		return
	}
	var saved cpd.Program
	s.write(w, r, in.ConfirmStale, func(reg *cpd.Register) error {
		var err error
		saved, err = reg.SaveProgram(in.Program)
		return err
	}, func() any { return saved })
}

type participantRequest struct {
	Participant  cpd.Participant `json:"participant"`
	ConfirmStale bool            `json:"confirmStale"`
}

func (s *Server) handleParticipant(w http.ResponseWriter, r *http.Request) {
	var in participantRequest
	if !decode(w, r, &in) {
		return
	}
	var saved cpd.Participant
	s.write(w, r, in.ConfirmStale, func(reg *cpd.Register) error {
		var err error
		saved, err = reg.SaveParticipant(in.Participant)
		return err
	}, func() any { return saved })
}

type attendanceRequest struct {
	ProgramID    string                `json:"programId"`
	SessionID    string                `json:"sessionId"`
	Rows         []cpd.AttendanceInput `json:"rows"`
	ConfirmStale bool                  `json:"confirmStale"`
}

func (s *Server) handleAttendance(w http.ResponseWriter, r *http.Request) {
	var in attendanceRequest
	if !decode(w, r, &in) {
		return
	}
	added := 0
	s.write(w, r, in.ConfirmStale, func(reg *cpd.Register) error {
		var err error
		added, err = reg.RecordAttendance(in.ProgramID, in.SessionID, in.Rows)
		return err
	}, func() any { return map[string]int{"appended": added} })
}

type issueRequest struct {
	ParticipantIDs []string `json:"participantIds"`
}

func (s *Server) handleIssue(w http.ResponseWriter, r *http.Request) {
	var in issueRequest
	if !decode(w, r, &in) {
		return
	}
	var made []cpd.Certificate
	var refused []cpd.Verdict
	s.write(w, r, false, func(reg *cpd.Register) error {
		made, refused = reg.Issue(in.ParticipantIDs)
		return nil
	}, func() any { return map[string]any{"issued": made, "refused": refused} })
}

type certRequest struct {
	Number string `json:"number"`
	Reason string `json:"reason"`
}

func (s *Server) handleRevoke(w http.ResponseWriter, r *http.Request) {
	var in certRequest
	if !decode(w, r, &in) {
		return
	}
	s.write(w, r, false, func(reg *cpd.Register) error { return reg.Revoke(in.Number, in.Reason) })
}

func (s *Server) handleReissue(w http.ResponseWriter, r *http.Request) {
	var in certRequest
	if !decode(w, r, &in) {
		return
	}
	var made cpd.Certificate
	s.write(w, r, false, func(reg *cpd.Register) error {
		var err error
		made, err = reg.Reissue(in.Number, in.Reason)
		return err
	}, func() any { return made })
}

// staleError refuses a save that would leave issued certificates printing
// values the records no longer hold, until the caller has seen them.
type staleError struct{ affected []cpd.StaleCert }

func (e staleError) Error() string {
	return fmt.Sprintf("%d issued certificate(s) would no longer match the records; they keep what they printed until you revoke or reissue them", len(e.affected))
}

// write runs fn on the register and saves it. Unless confirmed, a change that
// makes a live certificate differ from the records is refused with 409 and
// the list of those certificates, so it is never made silently.
func (s *Server) write(w http.ResponseWriter, r *http.Request, confirmed bool, fn func(*cpd.Register) error, result ...func() any) {
	err := s.store.Write(func(reg *cpd.Register) error {
		before := reg.StaleCertificates()
		if err := fn(reg); err != nil {
			return err
		}
		if confirmed {
			return nil
		}
		var fresh []cpd.StaleCert
		for _, st := range reg.StaleCertificates() {
			if !slices.ContainsFunc(before, func(b cpd.StaleCert) bool { return b.Number == st.Number && slices.Equal(b.Why, st.Why) }) {
				fresh = append(fresh, st)
			}
		}
		if len(fresh) > 0 {
			return staleError{fresh}
		}
		return nil
	})
	var se staleError
	switch {
	case errors.As(err, &se):
		writeJSON(w, http.StatusConflict, map[string]any{"error": se.Error(), "affected": se.affected})
	case err != nil:
		writeError(w, http.StatusBadRequest, err)
	case len(result) > 0:
		writeJSON(w, http.StatusOK, result[0]())
	default:
		s.handleState(w, r)
	}
}

// ---------- plumbing ----------

type bytesBuffer []byte

func (b *bytesBuffer) Write(p []byte) (int, error) { *b = append(*b, p...); return len(p), nil }

func writeCSV(w http.ResponseWriter, name string, body []byte) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(body)
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	d := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("could not read the request: %w", err))
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	e := json.NewEncoder(w)
	e.SetEscapeHTML(true)
	_ = e.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

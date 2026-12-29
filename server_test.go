package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/prc-cpd-provider-program-unit-issuer/internal/cpd"
)

func newTestServer(t *testing.T) (*Server, *Store) {
	t.Helper()
	at := time.Date(2027, 3, 22, 10, 0, 0, 0, cpd.Manila)
	cpd.Now = func() time.Time { return at }
	t.Cleanup(func() { cpd.Now = func() time.Time { return time.Now().In(cpd.Manila) } })
	store, err := OpenStore(filepath.Join(t.TempDir(), "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html><title>t</title>")}}
	return NewServer(store, ui), store
}

func call(t *testing.T, srv *Server, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, target, reader)
	req.Host = "127.0.0.1:20712"
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	srv.ServeHTTP(rec, req)
	return rec
}

func must(t *testing.T, rec *httptest.ResponseRecorder, code int) map[string]any {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status %d, want %d: %s", rec.Code, code, rec.Body)
	}
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

const provider = `{"name":"Sample Training Co.","certPrefix":"TST","focalPerson":"A","contact":"1","email":"a@example.test","address":"","signatory":"","signatoryTitle":"",
 "accreditations":[{"profession":"NRS","number":"SAMPLE-PROV-1","expires":"2028-12-31"}]}`

const program = `{"program":{"id":"%s","title":"Wound care update","nature":"seminar","mode":"face-to-face","venue":"Hall","address":"Cebu",
 "onlineLink":"","description":"","learningOutcomes":[],"targetParticipants":30,"feeCentavos":"1,500.00",
 "sessions":[{"id":"%s","date":"2027-03-19","start":"08:00","end":"12:00"}],"topics":[],"resourcePersons":[],
 "accreditations":[{"profession":"NRS","proposedUnits":"5","status":"approved","number":"SAMPLE-NRS-001","approvedUnits":"%s","approvedOn":"2027-02-20","approvedDates":[]}],
 "checklist":{},"executiveSummary":"","proceedings":""},"confirmStale":%s}`

func TestIssueFlowThroughTheAPI(t *testing.T) {
	srv, store := newTestServer(t)
	must(t, call(t, srv, "PUT", "/api/provider", provider), 200)
	must(t, call(t, srv, "PUT", "/api/rules", `{"rules":[{"key":"attendance-share","value":100,"confirmed":true}],"holidays":[]}`), 200)
	g := must(t, call(t, srv, "PUT", "/api/program", sprintf(program, "", "", "3", "false")), 200)
	gid := g["id"].(string)
	sid := g["sessions"].([]any)[0].(map[string]any)["id"].(string)
	if g["feeCentavos"] != "1500.00" {
		t.Errorf("fee saved as %v", g["feeCentavos"])
	}
	p := must(t, call(t, srv, "POST", "/api/participant", `{"participant":{"programId":"`+gid+`","first":"Ana","middle":"","last":"Reyes","profession":"NRS","licence":"0123456"},"confirmStale":false}`), 200)
	pid := p["id"].(string)
	must(t, call(t, srv, "POST", "/api/attendance", `{"programId":"`+gid+`","sessionId":"`+sid+`","rows":[{"participantId":"`+pid+`","in":"08:00","out":"12:00","absent":false}]}`), 200)
	out := must(t, call(t, srv, "POST", "/api/issue", `{"participantIds":["`+pid+`"]}`), 200)
	issued := out["issued"].([]any)
	if len(issued) != 1 || issued[0].(map[string]any)["units"] != "3.00" {
		t.Fatalf("issue = %v", out)
	}

	// Lowering the approved units now would make the certificate differ: refused until confirmed, and named.
	conflict := must(t, call(t, srv, "PUT", "/api/program", sprintf(program, gid, sid, "2.5", "false")), 409)
	if !strings.Contains(conflict["error"].(string), "1 issued certificate") || len(conflict["affected"].([]any)) != 1 {
		t.Fatalf("409 body = %v", conflict)
	}
	var units string
	store.Read(func(r *cpd.Register) { units = r.Programs[0].Accreditations[0].ApprovedUnits.Units() })
	if units != "3" {
		t.Fatalf("a refused save changed the register: units %s", units)
	}
	must(t, call(t, srv, "PUT", "/api/program", sprintf(program, gid, sid, "2.5", "true")), 200)
	view := must(t, call(t, srv, "GET", "/api/program?id="+gid, ""), 200)
	cert := view["certificates"].([]any)[0].(map[string]any)
	if cert["status"] != "live" || len(cert["stale"].([]any)) != 1 {
		t.Errorf("certificate row = %v", cert)
	}

	csv := call(t, srv, "GET", "/api/attendance.csv?program="+gid+"&session="+sid, "")
	if csv.Code != 200 || !strings.HasPrefix(csv.Body.String(), strings.Join(cpd.AttendanceHeader, ",")) ||
		!strings.Contains(csv.Header().Get("Content-Disposition"), "attendance-2027-03-19.csv") {
		t.Errorf("attendance CSV %d %q %q", csv.Code, csv.Header().Get("Content-Disposition"), csv.Body)
	}
	if strings.Contains(csv.Header().Get("Content-Disposition"), "0123456") {
		t.Error("a licence number leaked into a file name")
	}
	reg := call(t, srv, "GET", "/api/certificates.csv?program="+gid, "")
	if !strings.Contains(reg.Body.String(), "TST-2027-00001,live") {
		t.Errorf("certificate register CSV = %q", reg.Body)
	}

	// The data file survives a restart.
	again, err := OpenStore(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(r *cpd.Register) {
		if len(r.Certificates) != 1 || r.Certificates[0].Number != "TST-2027-00001" {
			t.Errorf("after reopening: %+v", r.Certificates)
		}
	})
}

func TestBadInputIsRefusedAtTheBoundary(t *testing.T) {
	srv, _ := newTestServer(t)
	for _, body := range []string{
		sprintf(program, "", "", "1,5", "false"), // decimal comma
		strings.Replace(sprintf(program, "", "", "3", "false"), `"end":"12:00"`, `"end":"25:00"`, 1),
		strings.Replace(sprintf(program, "", "", "3", "false"), `"title"`, `"titel"`, 1), // unknown field
		strings.Replace(sprintf(program, "", "", "3", "false"), `"profession":"NRS"`, `"profession":""`, 1),
	} {
		must(t, call(t, srv, "PUT", "/api/program", body), 400)
	}
	must(t, call(t, srv, "PUT", "/api/rules", `{"rules":[{"key":"attendance-share","value":101,"confirmed":true}],"holidays":[]}`), 400)
	must(t, call(t, srv, "PUT", "/api/rules", `{"rules":[],"holidays":["2027-02-30"]}`), 400)
}

func TestCutOffDataFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	full, _ := json.Marshal(cpd.New())
	if err := os.WriteFile(path, full[:len(full)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil || !strings.Contains(err.Error(), "not valid JSON") {
		t.Fatalf("a cut-off file opened: %v", err)
	}
	// A file with a malformed amount inside is refused too, not read as nought.
	bad := bytes.Replace(full, []byte(`"programs":[]`), []byte(`"programs":[{"id":"g1","title":"x","feeCentavos":"1,5"}]`), 1)
	_ = os.WriteFile(path, bad, 0o600)
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a file holding an unreadable amount opened")
	}
}

func sprintf(f string, a ...any) string {
	s := f
	for _, x := range a {
		s = strings.Replace(s, "%s", x.(string), 1)
	}
	return s
}

// Review, MSME-712: a page on another site can POST text/plain to the loopback
// port without a preflight, and a rebinding DNS name can reach it too. Both
// are refused and change nothing.
func TestCrossSiteWritesAreRefused(t *testing.T) {
	srv, store := newTestServer(t)
	plain := httptest.NewRequest("PUT", "/api/provider", strings.NewReader(provider))
	plain.Host = "127.0.0.1:20712"
	plain.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, plain)
	if rec.Code != 415 {
		t.Fatalf("text/plain write: %d", rec.Code)
	}
	rebound := httptest.NewRequest("GET", "/api/state", nil)
	rebound.Host = "attacker.example:20712"
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, rebound)
	if rec.Code != 421 {
		t.Fatalf("rebinding host read: %d", rec.Code)
	}
	for _, h := range []string{"localhost:8080", "[::1]:8080", "192.168.1.20:8080"} {
		ok := httptest.NewRequest("GET", "/api/state", nil)
		ok.Host = h
		rec = httptest.NewRecorder()
		srv.ServeHTTP(rec, ok)
		if rec.Code != 200 {
			t.Errorf("host %s refused: %d", h, rec.Code)
		}
	}
	store.Read(func(r *cpd.Register) {
		if r.Provider.Name != "" {
			t.Errorf("a refused write changed the provider: %q", r.Provider.Name)
		}
	})
}

// Review, MSME-712: an attendance correction that changes an issued
// certificate's basis comes back 409 naming it, and saves once confirmed.
func TestAttendanceCorrectionAfterIssueNeedsConfirming(t *testing.T) {
	srv, _ := newTestServer(t)
	must(t, call(t, srv, "PUT", "/api/provider", provider), 200)
	must(t, call(t, srv, "PUT", "/api/rules", `{"rules":[{"key":"attendance-share","value":100,"confirmed":true}],"holidays":[]}`), 200)
	g := must(t, call(t, srv, "PUT", "/api/program", sprintf(program, "", "", "3", "false")), 200)
	gid := g["id"].(string)
	sid := g["sessions"].([]any)[0].(map[string]any)["id"].(string)
	pid := must(t, call(t, srv, "POST", "/api/participant", `{"participant":{"programId":"`+gid+`","first":"Ana","middle":"","last":"Reyes","profession":"NRS","licence":"0123456"},"confirmStale":false}`), 200)["id"].(string)
	row := func(out, confirm string) string {
		return `{"programId":"` + gid + `","sessionId":"` + sid + `","rows":[{"participantId":"` + pid + `","in":"08:00","out":"` + out + `","absent":false}],"confirmStale":` + confirm + `}`
	}
	must(t, call(t, srv, "POST", "/api/attendance", row("12:00", "false")), 200)
	must(t, call(t, srv, "POST", "/api/issue", `{"participantIds":["`+pid+`"]}`), 200)
	conflict := must(t, call(t, srv, "POST", "/api/attendance", row("10:00", "false")), 409)
	if len(conflict["affected"].([]any)) != 1 {
		t.Fatalf("409 body = %v", conflict)
	}
	must(t, call(t, srv, "POST", "/api/attendance", row("10:00", "true")), 200)
	st := must(t, call(t, srv, "GET", "/api/state", ""), 200)
	if len(st["stale"].([]any)) != 1 {
		t.Fatalf("stale after a confirmed correction = %v", st["stale"])
	}
}

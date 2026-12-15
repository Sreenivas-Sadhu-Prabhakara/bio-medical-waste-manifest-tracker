package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/bio-medical-waste-manifest-tracker/internal/bmw"
)

func newTestServer(t *testing.T) (*Server, *Store) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<!DOCTYPE html>")}}
	return NewServer(store, ui), store
}

func post(t *testing.T, s *Server, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(raw)))
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func get(t *testing.T, s *Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func entryBody(kind, on, category, grams string) map[string]any {
	return map[string]any{"kind": kind, "on": on, "category": category, "weightGrams": json.RawMessage(grams)}
}

// TestNoEditOrDeleteDoor is the append-only guarantee at the API boundary.
// Whatever the domain does, a register with a PUT or a DELETE on an entry is
// not append-only, so the routes are asserted not to exist.
func TestNoEditOrDeleteDoor(t *testing.T) {
	s, _ := newTestServer(t)
	for _, probe := range []struct{ method, path string }{
		{http.MethodPut, "/api/entry"},
		{http.MethodDelete, "/api/entry"},
		{http.MethodPatch, "/api/entry"},
		{http.MethodDelete, "/api/register"},
		{http.MethodPut, "/api/register"},
	} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest(probe.method, probe.path, strings.NewReader("{}")))
		if rec.Code != http.StatusMethodNotAllowed && rec.Code != http.StatusNotFound {
			t.Errorf("%s %s answered %d; the register has no edit or delete door",
				probe.method, probe.path, rec.Code)
		}
	}
}

func TestAppendAndDerive(t *testing.T) {
	s, _ := newTestServer(t)

	if rec := post(t, s, "/api/entry", entryBody("generated", "2025-04-02", "yellow", "1250")); rec.Code != http.StatusOK {
		t.Fatalf("append answered %d: %s", rec.Code, rec.Body.String())
	}
	if rec := post(t, s, "/api/entry", entryBody("generated", "2025-04-02", "white", "85")); rec.Code != http.StatusOK {
		t.Fatalf("append answered %d: %s", rec.Code, rec.Body.String())
	}

	handover := entryBody("handover", "2025-04-03", "yellow", "1250")
	handover["receiver"] = map[string]string{
		"facility": "Shree CBWTF", "authorisation": "CBWTF/2019/0147",
		"vehicle": "KA-01-AB-1234", "collector": "R. Shetty", "manifestRef": "SH-2025-00831",
	}
	if rec := post(t, s, "/api/entry", handover); rec.Code != http.StatusOK {
		t.Fatalf("handover answered %d: %s", rec.Code, rec.Body.String())
	}

	rec := get(t, s, "/api/return?year=2025")
	if rec.Code != http.StatusOK {
		t.Fatalf("return answered %d: %s", rec.Code, rec.Body.String())
	}
	var out returnResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Return.TotalGeneratedKg != "1.335" {
		t.Errorf("generated = %s kg, want 1.335 kg", out.Return.TotalGeneratedKg)
	}
	if out.Return.TotalHandedOverKg != "1.250" {
		t.Errorf("handed over = %s kg, want 1.250 kg", out.Return.TotalHandedOverKg)
	}
	if len(out.Return.Lines) != 5 {
		t.Errorf("the return carries %d lines, want the four colours plus general solid waste", len(out.Return.Lines))
	}
	if !out.FormIV.Sourced {
		t.Error("the field list follows the prescribed form, so the API must say so")
	}
	if !strings.Contains(out.FormIV.Notice, "worksheet") {
		t.Errorf("the disclosure is missing from the API: %q", out.FormIV.Notice)
	}
	if len(out.Sheet) == 0 {
		t.Error("the annual report sheet came back empty")
	}

	// The handover note round-trips through the API as it was typed.
	rec = get(t, s, "/api/manifests")
	var manifests manifestsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &manifests); err != nil {
		t.Fatal(err)
	}
	if len(manifests.Manifests) != 1 {
		t.Fatalf("one handover, got %d", len(manifests.Manifests))
	}
	m := manifests.Manifests[0]
	if m.Receiver.ManifestRef != "SH-2025-00831" || m.Receiver.Vehicle != "KA-01-AB-1234" {
		t.Errorf("the receiver did not round-trip: %+v", m.Receiver)
	}
	if m.TotalKg != "1.250" {
		t.Errorf("handover total = %s kg, want 1.250 kg", m.TotalKg)
	}
}

func TestAppendRejectsSuppliedIDAndStamp(t *testing.T) {
	s, _ := newTestServer(t)
	body := entryBody("generated", "2025-04-02", "yellow", "1000")
	body["id"] = 42
	if rec := post(t, s, "/api/entry", body); rec.Code != http.StatusBadRequest {
		t.Errorf("an entry carrying its own id answered %d, want 400", rec.Code)
	}
	body = entryBody("generated", "2025-04-02", "yellow", "1000")
	body["recordedAt"] = "2020-01-01T00:00:00Z"
	if rec := post(t, s, "/api/entry", body); rec.Code != http.StatusBadRequest {
		t.Errorf("a back-dated entry answered %d, want 400", rec.Code)
	}
}

func TestCorrectionThroughTheAPI(t *testing.T) {
	s, _ := newTestServer(t)
	rec := post(t, s, "/api/entry", entryBody("generated", "2025-04-02", "yellow", "1000"))
	var first bmw.Entry
	if err := json.Unmarshal(rec.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}

	fix := entryBody("generated", "2025-04-02", "yellow", "1400")
	fix["supersedes"] = first.ID
	if rec = post(t, s, "/api/entry", fix); rec.Code != http.StatusBadRequest {
		t.Errorf("a correction with no reason answered %d, want 400", rec.Code)
	}
	fix["reason"] = "re-weighed on the calibrated scale"
	if rec = post(t, s, "/api/entry", fix); rec.Code != http.StatusOK {
		t.Fatalf("correction answered %d: %s", rec.Code, rec.Body.String())
	}

	rec = get(t, s, "/api/register")
	var reg registerResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &reg); err != nil {
		t.Fatal(err)
	}
	if reg.Total != 2 || len(reg.Rows) != 2 {
		t.Fatalf("the register shows %d of %d rows, want both lines", len(reg.Rows), reg.Total)
	}
	if reg.Rows[0].Stands == reg.Rows[1].Stands {
		t.Error("exactly one of the two lines should stand")
	}
}

func TestBadInputIsRefusedNotCoerced(t *testing.T) {
	s, _ := newTestServer(t)
	cases := []struct {
		name string
		body map[string]any
	}{
		{"a fifth colour", entryBody("generated", "2025-04-02", "green", "1000")},
		{"a date that does not exist", entryBody("generated", "2025-02-30", "yellow", "1000")},
		{"a negative weight", entryBody("generated", "2025-04-02", "yellow", "-1")},
		{"a handover with no receiver", entryBody("handover", "2025-04-02", "yellow", "1000")},
	}
	for _, c := range cases {
		if rec := post(t, s, "/api/entry", c.body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s answered %d, want 400: %s", c.name, rec.Code, rec.Body.String())
		}
	}
	// An unknown field is refused outright rather than silently dropped: a
	// field the register does not understand may be a figure somebody meant to
	// record.
	if rec := post(t, s, "/api/entry", map[string]any{"kind": "generated", "weightKg": "1.5"}); rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown field answered %d, want 400", rec.Code)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	s, _ := newTestServer(t)
	rec := httptest.NewRecorder()
	body := `{"occupier":{"name":"Sunrise Clinic","authorisedPerson":"Dr A. Rao","designation":"Proprietor",` +
		`"address":"Jayanagar","facilityAddress":"Jayanagar","telephone":"080 2222 3333","fax":"","email":"",` +
		`"website":"","gps":"12.9250, 77.5938","ownership":"Private","authorisation":"KSPCB/BMW/2023/4412",` +
		`"validUntil":"2028-03-31","consentValidUntil":"","beds":0,"category":"Clinic","licenceNumber":"",` +
		`"licenceExpiry":"","onSiteStorage":"","vehicles":0,` +
		`"authority":"Karnataka State Pollution Control Board","state":"Karnataka","emergency":"Dr A. Rao, 080 2222 3333"},` +
		`"params":{"returnPeriod":"financial","returnDueDay":30,"returnDueMonth":6,"retentionYears":5,"reportingNote":"weighed on a 1 g platform scale"}}`
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/settings", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("settings answered %d: %s", rec.Code, rec.Body.String())
	}
	var state stateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.Occupier.Name != "Sunrise Clinic" || state.Occupier.Authority != "Karnataka State Pollution Control Board" {
		t.Errorf("occupier did not round-trip: %+v", state.Occupier)
	}
	if state.Params.ReturnPeriod != bmw.FinancialYear || state.Params.RetentionYears != 5 {
		t.Errorf("params did not round-trip: %+v", state.Params)
	}

	// A period basis that is neither is refused.
	rec = httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/settings",
		strings.NewReader(`{"params":{"returnPeriod":"quarterly"}}`)))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("an unknown reporting period answered %d, want 400", rec.Code)
	}
}

func TestExportsCarryEveryLine(t *testing.T) {
	s, _ := newTestServer(t)
	post(t, s, "/api/entry", entryBody("generated", "2025-04-02", "yellow", "1000"))
	rec := post(t, s, "/api/entry", entryBody("generated", "2025-04-02", "yellow", "1000"))
	var second bmw.Entry
	_ = json.Unmarshal(rec.Body.Bytes(), &second)
	fix := entryBody("generated", "2025-04-02", "yellow", "1300")
	fix["supersedes"] = second.ID
	fix["reason"] = "re-weighed"
	post(t, s, "/api/entry", fix)

	csv := get(t, s, "/api/register.csv")
	if csv.Code != http.StatusOK {
		t.Fatalf("register.csv answered %d", csv.Code)
	}
	if got := csv.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/csv") {
		t.Errorf("register.csv served as %q", got)
	}
	if !strings.Contains(csv.Body.String(), "superseded by entry 3") {
		t.Error("the export must keep the superseded line, marked")
	}

	ret := get(t, s, "/api/return.csv?year=2025")
	if !strings.Contains(ret.Body.String(), bmw.FormIVWorkingLayoutNotice) {
		t.Error("the return export must carry the working-layout disclosure")
	}
	if !strings.Contains(ret.Body.String(), "2.300") {
		t.Errorf("the return should total 2.300 kg: %s", ret.Body.String())
	}
}

func TestStateAndStock(t *testing.T) {
	s, _ := newTestServer(t)
	post(t, s, "/api/entry", entryBody("generated", "2025-04-02", "blue", "600"))

	rec := get(t, s, "/api/state")
	var state stateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Categories) != 5 {
		t.Fatalf("state offers %d categories, want the four of Schedule I plus general solid waste", len(state.Categories))
	}
	if len(state.Stock) != 5 {
		t.Fatalf("stock covers %d categories, want all of them including the empty ones", len(state.Stock))
	}
	if state.StockTotal != "0.600" {
		t.Errorf("stock total = %s kg, want 0.600 kg", state.StockTotal)
	}
	if state.Entries != 1 {
		t.Errorf("state reports %d entries, want 1", state.Entries)
	}
	if !state.FormIV.Sourced {
		t.Error("the state must declare that the field list follows the prescribed form")
	}
}

// TestPersistsAcrossRestart: the register is the file, so an entry survives the
// tool being stopped and started.
func TestPersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "register.json")

	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("x")}}
	s := NewServer(store, ui)
	if rec := post(t, s, "/api/entry", entryBody("generated", "2025-04-02", "red", "900")); rec.Code != http.StatusOK {
		t.Fatalf("append answered %d: %s", rec.Code, rec.Body.String())
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("the register is written %04o, want 0600 — it is somebody's statutory record", perm)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	again := NewServer(reopened, ui)
	rec := get(t, again, "/api/state")
	var state stateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.Entries != 1 || state.StockTotal != "0.900" {
		t.Errorf("after a restart: %d entries, %s kg in stock", state.Entries, state.StockTotal)
	}
}

// TestUnreadableFileIsNotOverwritten: a data file the tool cannot parse stops
// it starting, rather than being quietly replaced by a fresh empty register.
func TestUnreadableFileIsNotOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, []byte(`{"ledger":{"entries":[ oops`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a register the tool cannot read must stop it, not be overwritten")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "oops") {
		t.Error("the unreadable file must be left exactly as it was")
	}
}

// TestFailedSaveRollsBack: if the file cannot be written the entry must not
// linger in memory, where the clinic would see it and believe it was recorded.
func TestFailedSaveRollsBack(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenStore(filepath.Join(dir, "sub", "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Make the parent a file, so creating the directory beneath it fails.
	if err := os.WriteFile(filepath.Join(dir, "sub"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	err = store.Write(func(r *bmw.Register) error {
		_, appendErr := r.Append(bmw.Entry{
			Kind: bmw.Generated, On: bmw.MustParseDate("2025-04-02"),
			Category: bmw.Yellow, WeightGrams: 1000,
		})
		return appendErr
	})
	if err == nil {
		t.Fatal("writing into a path that is a file must fail")
	}
	store.Read(func(r *bmw.Register) {
		if len(r.Ledger.Entries) != 0 {
			t.Errorf("a failed save left %d entries in memory, want none", len(r.Ledger.Entries))
		}
	})
}

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/bio-medical-waste-manifest-tracker/internal/bmw"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large: one entry at a time.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
//
// Note what is not here: there is no PUT and no DELETE on an entry, at any
// path. The register is append-only and the API has no door for an edit to come
// through. A correction is a POST of a new entry that names the one it
// supersedes.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another tab
	// reading a clinic's register.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/register", s.handleRegister)
	s.mux.HandleFunc("GET /api/day", s.handleDay)
	s.mux.HandleFunc("GET /api/manifests", s.handleManifests)
	s.mux.HandleFunc("GET /api/return", s.handleReturn)

	s.mux.HandleFunc("GET /api/register.csv", s.handleRegisterCSV)
	s.mux.HandleFunc("GET /api/return.csv", s.handleReturnCSV)
	s.mux.HandleFunc("GET /api/manifest.csv", s.handleManifestCSV)

	// The only write there is.
	s.mux.HandleFunc("POST /api/entry", s.handleAppendEntry)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
}

// ---------- reads ----------

type categoryInfo struct {
	Code      bmw.Category `json:"code"`
	Label     string       `json:"label"`
	Container string       `json:"container"`
	Contains  string       `json:"contains"`
	Treatment string       `json:"treatment"`
	Hex       string       `json:"hex"`
}

type stateResponse struct {
	Today      bmw.Date       `json:"today"`
	DataFile   string         `json:"dataFile"`
	Occupier   bmw.Occupier   `json:"occupier"`
	Params     bmw.Params     `json:"params"`
	Categories []categoryInfo `json:"categories"`
	Facilities []bmw.Receiver `json:"facilities"`
	Years      []int          `json:"years"`
	Entries    int            `json:"entries"`
	Stock      []stockLine    `json:"stock"`
	StockTotal string         `json:"stockTotal"`
	FormIV     formIVInfo     `json:"formIV"`
}

type stockLine struct {
	Category bmw.Category `json:"category"`
	Label    string       `json:"label"`
	Grams    bmw.Grams    `json:"grams"`
	Kg       string       `json:"kg"`
}

type formIVInfo struct {
	Sourced  bool   `json:"sourced"`
	Notice   string `json:"notice"`
	Rules    string `json:"rules"`
	Maximum  string `json:"maximumEntryKg"`
	Rounding string `json:"rounding"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	out := stateResponse{
		Today:      bmw.Today(),
		DataFile:   s.store.Path(),
		Facilities: []bmw.Receiver{},
		Years:      []int{},
		FormIV: formIVInfo{
			Sourced:  bmw.FormIVLayoutSourced,
			Notice:   bmw.FormIVWorkingLayoutNotice,
			Rules:    "Bio-Medical Waste Management Rules, 2016",
			Maximum:  bmw.MaxGrams.Kg(),
			Rounding: "weights are stored as whole grams and shown in kilograms to three decimal places; no figure is ever a binary float",
		},
	}
	for _, c := range bmw.Categories() {
		out.Categories = append(out.Categories, categoryInfo{
			Code:      c,
			Label:     c.Label(),
			Container: c.Container(),
			Contains:  c.Contains(),
			Treatment: c.Treatment(),
			Hex:       c.Hex(),
		})
	}

	s.store.Read(func(register *bmw.Register) {
		out.Occupier = register.Occupier
		out.Params = register.Params
		out.Entries = len(register.Ledger.Entries)
		out.Facilities = append(out.Facilities, register.Facilities()...)
		out.Years = append(out.Years, register.Ledger.Years(register.Params.ReturnPeriod)...)
		stock := register.Ledger.Stock(bmw.Today())
		var total bmw.Grams
		for _, c := range bmw.Categories() {
			out.Stock = append(out.Stock, stockLine{
				Category: c, Label: c.Label(), Grams: stock[c], Kg: stock[c].Kg(),
			})
			total += stock[c]
		}
		out.StockTotal = total.Kg()
	})
	if len(out.Years) == 0 {
		out.Years = []int{bmw.Today().Year}
	}
	writeJSON(w, http.StatusOK, out)
}

type registerResponse struct {
	From  bmw.Date  `json:"from"`
	To    bmw.Date  `json:"to"`
	Rows  []bmw.Row `json:"rows"`
	Total int       `json:"total"`
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	from, to, err := windowParams(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	query := r.URL.Query()

	var category bmw.Category
	if raw := strings.TrimSpace(query.Get("category")); raw != "" {
		category, err = bmw.ParseCategory(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}
	var kind bmw.Kind
	if raw := strings.TrimSpace(query.Get("kind")); raw != "" {
		kind, err = bmw.ParseKind(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
	}

	out := registerResponse{From: from, To: to, Rows: []bmw.Row{}}
	s.store.Read(func(register *bmw.Register) {
		out.Total = len(register.Ledger.Entries)
		for _, row := range register.Ledger.Rows() {
			if !from.Zero() && row.On.Before(from) {
				continue
			}
			if !to.Zero() && row.On.After(to) {
				continue
			}
			if category != "" && row.Category != category {
				continue
			}
			if kind != "" && row.Kind != kind {
				continue
			}
			out.Rows = append(out.Rows, row)
		}
	})
	writeJSON(w, http.StatusOK, out)
}

type dayResponse struct {
	On         bmw.Date    `json:"on"`
	Generated  []stockLine `json:"generated"`
	HandedOver []stockLine `json:"handedOver"`
	Stock      []stockLine `json:"stock"`
}

func (s *Server) handleDay(w http.ResponseWriter, r *http.Request) {
	on, err := dateParam(r, "on")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if on.Zero() {
		on = bmw.Today()
	}
	out := dayResponse{On: on}
	s.store.Read(func(register *bmw.Register) {
		generated, handedOver := register.Ledger.DayTotals(on)
		stock := register.Ledger.Stock(on)
		for _, c := range bmw.Categories() {
			out.Generated = append(out.Generated, stockLine{Category: c, Label: c.Label(), Grams: generated[c], Kg: generated[c].Kg()})
			out.HandedOver = append(out.HandedOver, stockLine{Category: c, Label: c.Label(), Grams: handedOver[c], Kg: handedOver[c].Kg()})
			out.Stock = append(out.Stock, stockLine{Category: c, Label: c.Label(), Grams: stock[c], Kg: stock[c].Kg()})
		}
	})
	writeJSON(w, http.StatusOK, out)
}

// handoverRecord pairs a derived handover with the Schedule IV Part B
// transport label for it. The label's fields are the Rules' own; the itemised
// note beside it is this tool's, because no manifest form is prescribed.
type handoverRecord struct {
	bmw.Manifest
	Label bmw.TransportLabel `json:"label"`
}

type manifestsResponse struct {
	From      bmw.Date         `json:"from"`
	To        bmw.Date         `json:"to"`
	Manifests []handoverRecord `json:"manifests"`
	Citation  string           `json:"labelCitation"`
	Notice    string           `json:"notice"`
}

func (s *Server) handleManifests(w http.ResponseWriter, r *http.Request) {
	from, to, err := windowParams(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := manifestsResponse{
		From: from, To: to, Manifests: []handoverRecord{},
		Citation: bmw.TransportLabelCitation,
		Notice:   "The Rules prescribe no manifest form and no barcode document. The label below is Schedule IV Part B, whose fields are the Rules' own; the itemised weights beside it are this tool's own handover note.",
	}
	s.store.Read(func(register *bmw.Register) {
		for _, m := range register.Ledger.Manifests(from, to) {
			out.Manifests = append(out.Manifests, handoverRecord{
				Manifest: m,
				Label:    m.Label(register.Occupier, &register.Ledger),
			})
		}
	})
	writeJSON(w, http.StatusOK, out)
}

type returnResponse struct {
	Return   bmw.Return        `json:"return"`
	Sheet    []bmw.FormSection `json:"sheet"`
	Occupier bmw.Occupier      `json:"occupier"`
	FormIV   formIVInfo        `json:"formIV"`
}

func (s *Server) handleReturn(w http.ResponseWriter, r *http.Request) {
	year, err := yearParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := returnResponse{FormIV: formIVInfo{
		Sourced: bmw.FormIVLayoutSourced,
		Notice:  bmw.FormIVWorkingLayoutNotice,
		Rules:   "Bio-Medical Waste Management Rules, 2016",
	}}
	s.store.Read(func(register *bmw.Register) {
		out.Occupier = register.Occupier
		out.Return = register.Return(year)
		out.Sheet = bmw.AnnualReportSheet(out.Return, register.Occupier, register.Params)
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleRegisterCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="waste-ledger.csv"`)
	// The status line goes out with the first byte, so a write that fails
	// part-way can only stop. Nothing is lost: an export does not touch the
	// data file.
	s.store.Read(func(register *bmw.Register) {
		_ = bmw.WriteLedgerCSV(w, &register.Ledger)
	})
}

func (s *Server) handleReturnCSV(w http.ResponseWriter, r *http.Request) {
	year, err := yearParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="annual-return-%d.csv"`, year))
	s.store.Read(func(register *bmw.Register) {
		_ = bmw.WriteReturnCSV(w, register.Return(year), register.Occupier)
	})
}

func (s *Server) handleManifestCSV(w http.ResponseWriter, r *http.Request) {
	on, err := dateParam(r, "on")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	query := r.URL.Query()
	facility := strings.TrimSpace(query.Get("facility"))
	if on.Zero() || facility == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("a handover note needs the date and the facility it was handed to"))
		return
	}

	var manifest bmw.Manifest
	var occupier bmw.Occupier
	var lookupErr error
	s.store.Read(func(register *bmw.Register) {
		occupier = register.Occupier
		manifest, lookupErr = register.Ledger.Manifest(on, facility, strings.TrimSpace(query.Get("vehicle")))
	})
	if lookupErr != nil {
		writeError(w, http.StatusNotFound, lookupErr)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="handover-%s.csv"`, on))
	_ = bmw.WriteManifestCSV(w, manifest, occupier)
}

// ---------- the one write ----------

// handleAppendEntry appends a line to the register. A plain entry, a correction
// and a void all come through here, because all three are the same thing: a new
// line. The domain decides whether it is allowed.
func (s *Server) handleAppendEntry(w http.ResponseWriter, r *http.Request) {
	var in bmw.Entry
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved bmw.Entry
	if err := s.store.Write(func(register *bmw.Register) error {
		var err error
		saved, err = register.Append(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type settingsRequest struct {
	Occupier *bmw.Occupier `json:"occupier"`
	Params   *bmw.Params   `json:"params"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *bmw.Register) error {
		if in.Occupier != nil {
			register.Occupier = *in.Occupier
		}
		if in.Params != nil {
			if _, err := bmw.ParsePeriodBasis(string(in.Params.ReturnPeriod)); err != nil {
				return err
			}
			register.Params = *in.Params
		}
		register.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

func dateParam(r *http.Request, name string) (bmw.Date, error) {
	return bmw.ParseDate(r.URL.Query().Get(name))
}

func windowParams(r *http.Request) (from, to bmw.Date, err error) {
	if from, err = dateParam(r, "from"); err != nil {
		return bmw.Date{}, bmw.Date{}, err
	}
	if to, err = dateParam(r, "to"); err != nil {
		return bmw.Date{}, bmw.Date{}, err
	}
	if !from.Zero() && !to.Zero() && to.Before(from) {
		return bmw.Date{}, bmw.Date{}, fmt.Errorf("the window ends on %s, before it starts on %s", to, from)
	}
	return from, to, nil
}

func yearParam(r *http.Request) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("year"))
	if raw == "" {
		return bmw.Today().Year, nil
	}
	year, err := strconv.Atoi(raw)
	if err != nil || year < 1900 || year > 2200 {
		return 0, fmt.Errorf("%q is not a year this tool will report on", raw)
	}
	return year, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

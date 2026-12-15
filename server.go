package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/spcb-consent-cte-cto-form/internal/consent"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large: one consent, one manifest line, one declaration at a time.
const maxBodyBytes = 1 << 20 // 1 MiB

// Server wires the local web interface and the JSON API over one Store.
//
// NOTE WHAT IS NOT HERE. There is no PUT and no DELETE on a manifest entry, at
// any path. The manifest register is append-only and the API has no door for an
// edit to come through: a correction is a POST of a new entry that names the one
// it supersedes. The consent register does have PUT and DELETE, because a row
// there is somebody's transcription of a certificate in their own drawer and a
// typed number has to be correctable — and nothing in this tool claims that
// register is tamper-evident.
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
	// A local tool still sets the headers that stop a stray page in another
	// tab reading a factory's register.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/consents", s.handleConsents)
	s.mux.HandleFunc("GET /api/ledger", s.handleLedger)
	s.mux.HandleFunc("GET /api/return", s.handleReturn)
	s.mux.HandleFunc("GET /api/sheet", s.handleSheet)
	s.mux.HandleFunc("GET /api/pack", s.handlePack)
	s.mux.HandleFunc("GET /api/verify", s.handleVerify)

	s.mux.HandleFunc("GET /api/ledger.csv", s.handleLedgerCSV)
	s.mux.HandleFunc("GET /api/consents.csv", s.handleConsentsCSV)
	s.mux.HandleFunc("GET /api/calendar.csv", s.handleCalendarCSV)
	s.mux.HandleFunc("GET /api/sheet.csv", s.handleSheetCSV)
	s.mux.HandleFunc("GET /api/pack.csv", s.handlePackCSV)

	// The one write the manifest register has.
	s.mux.HandleFunc("POST /api/entry", s.handleAppendEntry)

	s.mux.HandleFunc("POST /api/consents", s.handleAddConsent)
	s.mux.HandleFunc("PUT /api/consents/{id}", s.handleReplaceConsent)
	s.mux.HandleFunc("DELETE /api/consents/{id}", s.handleRemoveConsent)

	s.mux.HandleFunc("POST /api/declaration", s.handleDeclare)
	s.mux.HandleFunc("POST /api/filing", s.handleFiling)
	s.mux.HandleFunc("POST /api/documents", s.handleAddDocument)
	s.mux.HandleFunc("DELETE /api/documents/{id}", s.handleRemoveDocument)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
}

// ---------- reads ----------

type noticeInfo struct {
	WorkingLayout string            `json:"workingLayout"`
	Form10Unit    string            `json:"form10Unit"`
	Pack          string            `json:"pack"`
	FieldSources  map[string]string `json:"fieldSources"`
	Citations     map[string]string `json:"citations"`
	MaxQuantity   string            `json:"maxQuantity"`
	Rounding      string            `json:"rounding"`
	Chain         string            `json:"chain"`
}

type stateResponse struct {
	Today      consent.Date          `json:"today"`
	DataFile   string                `json:"dataFile"`
	Occupier   consent.Occupier      `json:"occupier"`
	Params     consent.Params        `json:"params"`
	ParamState []consent.ParamState  `json:"paramStates"`
	Cockpit    consent.Cockpit       `json:"cockpit"`
	Consents   []consent.ConsentView `json:"consents"`
	Facilities []consent.Entry       `json:"facilities"`
	Documents  []consent.Document    `json:"documents"`
	Filings    []consent.Filing      `json:"filings"`
	Years      []int                 `json:"years"`
	Entries    int                   `json:"entries"`
	Units      []unitInfo            `json:"units"`
	Categories []categoryInfo        `json:"categories"`
	Kinds      []labelled            `json:"kinds"`
	Acts       []labelled            `json:"acts"`
	Notices    noticeInfo            `json:"notices"`
}

type unitInfo struct {
	Code  consent.Unit `json:"code"`
	Label string       `json:"label"`
}

type categoryInfo struct {
	Code      consent.Category `json:"code"`
	Label     string           `json:"label"`
	Criteria  string           `json:"criteria"`
	Confirmed bool             `json:"confirmed"`
	Source    string           `json:"source"`
}

type labelled struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	today := consent.Today()
	out := stateResponse{
		Today:      today,
		DataFile:   s.store.Path(),
		Facilities: []consent.Entry{},
		Years:      []int{},
		Notices: noticeInfo{
			WorkingLayout: consent.WorkingLayoutNotice,
			Form10Unit:    consent.Form10UnitNotice,
			Pack:          consent.PackNotice,
			FieldSources: map[string]string{
				string(consent.FormV):  consent.FormVSource,
				string(consent.Form4):  consent.Form4Source,
				string(consent.Form10): consent.Form10Source,
			},
			Citations: map[string]string{
				string(consent.FormV):  consent.FormV.Citation(),
				string(consent.Form4):  consent.Form4.Citation(),
				string(consent.Form10): consent.Form10.Citation(),
			},
			MaxQuantity: consent.Qty{Thousandths: consent.MaxThousandths, Unit: consent.Kilograms}.Decimal(),
			Rounding:    "quantities are stored as exact integer thousandths of their own unit — grams, or millilitres — and shown to three decimal places. No quantity is ever a binary float, not even while it is being parsed.",
			Chain:       "each manifest entry hashes the previous entry's hash together with its own content, under the canonical form named on that entry. Verify re-walks the chain and names the line that breaks. It detects an edit in the middle of the file; it is not a signature and cannot detect the whole file being rewritten.",
		},
	}
	for _, unit := range consent.Units() {
		out.Units = append(out.Units, unitInfo{Code: unit, Label: unit.Label()})
	}
	for _, kind := range []consent.Kind{consent.CTE, consent.CTO, consent.Authorisation} {
		out.Kinds = append(out.Kinds, labelled{Code: string(kind), Label: kind.Label()})
	}
	for _, act := range consent.Acts() {
		out.Acts = append(out.Acts, labelled{Code: string(act), Label: act.Short()})
	}

	s.store.Read(func(register *consent.Register) {
		out.Occupier = register.Occupier
		out.Params = register.Params
		out.ParamState = register.Params.ParamStates()
		out.Cockpit = register.Cockpit(today)
		out.Consents = register.ConsentViews(today)
		out.Facilities = append(out.Facilities, register.Ledger.Facilities()...)
		out.Documents = append([]consent.Document{}, register.Documents...)
		out.Filings = append([]consent.Filing{}, register.Filings...)
		out.Entries = len(register.Ledger.Entries)
		for _, category := range register.Params.Categories {
			out.Categories = append(out.Categories, categoryInfo{
				Code: category.Name, Label: category.Name.Label(),
				Criteria: category.Criteria, Confirmed: category.Confirmed, Source: category.Source,
			})
		}
		years := register.Ledger.FinancialYears()
		seen := map[int]bool{}
		for _, year := range years {
			seen[year] = true
			out.Years = append(out.Years, year)
		}
		// The year the register has no movements in is still a year a return
		// falls due for, so the calendar's years go in the picker too.
		for _, alert := range register.Returns(today) {
			if parts := strings.Split(alert.ID, "."); len(parts) == 2 {
				if year, err := strconv.Atoi(parts[1]); err == nil && !seen[year] {
					seen[year] = true
					out.Years = append(out.Years, year)
				}
			}
		}
	})
	sortYearsDescending(out.Years)
	writeJSON(w, http.StatusOK, out)
}

func sortYearsDescending(years []int) {
	for i := range years {
		for j := i + 1; j < len(years); j++ {
			if years[j] > years[i] {
				years[i], years[j] = years[j], years[i]
			}
		}
	}
}

func (s *Server) handleConsents(w http.ResponseWriter, r *http.Request) {
	var out []consent.ConsentView
	s.store.Read(func(register *consent.Register) {
		out = register.ConsentViews(consent.Today())
	})
	if out == nil {
		out = []consent.ConsentView{}
	}
	writeJSON(w, http.StatusOK, out)
}

type ledgerResponse struct {
	Rows      []consent.Row       `json:"rows"`
	Movements []consent.Movement  `json:"movements"`
	Chain     consent.ChainResult `json:"chain"`
}

func (s *Server) handleLedger(w http.ResponseWriter, r *http.Request) {
	out := ledgerResponse{Rows: []consent.Row{}, Movements: []consent.Movement{}}
	s.store.Read(func(register *consent.Register) {
		out.Rows = append(out.Rows, register.Ledger.Rows()...)
		out.Movements = append(out.Movements, register.Ledger.Movements()...)
		out.Chain = register.Ledger.Verify()
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleReturn(w http.ResponseWriter, r *http.Request) {
	year, err := yearParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out consent.Return
	s.store.Read(func(register *consent.Register) { out = register.AnnualReturn(year) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var out consent.ChainResult
	s.store.Read(func(register *consent.Register) { out = register.Ledger.Verify() })
	writeJSON(w, http.StatusOK, out)
}

// sheet reads the form and its subject off the query and renders the worksheet.
func (s *Server) sheet(r *http.Request) (consent.Sheet, consent.Occupier, error) {
	form, err := consent.ParseFormID(r.URL.Query().Get("form"))
	if err != nil {
		return consent.Sheet{}, consent.Occupier{}, err
	}
	var sheet consent.Sheet
	var occupier consent.Occupier
	var sheetErr error

	if form == consent.Form10 {
		seq, err := intParam(r, "seq")
		if err != nil {
			return consent.Sheet{}, consent.Occupier{}, err
		}
		if seq == 0 {
			return consent.Sheet{}, consent.Occupier{}, fmt.Errorf("a manifest is printed for one dispatch: say which entry")
		}
		s.store.Read(func(register *consent.Register) {
			occupier = register.Occupier
			sheet, sheetErr = register.Form10Sheet(seq)
		})
		return sheet, occupier, sheetErr
	}

	year, err := yearParam(r)
	if err != nil {
		return consent.Sheet{}, consent.Occupier{}, err
	}
	s.store.Read(func(register *consent.Register) {
		occupier = register.Occupier
		if form == consent.FormV {
			sheet = register.FormVSheet(year)
		} else {
			sheet = register.Form4Sheet(year)
		}
	})
	return sheet, occupier, nil
}

func (s *Server) handleSheet(w http.ResponseWriter, r *http.Request) {
	sheet, _, err := s.sheet(r)
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, sheet)
}

func (s *Server) handlePack(w http.ResponseWriter, r *http.Request) {
	id, err := intParam(r, "consent")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var pack consent.RenewalPack
	var packErr error
	s.store.Read(func(register *consent.Register) {
		pack, packErr = register.RenewalPack(id, consent.Today())
	})
	if packErr != nil {
		writeError(w, http.StatusNotFound, packErr)
		return
	}
	writeJSON(w, http.StatusOK, pack)
}

// ---------- exports ----------

func (s *Server) handleLedgerCSV(w http.ResponseWriter, r *http.Request) {
	csvHeaders(w, "manifest-register.csv")
	s.store.Read(func(register *consent.Register) {
		_ = consent.WriteLedgerCSV(w, &register.Ledger)
	})
}

func (s *Server) handleConsentsCSV(w http.ResponseWriter, r *http.Request) {
	csvHeaders(w, "consent-register.csv")
	s.store.Read(func(register *consent.Register) {
		_ = consent.WriteConsentsCSV(w, register.ConsentViews(consent.Today()))
	})
}

func (s *Server) handleCalendarCSV(w http.ResponseWriter, r *http.Request) {
	csvHeaders(w, "compliance-calendar.csv")
	s.store.Read(func(register *consent.Register) {
		_ = consent.WriteCalendarCSV(w, register.Cockpit(consent.Today()))
	})
}

func (s *Server) handleSheetCSV(w http.ResponseWriter, r *http.Request) {
	sheet, occupier, err := s.sheet(r)
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	csvHeaders(w, fmt.Sprintf("%s-worksheet.csv", sheet.Form))
	_ = consent.WriteSheetCSV(w, sheet, occupier)
}

func (s *Server) handlePackCSV(w http.ResponseWriter, r *http.Request) {
	id, err := intParam(r, "consent")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var pack consent.RenewalPack
	var packErr error
	s.store.Read(func(register *consent.Register) {
		pack, packErr = register.RenewalPack(id, consent.Today())
	})
	if packErr != nil {
		writeError(w, http.StatusNotFound, packErr)
		return
	}
	csvHeaders(w, fmt.Sprintf("renewal-pack-%d.csv", id))
	_ = consent.WritePackCSV(w, pack)
}

// ---------- writes ----------

// handleAppendEntry appends a line to the manifest register. A dispatch, a
// receipt, a rejection, a correction and a void all come through here, because
// all five are the same thing: a new line. The domain decides what is allowed.
func (s *Server) handleAppendEntry(w http.ResponseWriter, r *http.Request) {
	var in consent.Entry
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved consent.Entry
	if err := s.store.Write(func(register *consent.Register) error {
		var err error
		saved, err = register.Append(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleAddConsent(w http.ResponseWriter, r *http.Request) {
	var in consent.Consent
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved consent.Consent
	if err := s.store.Write(func(register *consent.Register) error {
		var err error
		saved, err = register.AddConsent(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleReplaceConsent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a consent id", r.PathValue("id")))
		return
	}
	var in consent.Consent
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved consent.Consent
	if err := s.store.Write(func(register *consent.Register) error {
		var err error
		saved, err = register.ReplaceConsent(id, in)
		return err
	}); err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleRemoveConsent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a consent id", r.PathValue("id")))
		return
	}
	if err := s.store.Write(func(register *consent.Register) error {
		return register.RemoveConsent(id)
	}); err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": strconv.Itoa(id)})
}

func (s *Server) handleDeclare(w http.ResponseWriter, r *http.Request) {
	var in consent.NilDeclaration
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved consent.NilDeclaration
	if err := s.store.Write(func(register *consent.Register) error {
		var err error
		saved, err = register.Declare(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleFiling(w http.ResponseWriter, r *http.Request) {
	var in consent.Filing
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved consent.Filing
	if err := s.store.Write(func(register *consent.Register) error {
		var err error
		saved, err = register.RecordFiling(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleAddDocument(w http.ResponseWriter, r *http.Request) {
	var in consent.Document
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved consent.Document
	if err := s.store.Write(func(register *consent.Register) error {
		var err error
		saved, err = register.AddDocument(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleRemoveDocument(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a document id", r.PathValue("id")))
		return
	}
	if err := s.store.Write(func(register *consent.Register) error {
		return register.RemoveDocument(id)
	}); err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": strconv.Itoa(id)})
}

type settingsRequest struct {
	Occupier *consent.Occupier `json:"occupier"`
	Params   *consent.Params   `json:"params"`
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in settingsRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *consent.Register) error {
		if in.Occupier != nil {
			register.Occupier = *in.Occupier
		}
		if in.Params != nil {
			for _, category := range in.Params.Categories {
				if _, err := consent.ParseCategory(string(category.Name)); err != nil {
					return err
				}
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

func yearParam(r *http.Request) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("year"))
	if raw == "" {
		// The return in hand is for the financial year that has ended.
		today := consent.Today()
		if today.Month >= 4 {
			return consent.FinancialYearOf(today) - 1, nil
		}
		return consent.FinancialYearOf(today), nil
	}
	year, err := strconv.Atoi(raw)
	if err != nil || year < 1900 || year > 2200 {
		return 0, fmt.Errorf("%q is not a financial year this tool will report on", raw)
	}
	return year, nil
}

func intParam(r *http.Request, name string) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("%q is not a %s", raw, name)
	}
	return value, nil
}

// statusFor keeps a lookup miss a 404 and everything else a 400, so a request
// for something that is not there does not read as a rejected request.
func statusFor(err error) int {
	if err != nil && strings.Contains(err.Error(), "there is no ") {
		return http.StatusNotFound
	}
	return http.StatusBadRequest
}

func csvHeaders(w http.ResponseWriter, filename string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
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

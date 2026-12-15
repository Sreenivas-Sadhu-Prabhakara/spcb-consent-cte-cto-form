package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/spcb-consent-cte-cto-form/internal/consent"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	store, err := OpenStore(filepath.Join(dir, "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(store, os.DirFS(dir))
}

func do(t *testing.T, s *Server, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	request := httptest.NewRequest(method, path, reader)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	s.ServeHTTP(recorder, request)
	return recorder
}

func decode(t *testing.T, recorder *httptest.ResponseRecorder, target any) {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), target); err != nil {
		t.Fatalf("decode: %v — body %s", err, recorder.Body.String())
	}
}

func TestStateCarriesTheNoticesAndTheParameters(t *testing.T) {
	s := newTestServer(t)
	var state struct {
		Today      consent.Date         `json:"today"`
		ParamState []consent.ParamState `json:"paramStates"`
		Cockpit    consent.Cockpit      `json:"cockpit"`
		Notices    struct {
			WorkingLayout string            `json:"workingLayout"`
			Form10Unit    string            `json:"form10Unit"`
			FieldSources  map[string]string `json:"fieldSources"`
			Citations     map[string]string `json:"citations"`
			Chain         string            `json:"chain"`
		} `json:"notices"`
		Categories []struct {
			Code     string `json:"code"`
			Criteria string `json:"criteria"`
		} `json:"categories"`
		Units []struct {
			Code string `json:"code"`
		} `json:"units"`
	}
	decode(t, do(t, s, "GET", "/api/state", nil), &state)

	if state.Today.Zero() {
		t.Error("the state does not say what day it is")
	}
	if state.Notices.WorkingLayout != consent.WorkingLayoutNotice {
		t.Error("the interface is not given the worksheet notice verbatim")
	}
	if !strings.Contains(state.Notices.Form10Unit, "will NOT convert") {
		t.Error("the interface is not told about the Form 10 unit mismatch")
	}
	for _, form := range []string{"formV", "form4", "form10"} {
		if state.Notices.FieldSources[form] == "" {
			t.Errorf("no field source for %s", form)
		}
		if state.Notices.Citations[form] == "" {
			t.Errorf("no citation for %s", form)
		}
	}
	if !strings.Contains(state.Notices.Chain, "not a signature") {
		t.Errorf("the chain claim overreaches: %q", state.Notices.Chain)
	}
	if len(state.ParamState) < 3 {
		t.Fatalf("got %d parameters", len(state.ParamState))
	}
	for _, param := range state.ParamState {
		if param.Confirmed {
			t.Errorf("parameter %s arrives confirmed", param.ID)
		}
	}
	if !state.Cockpit.Draft || len(state.Cockpit.Blocking) == 0 {
		t.Error("a fresh register is not reported as blocking")
	}
	if len(state.Categories) != 4 {
		t.Errorf("got %d categories", len(state.Categories))
	}
	for _, category := range state.Categories {
		if category.Criteria != "" {
			t.Errorf("the %s category arrives with a criterion", category.Code)
		}
	}
	if len(state.Units) != 2 {
		t.Errorf("got %d units, want kilograms and litres", len(state.Units))
	}
}

// The API has no door for an edit to a manifest line to come through.
func TestNoEditOrDeletePathOnTheManifestRegister(t *testing.T) {
	s := newTestServer(t)
	for _, method := range []string{"PUT", "PATCH", "DELETE"} {
		recorder := do(t, s, method, "/api/entry", map[string]string{})
		if recorder.Code == http.StatusOK {
			t.Errorf("%s /api/entry was accepted", method)
		}
		if recorder.Code != http.StatusMethodNotAllowed {
			t.Logf("%s /api/entry returned %d", method, recorder.Code)
		}
	}
	for _, path := range []string{"/api/entry/1", "/api/ledger/1"} {
		for _, method := range []string{"PUT", "DELETE"} {
			if recorder := do(t, s, method, path, map[string]string{}); recorder.Code == http.StatusOK {
				t.Errorf("%s %s was accepted", method, path)
			}
		}
	}
}

func TestAppendEntryAndReplay(t *testing.T) {
	s := newTestServer(t)
	entry := map[string]any{
		"kind": "dispatch", "movementOn": "2025-06-14", "consignmentRef": "CONS-1", "manifestNo": "M-101",
		"wasteStream": "Spent pickling acid", "scheduleRef": "from our authorisation",
		"quantity": map[string]any{"thousandths": 900000, "unit": "kg"}, "containers": 4,
		"physicalForm": "Liquid", "transporter": "Sri Lakshmi Carriers", "transporterAuth": "TR/1",
		"vehicle": "KA-05-AB-1234", "vehicleType": "Tanker",
		"facility": "Common TSDF", "facilityAuth": "TSDF/42", "by": "A. Rao",
	}
	var saved consent.Entry
	decode(t, do(t, s, "POST", "/api/entry", entry), &saved)
	if saved.Seq != 1 || saved.Hash == "" || saved.Version != consent.EntryCanonicalVersion {
		t.Fatalf("saved = %+v", saved)
	}
	if saved.RecordedAt == "" {
		t.Error("the entry came back without a recording stamp")
	}

	// A back-dated entry is refused at the API too.
	entry["recordedAt"] = "2020-01-01T00:00:00Z"
	if recorder := do(t, s, "POST", "/api/entry", entry); recorder.Code != http.StatusBadRequest {
		t.Errorf("a back-dated entry returned %d", recorder.Code)
	}
	delete(entry, "recordedAt")

	// An unknown field is refused rather than silently dropped.
	entry["quantityKg"] = "900"
	if recorder := do(t, s, "POST", "/api/entry", entry); recorder.Code != http.StatusBadRequest {
		t.Errorf("an unknown field returned %d", recorder.Code)
	}
	delete(entry, "quantityKg")

	var ledger struct {
		Rows      []consent.Row       `json:"rows"`
		Movements []consent.Movement  `json:"movements"`
		Chain     consent.ChainResult `json:"chain"`
	}
	decode(t, do(t, s, "GET", "/api/ledger", nil), &ledger)
	if len(ledger.Rows) != 1 || len(ledger.Movements) != 1 {
		t.Fatalf("ledger = %+v", ledger)
	}
	if !ledger.Chain.OK {
		t.Errorf("chain = %+v", ledger.Chain)
	}
	if ledger.Movements[0].Dispatched.Decimal() != "900.000" {
		t.Errorf("dispatched = %s", ledger.Movements[0].Dispatched)
	}

	var verify consent.ChainResult
	decode(t, do(t, s, "GET", "/api/verify", nil), &verify)
	if verify.State != consent.ChainOK {
		t.Errorf("verify = %+v", verify)
	}

	var ret consent.Return
	decode(t, do(t, s, "GET", "/api/return?year=2025", nil), &ret)
	if ret.ManifestLines != 1 {
		t.Errorf("return = %+v", ret)
	}
	if !ret.Draft {
		t.Error("the return is not a draft despite the unconfirmed parameter")
	}
}

func TestConsentLifecycleOverTheAPI(t *testing.T) {
	s := newTestServer(t)
	body := map[string]any{
		"kind": "cto", "acts": []string{"water", "air"}, "number": "PCB/CTO/2024/8841",
		"authority": "KSPCB", "unit": "Unit 2", "category": "orange",
		"grantedOn": "2024-04-02", "validFrom": "2024-04-02", "validUntil": "2026-03-31",
		"validityNote": "clause 2", "documentRef": "green folder",
	}
	var saved consent.Consent
	decode(t, do(t, s, "POST", "/api/consents", body), &saved)
	if saved.ID != 1 {
		t.Fatalf("saved = %+v", saved)
	}

	// A category that is a select element's own label text is refused.
	body["category"] = "— not recorded —"
	if recorder := do(t, s, "POST", "/api/consents", body); recorder.Code != http.StatusBadRequest {
		t.Errorf("label text as a category returned %d", recorder.Code)
	}
	body["category"] = "orange"

	body["number"] = "PCB/CTO/2024/8842"
	var replaced consent.Consent
	decode(t, do(t, s, "PUT", "/api/consents/1", body), &replaced)
	if replaced.Number != "PCB/CTO/2024/8842" {
		t.Errorf("replaced = %+v", replaced)
	}
	if recorder := do(t, s, "PUT", "/api/consents/99", body); recorder.Code != http.StatusNotFound {
		t.Errorf("replacing a consent that does not exist returned %d, want 404", recorder.Code)
	}

	var views []consent.ConsentView
	decode(t, do(t, s, "GET", "/api/consents", nil), &views)
	if len(views) != 1 || views[0].Standing.State != consent.StateLapsed {
		t.Errorf("views = %+v", views)
	}

	var pack consent.RenewalPack
	decode(t, do(t, s, "GET", "/api/pack?consent=1", nil), &pack)
	if pack.Notice == "" || len(pack.Items) == 0 {
		t.Errorf("pack = %+v", pack)
	}
	if recorder := do(t, s, "GET", "/api/pack?consent=99", nil); recorder.Code != http.StatusNotFound {
		t.Errorf("a pack for a consent that does not exist returned %d", recorder.Code)
	}

	if recorder := do(t, s, "DELETE", "/api/consents/1", nil); recorder.Code != http.StatusOK {
		t.Errorf("delete returned %d: %s", recorder.Code, recorder.Body.String())
	}
	if recorder := do(t, s, "DELETE", "/api/consents/1", nil); recorder.Code != http.StatusNotFound {
		t.Errorf("deleting twice returned %d, want 404", recorder.Code)
	}
}

func TestSheetEndpoints(t *testing.T) {
	s := newTestServer(t)
	decode(t, do(t, s, "POST", "/api/entry", map[string]any{
		"kind": "dispatch", "movementOn": "2025-06-14", "manifestNo": "M-101",
		"wasteStream": "Spent pickling acid", "quantity": map[string]any{"thousandths": 900000, "unit": "kg"},
		"facility": "Common TSDF",
	}), &consent.Entry{})

	for _, form := range []string{"formV", "form4"} {
		var sheet consent.Sheet
		decode(t, do(t, s, "GET", "/api/sheet?form="+form+"&year=2025", nil), &sheet)
		if sheet.Notice != consent.WorkingLayoutNotice {
			t.Errorf("%s does not carry the notice", form)
		}
		if len(sheet.Sections) == 0 {
			t.Errorf("%s has no sections", form)
		}
	}

	var manifest consent.Sheet
	decode(t, do(t, s, "GET", "/api/sheet?form=form10&seq=1", nil), &manifest)
	if len(manifest.Sections) != 2 || len(manifest.Sections[0].Items) != 16 {
		t.Errorf("the manifest sheet is wrong: %d sections", len(manifest.Sections))
	}

	if recorder := do(t, s, "GET", "/api/sheet?form=form10", nil); recorder.Code != http.StatusBadRequest {
		t.Errorf("a manifest with no entry returned %d", recorder.Code)
	}
	if recorder := do(t, s, "GET", "/api/sheet?form=form10&seq=99", nil); recorder.Code != http.StatusNotFound {
		t.Errorf("a manifest for a line that does not exist returned %d, want 404", recorder.Code)
	}
	if recorder := do(t, s, "GET", "/api/sheet?form=formZ&year=2025", nil); recorder.Code != http.StatusBadRequest {
		t.Errorf("an unknown form returned %d", recorder.Code)
	}
	if recorder := do(t, s, "GET", "/api/return?year=notayear", nil); recorder.Code != http.StatusBadRequest {
		t.Errorf("a bad year returned %d", recorder.Code)
	}
}

func TestDeclarationAndFilingOverTheAPI(t *testing.T) {
	s := newTestServer(t)
	var declaration consent.NilDeclaration
	decode(t, do(t, s, "POST", "/api/declaration", map[string]any{
		"financialYear": 2025, "by": "A. Rao", "on": "2026-04-10", "statement": "the line was not run",
	}), &declaration)
	if declaration.RecordedAt == "" {
		t.Error("the declaration came back without a stamp")
	}

	var ret consent.Return
	decode(t, do(t, s, "GET", "/api/return?year=2025", nil), &ret)
	if !strings.Contains(ret.Basis, "NIL RETURN BY DECLARATION") {
		t.Errorf("basis = %q", ret.Basis)
	}

	// With a declaration standing, a manifest for the same year is still
	// accepted — the register never silently refuses a fact — and the return
	// then says the two contradict each other.
	decode(t, do(t, s, "POST", "/api/entry", map[string]any{
		"kind": "dispatch", "movementOn": "2025-06-14", "wasteStream": "Spent acid",
		"quantity": map[string]any{"thousandths": 1000, "unit": "kg"}, "facility": "Common TSDF",
	}), &consent.Entry{})
	decode(t, do(t, s, "GET", "/api/return?year=2025", nil), &ret)
	if ret.Contradiction == "" {
		t.Error("the contradiction is not reported")
	}

	var filing consent.Filing
	decode(t, do(t, s, "POST", "/api/filing", map[string]any{
		"form": "form4", "financialYear": 2025, "filedOn": "2026-06-20", "reference": "ack/1", "by": "A. Rao",
	}), &filing)
	if filing.RecordedAt == "" {
		t.Error("the filing came back without a stamp")
	}
	if recorder := do(t, s, "POST", "/api/filing", map[string]any{
		"form": "form10", "financialYear": 2025, "filedOn": "2026-06-20",
	}); recorder.Code != http.StatusBadRequest {
		t.Errorf("a manifest recorded as a filing returned %d", recorder.Code)
	}
}

func TestDocumentsOverTheAPI(t *testing.T) {
	s := newTestServer(t)
	var saved consent.Document
	decode(t, do(t, s, "POST", "/api/documents", map[string]any{
		"name": "Site plan", "ref": "drawing tube, works office",
	}), &saved)
	if saved.ID != 1 {
		t.Fatalf("saved = %+v", saved)
	}
	if recorder := do(t, s, "POST", "/api/documents", map[string]any{"name": "No reference"}); recorder.Code != http.StatusBadRequest {
		t.Errorf("a document with no reference returned %d", recorder.Code)
	}
	if recorder := do(t, s, "DELETE", "/api/documents/1", nil); recorder.Code != http.StatusOK {
		t.Errorf("delete returned %d", recorder.Code)
	}
	if recorder := do(t, s, "DELETE", "/api/documents/1", nil); recorder.Code != http.StatusNotFound {
		t.Errorf("deleting twice returned %d, want 404", recorder.Code)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	s := newTestServer(t)
	params := consent.DefaultParams()
	params.RenewalLeadDays.Value = 120
	params.RenewalLeadDays.Confirmed = true
	params.RenewalLeadDays.By = "A. Rao"
	params.Form4Due.Confirmed = true
	params.Form4Due.By = "A. Rao"

	var state struct {
		Params     consent.Params       `json:"params"`
		ParamState []consent.ParamState `json:"paramStates"`
		Occupier   consent.Occupier     `json:"occupier"`
	}
	decode(t, do(t, s, "PUT", "/api/settings", map[string]any{
		"params":   params,
		"occupier": map[string]any{"name": "Peenya Castings", "board": "KSPCB"},
	}), &state)

	if state.Params.RenewalLeadDays.Value != 120 || !state.Params.RenewalLeadDays.Confirmed {
		t.Errorf("params = %+v", state.Params.RenewalLeadDays)
	}
	if state.Occupier.Name != "Peenya Castings" {
		t.Errorf("occupier = %+v", state.Occupier)
	}
	blocking := 0
	for _, param := range state.ParamState {
		if param.Blocking {
			blocking++
		}
	}
	// The four category criteria and the Form V date are still unconfirmed.
	if blocking != 5 {
		t.Errorf("%d parameters still blocking, want 5", blocking)
	}

	// A category that is not one of the four is refused.
	bad := consent.DefaultParams()
	bad.Categories = append(bad.Categories, consent.CategoryRule{Name: consent.Category("amber")})
	if recorder := do(t, s, "PUT", "/api/settings", map[string]any{"params": bad}); recorder.Code != http.StatusBadRequest {
		t.Errorf("an invented category returned %d", recorder.Code)
	}
}

func TestExportsOverTheAPI(t *testing.T) {
	s := newTestServer(t)
	decode(t, do(t, s, "POST", "/api/entry", map[string]any{
		"kind": "dispatch", "movementOn": "2025-06-14", "manifestNo": "M-101", "wasteStream": "Spent acid",
		"quantity": map[string]any{"thousandths": 900000, "unit": "kg"}, "facility": "Common TSDF",
	}), &consent.Entry{})

	cases := map[string]string{
		"/api/ledger.csv":                     "APPEND-ONLY MANIFEST REGISTER",
		"/api/consents.csv":                   "CONSENT REGISTER",
		"/api/calendar.csv":                   "COMPLIANCE CALENDAR",
		"/api/sheet.csv?form=form4&year=2025": "THIS IS NOT A FILING",
		"/api/sheet.csv?form=form10&seq=1":    "UNIT",
	}
	for path, want := range cases {
		recorder := do(t, s, "GET", path, nil)
		if recorder.Code != http.StatusOK {
			t.Errorf("%s returned %d", path, recorder.Code)
			continue
		}
		if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/csv") {
			t.Errorf("%s content type = %q", path, got)
		}
		if !strings.Contains(recorder.Body.String(), want) {
			t.Errorf("%s does not contain %q", path, want)
		}
	}
	if recorder := do(t, s, "GET", "/api/pack.csv?consent=99", nil); recorder.Code != http.StatusNotFound {
		t.Errorf("a pack export for a missing consent returned %d", recorder.Code)
	}
}

func TestSecurityHeadersAndBodyLimit(t *testing.T) {
	s := newTestServer(t)
	recorder := do(t, s, "GET", "/api/state", nil)
	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"Cache-Control":          "no-store",
	} {
		if got := recorder.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}

	huge := strings.Repeat("x", maxBodyBytes+100)
	request := httptest.NewRequest("POST", "/api/entry", strings.NewReader(fmt.Sprintf(`{"note":%q}`, huge)))
	request.Header.Set("Content-Type", "application/json")
	out := httptest.NewRecorder()
	s.ServeHTTP(out, request)
	if out.Code != http.StatusBadRequest {
		t.Errorf("an oversized body returned %d", out.Code)
	}
}

func TestStoreRoundTripsTheWholeRegister(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(r *consent.Register) error {
		if _, err := r.AddConsent(consent.Consent{Kind: consent.CTO, Number: "X/1", ValidUntil: consent.MustParseDate("2027-03-31")}); err != nil {
			return err
		}
		if _, err := r.Append(consent.Entry{
			Kind: consent.Dispatch, MovementOn: consent.MustParseDate("2025-06-14"),
			WasteStream: "Spent acid", Facility: "Common TSDF",
			Quantity: consent.Qty{Thousandths: 900000, Unit: consent.Kilograms},
		}); err != nil {
			return err
		}
		_, err := r.AddDocument(consent.Document{Name: "Site plan", Ref: "tube"})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("the data file is mode %o; it holds a factory's consent numbers and waste movements", mode)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(r *consent.Register) {
		if len(r.Consents) != 1 || len(r.Ledger.Entries) != 1 || len(r.Documents) != 1 {
			t.Fatalf("reloaded register = %+v", r)
		}
		if got := r.Ledger.Entries[0].Quantity.Decimal(); got != "900.000" {
			t.Errorf("the quantity came back as %s", got)
		}
		if chain := r.Ledger.Verify(); !chain.OK {
			t.Errorf("the chain did not survive the round trip: %+v", chain)
		}
		if r.Params.FormVDue.Day != 30 {
			t.Error("the parameters did not survive the round trip")
		}
	})

	// A data file that is not JSON is an error, loudly, not an empty register.
	broken := filepath.Join(dir, "broken.json")
	if err := os.WriteFile(broken, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(broken); err == nil {
		t.Error("a corrupt data file opened as an empty register")
	}
}

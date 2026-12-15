package consent

import (
	"bytes"
	"strings"
	"testing"
)

func filledRegister(t *testing.T) *Register {
	t.Helper()
	r := New()
	r.Occupier = Occupier{
		Name: "Peenya Castings Pvt Ltd", Address: "Plot 14, Peenya Industrial Area, Bengaluru 560058",
		Phone: "080 2839 1100", Email: "works@example.invalid",
		AuthorisedPerson: "A. Rao", Designation: "Occupier",
		IndustryPrimary: "2731", Products: "grey iron castings",
		Capacity: "600 MT per annum", YearEstablished: "2009",
		Board: "Karnataka State Pollution Control Board", State: "Karnataka",
	}
	auth := consentRow("2027-03-31")
	auth.Kind = Authorisation
	auth.Acts = []Act{HazardousWasteRules}
	auth.Number = "HWM/AUTH/2024/0031"
	if _, err := r.AddConsent(auth); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AddConsent(consentRow("2027-03-31")); err != nil {
		t.Fatal(err)
	}
	mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))
	return r
}

// Trap 2: every sheet says what it is, in the same words, and names where its
// field list came from.
func TestEverySheetCarriesTheWorkingLayoutNotice(t *testing.T) {
	r := filledRegister(t)
	sheets := []Sheet{r.FormVSheet(2025), r.Form4Sheet(2025)}
	manifest, err := r.Form10Sheet(1)
	if err != nil {
		t.Fatal(err)
	}
	sheets = append(sheets, manifest)

	for _, sheet := range sheets {
		if sheet.Notice != WorkingLayoutNotice {
			t.Errorf("%s does not carry the notice verbatim: %q", sheet.Form, sheet.Notice)
		}
		if !strings.Contains(sheet.Notice, "WORKSHEET, NOT A FILING") {
			t.Errorf("%s notice = %q", sheet.Form, sheet.Notice)
		}
		if !strings.Contains(sheet.Notice, "this tool's own working layout") {
			t.Errorf("%s does not disclose whose layout it is: %q", sheet.Form, sheet.Notice)
		}
		if sheet.FieldSource == "" {
			t.Errorf("%s does not say where its field list came from", sheet.Form)
		}
		if !strings.Contains(sheet.FieldSource, "NOT") {
			t.Errorf("%s field source does not say what was not checked: %q", sheet.Form, sheet.FieldSource)
		}
		if sheet.Citation == "" {
			t.Errorf("%s does not carry the form's own citation", sheet.Form)
		}
		if len(sheet.Sections) == 0 {
			t.Errorf("%s has no sections", sheet.Form)
		}
	}
}

func TestFormVFollowsThePublishedParts(t *testing.T) {
	r := filledRegister(t)
	sheet := r.FormVSheet(2025)

	want := []string{"A", "B", "C", "D", "E", "F", "G", "H", "I"}
	if len(sheet.Sections) != len(want) {
		t.Fatalf("got %d parts, want %d", len(sheet.Sections), len(want))
	}
	for i, number := range want {
		if sheet.Sections[i].Number != number {
			t.Errorf("part %d is %q, want %q", i, sheet.Sections[i].Number, number)
		}
	}
	// Part A has no heading of its own in the published form.
	if sheet.Sections[0].Title != "PART A" {
		t.Errorf("Part A title = %q; the published form gives it no heading", sheet.Sections[0].Title)
	}
	// Parts G, H and I are published as prose instructions with no sub-items.
	for _, index := range []int{6, 7, 8} {
		section := sheet.Sections[index]
		if section.Prose == "" {
			t.Errorf("Part %s should carry the published instruction as prose", section.Number)
		}
		if len(section.Items) != 0 {
			t.Errorf("Part %s invents %d sub-items; the form has none", section.Number, len(section.Items))
		}
	}
	if !strings.Contains(sheet.Sections[7].Prose, "including abatement of pollution") {
		t.Errorf("Part H prose = %q", sheet.Sections[7].Prose)
	}
	// Part D carries the honest note about its own citation.
	partD := sheet.Sections[3]
	found := false
	for _, item := range partD.Items {
		if strings.Contains(item.Note, "No notification substituting the 2016 Rules into Form V was found") {
			found = true
		}
	}
	if !found {
		t.Error("Part D does not say which hazardous-waste rules its published heading cites")
	}
	// The hazardous-waste figure is derived, and the basis is on the sheet.
	if !strings.Contains(sheet.Basis, "Derived by replaying") {
		t.Errorf("basis = %q", sheet.Basis)
	}
}

func TestForm4KeepsPartsBAndCVisibleAsNotApplicable(t *testing.T) {
	r := filledRegister(t)
	sheet := r.Form4Sheet(2025)

	byNumber := map[string]FormSection{}
	for _, section := range sheet.Sections {
		byNumber[section.Number] = section
	}
	if _, ok := byNumber["B"]; !ok {
		t.Fatal("Part B was dropped from the sheet")
	}
	if _, ok := byNumber["C"]; !ok {
		t.Fatal("Part C was dropped from the sheet")
	}
	for _, number := range []string{"B", "C"} {
		for _, item := range byNumber[number].Items {
			if item.Origin != NotApplicable {
				t.Errorf("Part %s item %q is not marked as somebody else's", number, item.Number)
			}
		}
	}
	// Item 4a, inserted in 2021, is on the sheet and sourced.
	common := byNumber["1-4a"]
	found := false
	for _, item := range common.Items {
		if item.Number == "4a" {
			found = true
			if !strings.Contains(item.Note, "G.S.R. 798(E)") {
				t.Errorf("item 4a does not name the notification that inserted it: %q", item.Note)
			}
		}
	}
	if !found {
		t.Error("item 4a is missing")
	}
	// Part A's heading carries the 2021 amendment.
	if !strings.Contains(byNumber["A"].Title, "generators or importers") {
		t.Errorf("Part A heading = %q", byNumber["A"].Title)
	}
	// The register is honest about what it does not hold.
	partA := byNumber["A"]
	notHeldCount := 0
	for _, item := range partA.Items {
		if item.Origin == NotHeld {
			notHeldCount++
		}
	}
	if notHeldCount < 2 {
		t.Error("Part A claims to answer items this register cannot answer — in-house utilisation and closing storage")
	}
	if sheet.Draft != true {
		t.Error("a sheet resting on an unconfirmed due-date parameter is not a draft")
	}
}

func TestForm10RendersTheSixteenItemsAndTheRule19Copies(t *testing.T) {
	r := filledRegister(t)
	sheet, err := r.Form10Sheet(1)
	if err != nil {
		t.Fatal(err)
	}
	items := sheet.Sections[0].Items
	if len(items) != 16 {
		t.Fatalf("got %d items, want the form's 16", len(items))
	}
	for i, item := range items {
		if item.Number == "" || item.Label == "" {
			t.Errorf("item %d is incomplete: %+v", i, item)
		}
	}
	if items[13].Value != SenderCertificate {
		t.Error("item 14 does not carry the published sender's certificate wording")
	}

	// The seven copies are the RULE's, not the form's, and there are seven.
	copies := sheet.Sections[1]
	if len(copies.Items) != 7 {
		t.Fatalf("got %d copies, want 7", len(copies.Items))
	}
	if !strings.Contains(copies.Title, "NOT from Form 10") {
		t.Errorf("the copies table is attributed to the form: %q", copies.Title)
	}
	if !strings.Contains(copies.Items[6].Number, "Grey") {
		t.Errorf("copy 7 = %q", copies.Items[6].Number)
	}

	// The unit mismatch with item 11 is disclosed, not silently converted.
	if sheet.UnitNotice == "" || !strings.Contains(sheet.UnitNotice, "will NOT convert") {
		t.Errorf("unit notice = %q", sheet.UnitNotice)
	}
	if !strings.Contains(items[10].Value, "1.250") && !strings.Contains(items[10].Value, "900.000") {
		t.Errorf("item 11 value = %q", items[10].Value)
	}
	if !strings.Contains(items[10].Value, "kg") {
		t.Errorf("item 11 dropped the unit: %q", items[10].Value)
	}
}

func TestForm10RefusesASupersededOrNonDispatchLine(t *testing.T) {
	r := filledRegister(t)
	correction := dispatch("2025-06-14", "M-101", "870.250", Kilograms)
	correction.Supersedes = 1
	correction.Reason = "re-weighed"
	fixed := mustAppend(t, &r.Ledger, correction)

	if _, err := r.Form10Sheet(1); err == nil {
		t.Error("a manifest was printed from a superseded line")
	}
	if _, err := r.Form10Sheet(fixed.Seq); err != nil {
		t.Errorf("the standing correction would not print: %v", err)
	}
	mustAppend(t, &r.Ledger, Entry{Kind: Received, MovementOn: MustParseDate("2025-06-15"),
		DispatchSeq: fixed.Seq, Quantity: mustQty("870.250", Kilograms)})
	if _, err := r.Form10Sheet(3); err == nil {
		t.Error("a manifest was printed from a receipt line")
	}
	if _, err := r.Form10Sheet(99); err == nil {
		t.Error("a manifest was printed for a line that does not exist")
	}
}

// Dispatching under an authorisation that had already lapsed on the day is the
// thing a Board asks about, so the manifest says so on its face.
func TestForm10FlagsALapsedAuthorisationOnTheDispatchDate(t *testing.T) {
	r := New()
	auth := consentRow("2025-03-31")
	auth.Kind = Authorisation
	auth.Acts = []Act{HazardousWasteRules}
	auth.Number = "HWM/AUTH/2022/0007"
	if _, err := r.AddConsent(auth); err != nil {
		t.Fatal(err)
	}
	mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))

	sheet, err := r.Form10Sheet(1)
	if err != nil {
		t.Fatal(err)
	}
	item := sheet.Sections[0].Items[1]
	if !strings.Contains(item.Note, "ALREADY LAPSED ON THE DAY OF THIS DISPATCH") {
		t.Errorf("item 2 note = %q", item.Note)
	}
	if !strings.Contains(item.Note, "2025-03-31") {
		t.Errorf("the note does not name the expiry date: %q", item.Note)
	}

	// With no validity recorded it says it cannot tell, not that it is fine.
	undated := New()
	auth.ValidUntil = Date{}
	if _, err := undated.AddConsent(auth); err != nil {
		t.Fatal(err)
	}
	mustAppend(t, &undated.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))
	sheet, err = undated.Form10Sheet(1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sheet.Sections[0].Items[1].Note, "NOT RECORDED") {
		t.Errorf("item 2 note = %q", sheet.Sections[0].Items[1].Note)
	}
}

func TestSheetsSayWhenSomethingIsMissingRatherThanPrintingABlank(t *testing.T) {
	r := New()
	mustAppend(t, &r.Ledger, dispatch("2025-06-14", "", "900.000", Kilograms))
	sheet, err := r.Form10Sheet(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range sheet.Sections[0].Items {
		if item.Value == "" {
			t.Errorf("item %s printed an empty line", item.Number)
		}
	}
	manifestNo := sheet.Sections[0].Items[2]
	if !manifestNo.Missing {
		t.Error("a manifest with no document number is not flagged")
	}
	// Item 2 with no authorisation in the register says so.
	if !sheet.Sections[0].Items[1].Missing {
		t.Error("a manifest with no sender authorisation recorded is not flagged")
	}
}

func TestExportsCarryTheDisclosure(t *testing.T) {
	r := filledRegister(t)
	var buf bytes.Buffer
	if err := WriteSheetCSV(&buf, r.Form4Sheet(2025), r.Occupier); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	if !strings.Contains(text, "THIS IS NOT A FILING") {
		t.Error("the sheet export lost the disclosure")
	}
	if !strings.Contains(text, "DRAFT") {
		t.Error("a draft sheet exported without saying so")
	}
	if !strings.Contains(text, "NO MANIFEST") && !strings.Contains(text, "Derived by replaying") {
		t.Error("the sheet export lost the basis of its figures")
	}

	buf.Reset()
	if err := WriteLedgerCSV(&buf, &r.Ledger); err != nil {
		t.Fatal(err)
	}
	text = buf.String()
	for _, want := range []string{"APPEND-ONLY MANIFEST REGISTER", "quantity thousandths of unit", "canonical version", r.Ledger.Entries[0].Hash} {
		if !strings.Contains(text, want) {
			t.Errorf("the register export is missing %q", want)
		}
	}

	buf.Reset()
	if err := WriteCalendarCSV(&buf, r.Cockpit(MustParseDate("2026-05-12"))); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "parameter confirmed") {
		t.Error("the calendar export does not say whether each parameter is confirmed")
	}

	buf.Reset()
	if err := WriteConsentsCSV(&buf, r.ConsentViews(MustParseDate("2026-05-12"))); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "this tool confirms nothing against any Board") {
		t.Error("the consent export overclaims")
	}
}

func TestRenewalPack(t *testing.T) {
	r := filledRegister(t)
	if _, err := r.AddDocument(Document{Name: "Water cess returns 2025-26", Ref: "blue folder, cabinet 3"}); err != nil {
		t.Fatal(err)
	}
	pack, err := r.RenewalPack(2, MustParseDate("2026-05-12"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pack.Notice, "not an application") {
		t.Errorf("notice = %q", pack.Notice)
	}
	if pack.Held+pack.Missing != len(pack.Items) {
		t.Errorf("held %d + missing %d does not match %d items", pack.Held, pack.Missing, len(pack.Items))
	}
	labels := map[string]PackItem{}
	for _, item := range pack.Items {
		labels[item.Label] = item
	}
	if _, ok := labels["Hazardous-waste authorisation"]; !ok {
		t.Error("the pack does not list the hazardous-waste authorisation")
	}
	if item := labels["Evidence of compliance with the consent conditions"]; item.Where != "CONDITIONS NOT RECORDED" {
		t.Errorf("a consent nobody went through reads as %q", item.Where)
	}
	if item := labels["Water cess returns 2025-26"]; !item.Held {
		t.Error("a document in the vault is not counted as held")
	}
	for _, item := range pack.Items {
		if !item.Held && item.Where != "not recorded in this register" && item.Where != "CONDITIONS NOT RECORDED" {
			t.Errorf("a gap reads as %q", item.Where)
		}
	}
	var buf bytes.Buffer
	if err := WritePackCSV(&buf, pack); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "RENEWAL PACK") {
		t.Error("the pack export lost its heading")
	}
	if _, err := r.RenewalPack(99, Today()); err == nil {
		t.Error("a pack was built for a consent that does not exist")
	}
}

func TestDocumentVaultHoldsReferencesOnly(t *testing.T) {
	r := New()
	if _, err := r.AddDocument(Document{Name: "Site plan"}); err == nil {
		t.Error("a document with no reference to where it is kept was accepted")
	}
	if _, err := r.AddDocument(Document{Ref: "drawer"}); err == nil {
		t.Error("a document with no name was accepted")
	}
	saved, err := r.AddDocument(Document{Name: "Site plan", Ref: "drawing tube, works office"})
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID != 1 || saved.RecordedAt == "" {
		t.Errorf("saved = %+v", saved)
	}
	if err := r.RemoveDocument(saved.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.RemoveDocument(saved.ID); err == nil {
		t.Error("removing a document twice succeeded")
	}
}

package consent

import (
	"strings"
	"testing"
)

// A return period with no manifests at all. The sheet has to say that nothing
// was RECORDED, not that nothing was GENERATED.
func TestNoManifestRecordedIsNotNoWasteGenerated(t *testing.T) {
	r := New()
	ret := r.AnnualReturn(2025)

	if ret.ManifestLines != 0 {
		t.Fatalf("an empty register produced %d manifest lines", ret.ManifestLines)
	}
	if ret.Declaration.Declared {
		t.Fatal("an empty register declared that no waste was generated")
	}
	if !strings.Contains(ret.Basis, "NO MANIFEST HAS BEEN RECORDED IN THIS REGISTER") {
		t.Errorf("basis = %q", ret.Basis)
	}
	if !strings.Contains(ret.Basis, "it does not mean no hazardous waste was generated") {
		t.Errorf("the basis does not keep the two statements apart: %q", ret.Basis)
	}
	if !strings.Contains(ret.Basis, "NOT a nil return") {
		t.Errorf("the basis does not refuse to be read as a nil return: %q", ret.Basis)
	}
	// And no total prints as a reassuring nought.
	if !ret.Dispatched.Empty() {
		t.Error("an empty period produced a total")
	}
	if ret.Dispatched.Text() != "" {
		t.Errorf("an empty period renders a total of %q", ret.Dispatched.Text())
	}
}

// The other statement: a person declares it, naming themselves and the day.
func TestNilDeclarationIsAPersonsStatement(t *testing.T) {
	r := New()
	declaration, err := r.Declare(NilDeclaration{
		FinancialYear: 2025, By: "A. Rao, occupier", On: MustParseDate("2026-04-10"),
		Statement: "No hazardous waste was generated at Unit 2 in 2025-26: the galvanising line was not run.",
	})
	if err != nil {
		t.Fatal(err)
	}
	if declaration.RecordedAt == "" {
		t.Error("the declaration was not stamped")
	}

	ret := r.AnnualReturn(2025)
	if !ret.Declaration.Declared {
		t.Fatal("the declaration did not take effect")
	}
	if !strings.Contains(ret.Basis, "NIL RETURN BY DECLARATION") {
		t.Errorf("basis = %q", ret.Basis)
	}
	if !strings.Contains(ret.Basis, "A. Rao, occupier") || !strings.Contains(ret.Basis, "2026-04-10") {
		t.Errorf("the basis does not name who declared it and when: %q", ret.Basis)
	}
	if !strings.Contains(ret.Basis, "not something this register worked out") {
		t.Errorf("the basis does not distinguish the declaration from a derivation: %q", ret.Basis)
	}

	// A second declaration for the same year has to be refused until the first
	// is withdrawn, and a withdrawal needs a reason.
	if _, err := r.Declare(NilDeclaration{FinancialYear: 2025, By: "Somebody else", On: MustParseDate("2026-04-11")}); err == nil {
		t.Error("a second declaration was recorded over the first")
	}
	if _, err := r.Declare(NilDeclaration{FinancialYear: 2025, Withdraws: true}); err == nil {
		t.Error("a withdrawal with no reason was accepted")
	}
	if _, err := r.Declare(NilDeclaration{FinancialYear: 2025, Withdraws: true, Reason: "two drums did go out in March; they were never written up"}); err != nil {
		t.Fatal(err)
	}
	after := r.AnnualReturn(2025)
	if after.Declaration.Declared {
		t.Error("the withdrawal did not take the declaration away")
	}
	if len(after.Declaration.History) != 2 {
		t.Errorf("history holds %d entries; both the declaration and its withdrawal must stay", len(after.Declaration.History))
	}
	if !strings.Contains(after.Basis, "NO MANIFEST HAS BEEN RECORDED") {
		t.Errorf("after a withdrawal the basis reads %q", after.Basis)
	}
}

func TestDeclarationRefusedWhenTheRegisterContradictsIt(t *testing.T) {
	r := New()
	mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))

	_, err := r.Declare(NilDeclaration{FinancialYear: 2025, By: "A. Rao", On: MustParseDate("2026-04-10")})
	if err == nil {
		t.Fatal("a nil declaration was accepted for a year with a manifest in it")
	}
	if !strings.Contains(err.Error(), "would contradict") {
		t.Errorf("error = %v", err)
	}

	// A declaration for a year the register has nothing in is fine.
	if _, err := r.Declare(NilDeclaration{FinancialYear: 2024, By: "A. Rao", On: MustParseDate("2025-04-10")}); err != nil {
		t.Errorf("a declaration for an empty year was refused: %v", err)
	}
}

// A hand-edited file could carry both. The return says so loudly rather than
// quietly picking one.
func TestContradictionIsSurfacedLoudly(t *testing.T) {
	r := New()
	r.Declarations = append(r.Declarations, NilDeclaration{
		FinancialYear: 2025, By: "A. Rao", On: MustParseDate("2026-04-10"), RecordedAt: "2026-04-10T00:00:00Z"})
	mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))

	ret := r.AnnualReturn(2025)
	if ret.Contradiction == "" {
		t.Fatal("a register that both holds manifests and declares none said nothing about it")
	}
	if !strings.Contains(ret.Basis, "CONTRADICT") {
		t.Errorf("basis = %q", ret.Basis)
	}
}

func TestDeclarationValidation(t *testing.T) {
	r := New()
	if _, err := r.Declare(NilDeclaration{FinancialYear: 2025, On: MustParseDate("2026-04-10")}); err == nil {
		t.Error("a declaration by nobody was accepted")
	}
	if _, err := r.Declare(NilDeclaration{FinancialYear: 2025, By: "A. Rao"}); err == nil {
		t.Error("a declaration with no date was accepted")
	}
	if _, err := r.Declare(NilDeclaration{FinancialYear: 2025, By: "A. Rao", On: AddDays(Today(), 1)}); err == nil {
		t.Error("a declaration dated in the future was accepted")
	}
	if _, err := r.Declare(NilDeclaration{FinancialYear: 1800, By: "A. Rao", On: MustParseDate("2026-04-10")}); err == nil {
		t.Error("a declaration for an impossible year was accepted")
	}
	if _, err := r.Declare(NilDeclaration{FinancialYear: 2025, By: "A. Rao", On: MustParseDate("2026-04-10"), RecordedAt: "2020-01-01T00:00:00Z"}); err == nil {
		t.Error("a declaration supplied its own recorded-at time and was accepted")
	}
	if _, err := r.Declare(NilDeclaration{FinancialYear: 2025, Withdraws: true, Reason: "x"}); err == nil {
		t.Error("a withdrawal of a declaration that does not exist was accepted")
	}
}

// A correction entered later lands in the period it corrects, not the period it
// was entered in. That is the whole reason the figures are replayed.
func TestCorrectionLandsInThePeriodItCorrects(t *testing.T) {
	r := New()
	original := mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))

	// Entered in the following financial year.
	correction := dispatch("2025-06-14", "M-101", "870.250", Kilograms)
	correction.Supersedes = original.Seq
	correction.Reason = "weighbridge slip re-read"
	mustAppend(t, &r.Ledger, correction)

	corrected := r.AnnualReturn(2025)
	if got := corrected.Dispatched.Of(Kilograms).Decimal(); got != "870.250" {
		t.Errorf("2025-26 reports %s, want the corrected figure", got)
	}
	if corrected.Audit.Corrections != 1 || corrected.Audit.Superseded != 1 {
		t.Errorf("audit = %+v; a return must show its corrections, not hide them", corrected.Audit)
	}
	next := r.AnnualReturn(2026)
	if !next.Dispatched.Empty() {
		t.Errorf("the correction leaked into 2026-27: %s", next.Dispatched.Text())
	}
}

func TestReturnNamesItsDueDateAndParameter(t *testing.T) {
	r := New()
	ret := r.AnnualReturn(2025)

	if !ret.DueKnown {
		t.Fatal("the shipped Form 4 date produced no due date")
	}
	if ret.DueOn.String() != "2026-06-30" {
		t.Errorf("due on = %s, want 2026-06-30", ret.DueOn)
	}
	if !ret.Draft {
		t.Fatal("a return resting on an unconfirmed parameter is not a draft")
	}
	if len(ret.DraftBecause) != 1 || ret.DraftBecause[0].ID != "form4Due" {
		t.Errorf("draftBecause = %+v, want the form4Due parameter", ret.DraftBecause)
	}
	if !strings.Contains(ret.DueNote, "UNCONFIRMED") {
		t.Errorf("the due note does not say the parameter is unconfirmed: %q", ret.DueNote)
	}

	// Confirm it, and the return stops saying DRAFT.
	r.Params.Form4Due.Confirmed = true
	r.Params.Form4Due.By = "A. Rao"
	r.Params.Form4Due.Confirmation.On = MustParseDate("2026-04-01")
	confirmed := r.AnnualReturn(2025)
	if confirmed.Draft {
		t.Error("a confirmed parameter still leaves the return a draft")
	}

	// Clear it, and the return says it does not know rather than printing one.
	r.Params.Form4Due = Deadline{}
	r.Params.Normalise()
	unknown := r.AnnualReturn(2025)
	if unknown.DueKnown {
		t.Error("an unset parameter still produced a due date")
	}
	if !strings.Contains(unknown.DueNote, "has not been set") {
		t.Errorf("due note = %q", unknown.DueNote)
	}
}

// 30 June 2029 is a Saturday. The return names it and does not move it.
func TestDueDateOnAWeekendIsNamedNotMoved(t *testing.T) {
	r := New()
	ret := r.AnnualReturn(2028)
	if ret.DueOn.String() != "2029-06-30" {
		t.Fatalf("due on = %s", ret.DueOn)
	}
	if !ret.DueWeekend {
		t.Fatal("a Saturday due date was not flagged")
	}
	if !strings.Contains(ret.DueNote, "falls on a Saturday") {
		t.Errorf("due note = %q", ret.DueNote)
	}
	if !strings.Contains(ret.DueNote, "does NOT move it") {
		t.Errorf("the tool must not claim to move a statutory date: %q", ret.DueNote)
	}
}

func TestFacilityAndStreamSplit(t *testing.T) {
	r := New()
	mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))
	other := dispatch("2025-08-01", "M-130", "40.000", Litres)
	other.Facility = "Second TSDF, Bidadi"
	other.FacilityAuth = "TSDF/2021/0088"
	other.WasteStream = "Used oil"
	mustAppend(t, &r.Ledger, other)

	ret := r.AnnualReturn(2025)
	if len(ret.Facilities) != 2 {
		t.Fatalf("got %d facility lines", len(ret.Facilities))
	}
	if len(ret.Streams) != 2 {
		t.Fatalf("got %d stream lines", len(ret.Streams))
	}
	for _, line := range ret.Streams {
		if line.Unit == "" {
			t.Errorf("a stream line lost its unit: %+v", line)
		}
	}
	if ret.Dispatched.Of(Kilograms).Decimal() != "900.000" || ret.Dispatched.Of(Litres).Decimal() != "40.000" {
		t.Errorf("totals = %s", ret.Dispatched.Text())
	}
}

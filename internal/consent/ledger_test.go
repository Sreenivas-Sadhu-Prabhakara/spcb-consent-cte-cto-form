package consent

import (
	"encoding/json"
	"strings"
	"testing"
)

// dispatch builds a plausible dispatch line. Dates are in a financial year that
// is already over, because the ledger refuses a movement in the future.
func dispatch(on, manifestNo, qty string, unit Unit) Entry {
	return Entry{
		Kind:            Dispatch,
		MovementOn:      MustParseDate(on),
		ConsignmentRef:  "CONS-2025-07",
		ManifestNo:      manifestNo,
		WasteStream:     "Spent pickling acid from the galvanising line",
		ScheduleRef:     "as entered by the operator from their authorisation schedule",
		Quantity:        mustQty(qty, unit),
		Containers:      4,
		PhysicalForm:    "Liquid",
		Transporter:     "Sri Lakshmi Carriers",
		TransporterAuth: "TR/2024/0199",
		Vehicle:         "KA-05-AB-1234",
		VehicleType:     "Tanker",
		Facility:        "Common TSDF, Dobaspet",
		FacilityAuth:    "TSDF/2019/0042",
		By:              "A. Rao",
	}
}

func mustQty(raw string, unit Unit) Qty {
	q, err := ParseQty(raw, unit)
	if err != nil {
		panic(err)
	}
	return q
}

func mustAppend(t *testing.T, l *Ledger, in Entry) Entry {
	t.Helper()
	out, err := l.Append(in)
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	return out
}

// ─── trap 4: append-only, no back-dating ───

func TestLedgerRefusesSuppliedStamps(t *testing.T) {
	l := &Ledger{}
	backdated := dispatch("2025-06-14", "M-1", "1.250", Kilograms)
	backdated.RecordedAt = "2025-06-14T10:00:00Z"
	if _, err := l.Append(backdated); err == nil {
		t.Error("an entry arrived with its own recorded-at time and was accepted — it could be back-dated")
	}
	withSeq := dispatch("2025-06-14", "M-1", "1.250", Kilograms)
	withSeq.Seq = 7
	if _, err := l.Append(withSeq); err == nil {
		t.Error("an entry supplied its own sequence number and was accepted")
	}
	withHash := dispatch("2025-06-14", "M-1", "1.250", Kilograms)
	withHash.Hash = "deadbeef"
	if _, err := l.Append(withHash); err == nil {
		t.Error("an entry supplied its own hash and was accepted")
	}
	future := dispatch("2025-06-14", "M-1", "1.250", Kilograms)
	future.MovementOn = AddDays(Today(), 1)
	if _, err := l.Append(future); err == nil {
		t.Error("a movement in the future was accepted")
	}
	if len(l.Entries) != 0 {
		t.Fatalf("a rejected entry left %d line(s) behind", len(l.Entries))
	}
}

func TestRecordedAtAndMovementOnAreSeparate(t *testing.T) {
	l := &Ledger{}
	entry := mustAppend(t, l, dispatch("2025-06-14", "M-1", "1.250", Kilograms))
	if entry.RecordedAt == "" {
		t.Fatal("nothing stamped the recording clock")
	}
	if entry.MovementOn.String() != "2025-06-14" {
		t.Fatalf("the asserted movement date moved to %s", entry.MovementOn)
	}
	if !entry.WrittenUpLate() {
		t.Error("a line written up long after the movement should be shown as written up late")
	}
}

// ─── the four scenarios the register has to get right ───

// A consignment split across two trips to the TSDF: one consignment reference,
// two manifest numbers, two quantities, and a total that adds up.
func TestConsignmentSplitAcrossTwoTrips(t *testing.T) {
	r := New()
	first := mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))
	second := mustAppend(t, &r.Ledger, dispatch("2025-06-16", "M-102", "350.500", Kilograms))
	if first.ConsignmentRef != second.ConsignmentRef {
		t.Fatal("the two trips are not under one consignment reference")
	}

	movements := r.Ledger.Movements()
	if len(movements) != 2 {
		t.Fatalf("got %d movements, want one per trip", len(movements))
	}
	ret := r.AnnualReturn(2025)
	if got := ret.Dispatched.Of(Kilograms).Decimal(); got != "1250.500" {
		t.Errorf("the two trips total %s kg, want 1250.500", got)
	}
	if ret.ManifestLines != 2 {
		t.Errorf("the return counts %d manifest lines, want 2", ret.ManifestLines)
	}
	if len(ret.Streams) != 1 {
		t.Fatalf("two trips of one waste stream became %d stream lines", len(ret.Streams))
	}
	if ret.Streams[0].Lines != 2 {
		t.Errorf("the stream line counts %d trips", ret.Streams[0].Lines)
	}
}

// A consignment the facility rejected, returned to the unit: it did not reach
// treatment, and the register says so rather than counting it as sent.
func TestRejectedConsignmentReturned(t *testing.T) {
	r := New()
	sent := mustAppend(t, &r.Ledger, dispatch("2025-07-02", "M-110", "500.000", Kilograms))
	mustAppend(t, &r.Ledger, Entry{
		Kind: Returned, MovementOn: MustParseDate("2025-07-03"), DispatchSeq: sent.Seq,
		Quantity: mustQty("500.000", Kilograms), Reason: "", By: "A. Rao",
		Note: "facility refused the consignment: drum labelling did not match the manifest",
	})

	movement := r.Ledger.Movements()[0]
	if movement.ReturnedQty.Decimal() != "500.000" {
		t.Errorf("returned quantity = %s", movement.ReturnedQty)
	}
	if movement.Outstanding.Thousandths != 0 {
		t.Errorf("a fully-returned consignment still shows %s outstanding", movement.Outstanding)
	}
	if !strings.Contains(movement.Status, "back on the premises") {
		t.Errorf("the status does not say the waste came back: %q", movement.Status)
	}
	ret := r.AnnualReturn(2025)
	if ret.Returned.Of(Kilograms).Decimal() != "500.000" {
		t.Errorf("the return does not carry the rejected quantity: %s", ret.Returned.Text())
	}
	if ret.Acknowledged.Of(Kilograms).Thousandths != 0 {
		t.Error("a rejected consignment was counted as acknowledged")
	}

	// More cannot come back than went out.
	_, err := r.Ledger.Append(Entry{
		Kind: Returned, MovementOn: MustParseDate("2025-07-04"), DispatchSeq: sent.Seq,
		Quantity: mustQty("1.000", Kilograms),
	})
	if err == nil {
		t.Error("more was booked back than ever went out")
	}
}

// A correction after dispatch: a new entry supersedes the original, both stay
// in the file, and the figure changes in the period it corrects.
func TestCorrectionAfterDispatch(t *testing.T) {
	r := New()
	original := mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))

	corrected := dispatch("2025-06-14", "M-101", "870.250", Kilograms)
	corrected.Supersedes = original.Seq
	corrected.Reason = "weighbridge slip re-read: 870.250 kg, not 900.000"
	fixed := mustAppend(t, &r.Ledger, corrected)

	if len(r.Ledger.Entries) != 2 {
		t.Fatalf("the original was not kept: %d entries", len(r.Ledger.Entries))
	}
	if got := r.Ledger.SupersededBy(original.Seq); got != fixed.Seq {
		t.Errorf("entry %d is not marked as superseded by %d (got %d)", original.Seq, fixed.Seq, got)
	}
	effective := r.Ledger.Effective()
	if len(effective) != 1 || effective[0].Seq != fixed.Seq {
		t.Fatalf("the replay did not drop the superseded line: %+v", effective)
	}
	if got := r.AnnualReturn(2025).Dispatched.Of(Kilograms).Decimal(); got != "870.250" {
		t.Errorf("the return reports %s, want the corrected 870.250", got)
	}

	rows := r.Ledger.Rows()
	if !strings.Contains(rows[1].Status, "superseded by entry") {
		t.Errorf("the original row does not say it was superseded: %q", rows[1].Status)
	}
	if !strings.Contains(rows[0].Status, "correction of entry") {
		t.Errorf("the correction row does not say what it corrects: %q", rows[0].Status)
	}

	// A correction needs a reason, cannot be applied twice to the same line,
	// and cannot change the unit.
	noReason := dispatch("2025-06-14", "M-101", "860.000", Kilograms)
	noReason.Supersedes = fixed.Seq
	if _, err := r.Ledger.Append(noReason); err == nil {
		t.Error("a correction with no reason was accepted")
	}
	twice := dispatch("2025-06-14", "M-101", "800.000", Kilograms)
	twice.Supersedes = original.Seq
	twice.Reason = "again"
	if _, err := r.Ledger.Append(twice); err == nil {
		t.Error("an already-superseded line was corrected a second time")
	}
	wrongUnit := dispatch("2025-06-14", "M-101", "870.250", Litres)
	wrongUnit.Supersedes = fixed.Seq
	wrongUnit.Reason = "unit change"
	if _, err := r.Ledger.Append(wrongUnit); err == nil {
		t.Error("a correction changed the unit of a quantity")
	}
}

// The annual-return total has to come out the same every time it is asked for,
// because it is replayed and never stored.
func TestAnnualTotalReproducesByReplayTwice(t *testing.T) {
	r := New()
	first := mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))
	mustAppend(t, &r.Ledger, dispatch("2025-06-16", "M-102", "350.500", Kilograms))
	acid := dispatch("2025-09-01", "M-120", "200.000", Litres)
	acid.WasteStream = "Spent solvent"
	mustAppend(t, &r.Ledger, acid)

	correction := dispatch("2025-06-14", "M-101", "870.250", Kilograms)
	correction.Supersedes = first.Seq
	correction.Reason = "re-weighed"
	mustAppend(t, &r.Ledger, correction)

	one := r.AnnualReturn(2025)
	two := r.AnnualReturn(2025)

	for _, unit := range Units() {
		if one.Dispatched.Of(unit) != two.Dispatched.Of(unit) {
			t.Errorf("replaying twice gave different %s totals: %s then %s", unit, one.Dispatched.Of(unit), two.Dispatched.Of(unit))
		}
	}
	if one.ManifestLines != two.ManifestLines || one.Basis != two.Basis {
		t.Error("two replays disagree about the period")
	}
	if got := one.Dispatched.Of(Kilograms).Decimal(); got != "1220.750" {
		t.Errorf("kilogram total = %s, want 1220.750", got)
	}
	if got := one.Dispatched.Of(Litres).Decimal(); got != "200.000" {
		t.Errorf("litre total = %s, want 200.000", got)
	}
	// Two units, never one number.
	if len(one.Dispatched.Lines()) != 2 {
		t.Errorf("the total collapsed %d unit lines", len(one.Dispatched.Lines()))
	}
}

// ─── trap 5: tamper-evidence, earned ───

func TestChainVerifies(t *testing.T) {
	l := &Ledger{}
	mustAppend(t, l, dispatch("2025-06-14", "M-101", "900.000", Kilograms))
	mustAppend(t, l, dispatch("2025-06-16", "M-102", "350.500", Kilograms))

	result := l.Verify()
	if !result.OK || result.State != ChainOK {
		t.Fatalf("a freshly written register does not verify: %+v", result)
	}
	if l.Entries[0].PrevHash != "" {
		t.Error("the first entry points at something before it")
	}
	if l.Entries[1].PrevHash != l.Entries[0].Hash {
		t.Error("the second entry does not commit to the first")
	}
}

// The proof: mutate a stored entry the way a text editor would, and verify has
// to name the line.
func TestMutatingAStoredEntryBreaksTheChain(t *testing.T) {
	l := &Ledger{}
	mustAppend(t, l, dispatch("2025-06-14", "M-101", "900.000", Kilograms))
	mustAppend(t, l, dispatch("2025-06-16", "M-102", "350.500", Kilograms))
	mustAppend(t, l, dispatch("2025-06-20", "M-103", "120.000", Kilograms))

	raw, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	// Somebody opens the data file and makes the second consignment smaller.
	tampered := strings.Replace(string(raw), `"thousandths":350500`, `"thousandths":35050`, 1)
	if tampered == string(raw) {
		t.Fatal("the test did not actually change anything")
	}
	var reloaded Ledger
	if err := json.Unmarshal([]byte(tampered), &reloaded); err != nil {
		t.Fatal(err)
	}
	if reloaded.Entries[1].Quantity.Thousandths != 35050 {
		t.Fatal("the mutation did not survive the round trip")
	}

	result := reloaded.Verify()
	if result.OK {
		t.Fatal("an altered register verified as sound")
	}
	if result.State != ChainBroken {
		t.Errorf("state = %s, want broken", result.State)
	}
	if result.BreakSeq != 2 {
		t.Errorf("verify blames entry %d; the altered line is entry 2", result.BreakSeq)
	}
	if result.BreakIndex != 1 {
		t.Errorf("break index = %d, want 1", result.BreakIndex)
	}
	if !strings.Contains(result.Detail, "altered after it was written") {
		t.Errorf("the detail does not say what happened: %q", result.Detail)
	}
}

func TestRemovingAnEntryFromTheMiddleBreaksTheChain(t *testing.T) {
	l := &Ledger{}
	mustAppend(t, l, dispatch("2025-06-14", "M-101", "900.000", Kilograms))
	mustAppend(t, l, dispatch("2025-06-16", "M-102", "350.500", Kilograms))
	mustAppend(t, l, dispatch("2025-06-20", "M-103", "120.000", Kilograms))

	gutted := Ledger{Entries: []Entry{l.Entries[0], l.Entries[2]}}
	result := gutted.Verify()
	if result.OK || result.State != ChainBroken {
		t.Fatalf("a register with a line cut out of the middle verified: %+v", result)
	}
	if result.BreakSeq != 3 {
		t.Errorf("verify blames entry %d, want the renumbered line 3", result.BreakSeq)
	}
	if !strings.Contains(result.Detail, "removed, inserted or renumbered") {
		t.Errorf("detail = %q", result.Detail)
	}
}

// Trap 13: an entry carries the canonical form it was written under. A version
// this build does not know cannot be verified BY THIS BUILD — which is not the
// same as broken, and must never be reported as broken.
func TestUnknownCanonicalVersionIsNotBroken(t *testing.T) {
	l := &Ledger{}
	mustAppend(t, l, dispatch("2025-06-14", "M-101", "900.000", Kilograms))
	mustAppend(t, l, dispatch("2025-06-16", "M-102", "350.500", Kilograms))

	future := *l
	future.Entries = append([]Entry{}, l.Entries...)
	future.Entries[1].Version = "omsme-spcb-manifest-entry/9"

	result := future.Verify()
	if result.OK {
		t.Fatal("an entry this build cannot re-hash verified as sound")
	}
	if result.State != ChainUnverifiable {
		t.Fatalf("state = %s, want unverifiable", result.State)
	}
	if result.BreakSeq != 2 {
		t.Errorf("the unverifiable entry is %d, reported %d", 2, result.BreakSeq)
	}
	if !strings.Contains(result.Detail, "cannot be verified by this build") {
		t.Errorf("the detail must say it cannot be verified by this build, not that it is broken: %q", result.Detail)
	}
	if strings.Contains(strings.ToLower(result.Detail), "tamper") && !strings.Contains(result.Detail, "not evidence of tampering") {
		t.Errorf("the detail implies tampering: %q", result.Detail)
	}

	// An entry with no version at all is also unverifiable, not broken.
	missing := Ledger{Entries: append([]Entry{}, l.Entries...)}
	missing.Entries[0].Version = ""
	if got := missing.Verify(); got.State != ChainUnverifiable {
		t.Errorf("an entry with no version tag reports %s", got.State)
	}
}

func TestEmptyRegisterDoesNotReadAsChecked(t *testing.T) {
	l := &Ledger{}
	result := l.Verify()
	if !result.OK {
		t.Fatal("an empty register should not report a break")
	}
	if !strings.Contains(result.Detail, "nothing to verify") {
		t.Errorf("an empty register reads as %q; it must not read as 'checked and sound'", result.Detail)
	}
}

// ─── receipts, voids and the rest of the validation ───

func TestReceiptsMustAnswerADispatch(t *testing.T) {
	r := New()
	sent := mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))

	if _, err := r.Ledger.Append(Entry{Kind: Received, MovementOn: MustParseDate("2025-06-15"), Quantity: mustQty("900.000", Kilograms)}); err == nil {
		t.Error("a receipt with no dispatch was accepted")
	}
	if _, err := r.Ledger.Append(Entry{Kind: Received, MovementOn: MustParseDate("2025-06-15"), DispatchSeq: 99, Quantity: mustQty("1.000", Kilograms)}); err == nil {
		t.Error("a receipt answering a line that does not exist was accepted")
	}
	if _, err := r.Ledger.Append(Entry{Kind: Received, MovementOn: MustParseDate("2025-06-15"), DispatchSeq: sent.Seq, Quantity: mustQty("1.000", Litres)}); err == nil {
		t.Error("a receipt in a different unit from its dispatch was accepted")
	}

	// A part receipt, then the rest.
	mustAppend(t, &r.Ledger, Entry{Kind: Received, MovementOn: MustParseDate("2025-06-15"), DispatchSeq: sent.Seq, Quantity: mustQty("400.000", Kilograms)})
	movement := r.Ledger.Movements()[0]
	if movement.Outstanding.Decimal() != "500.000" {
		t.Errorf("outstanding after a part receipt = %s", movement.Outstanding)
	}
	if !strings.Contains(movement.Status, "part acknowledged") {
		t.Errorf("status = %q", movement.Status)
	}
	mustAppend(t, &r.Ledger, Entry{Kind: Received, MovementOn: MustParseDate("2025-06-18"), DispatchSeq: sent.Seq, Quantity: mustQty("500.000", Kilograms)})
	if got := r.Ledger.Movements()[0].Outstanding.Thousandths; got != 0 {
		t.Errorf("outstanding after the whole consignment was acknowledged = %d", got)
	}
}

func TestVoidWithdrawsWithoutDeleting(t *testing.T) {
	r := New()
	sent := mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))
	void := Entry{Kind: Dispatch, MovementOn: MustParseDate("2025-06-14"), Supersedes: sent.Seq, Void: true,
		Reason: "booked twice — the same lorry was entered by two people", Quantity: mustQty("900.000", Kilograms)}
	written := mustAppend(t, &r.Ledger, void)

	if written.Quantity.Thousandths != 0 {
		t.Error("a void carried a quantity of its own")
	}
	if len(r.Ledger.Entries) != 2 {
		t.Error("the voided line was removed from the file")
	}
	if len(r.Ledger.Effective()) != 0 {
		t.Error("a voided line still counts")
	}
	if got := r.AnnualReturn(2025).ManifestLines; got != 0 {
		t.Errorf("the return still counts %d manifest line(s) after a void", got)
	}
	if _, err := r.Ledger.Append(Entry{Kind: Dispatch, MovementOn: MustParseDate("2025-06-14"), Void: true, Reason: "x"}); err == nil {
		t.Error("a void that names nothing was accepted")
	}
}

func TestDispatchValidation(t *testing.T) {
	l := &Ledger{}
	noFacility := dispatch("2025-06-14", "M-1", "1.000", Kilograms)
	noFacility.Facility = ""
	if _, err := l.Append(noFacility); err == nil {
		t.Error("a dispatch with no facility was accepted")
	}
	noWaste := dispatch("2025-06-14", "M-1", "1.000", Kilograms)
	noWaste.WasteStream = ""
	if _, err := l.Append(noWaste); err == nil {
		t.Error("a dispatch with no waste description was accepted")
	}
	noDate := dispatch("2025-06-14", "M-1", "1.000", Kilograms)
	noDate.MovementOn = Date{}
	if _, err := l.Append(noDate); err == nil {
		t.Error("a dispatch with no movement date was accepted")
	}
	badKind := dispatch("2025-06-14", "M-1", "1.000", Kilograms)
	badKind.Kind = EntryKind("— not selected —")
	if _, err := l.Append(badKind); err == nil {
		t.Error("a select element's own label text was accepted as an entry kind")
	}
}

func TestFinancialYearsAndFacilities(t *testing.T) {
	r := New()
	mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))
	later := dispatch("2026-05-02", "M-201", "10.000", Kilograms)
	later.Facility = "Another TSDF"
	mustAppend(t, &r.Ledger, later)

	years := r.Ledger.FinancialYears()
	if len(years) != 2 || years[0] != 2026 || years[1] != 2025 {
		t.Errorf("financial years = %v, want [2026 2025]", years)
	}
	facilities := r.Ledger.Facilities()
	if len(facilities) != 2 {
		t.Errorf("facilities = %d, want 2", len(facilities))
	}
}

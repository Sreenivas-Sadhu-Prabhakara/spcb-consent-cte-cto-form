package consent

import (
	"fmt"
	"sort"
	"strings"
)

// ─────────────────────────────────────────────────────────────────────────────
// "NO MANIFEST RECORDED" IS NOT "NO WASTE GENERATED"
//
// On an annual return these are completely different statements, and the second
// one is a declaration to a regulator.
//
//   - "no manifest has been recorded for this period" is a fact about THIS
//     FILE. It is what the register knows. It is consistent with a unit that
//     generated nothing, and equally consistent with a unit that generated
//     eleven tonnes and never wrote any of it down.
//   - "no hazardous waste was generated in this period" is a statement about
//     THE UNIT, made by a person, to a State Pollution Control Board, under
//     their signature.
//
// This tool will never turn the first into the second. A period with no
// manifests prints the first sentence, in those words, and the worksheet is not
// a nil return. The second sentence appears only where somebody has made the
// declaration deliberately, naming themselves and the day — and the tool
// refuses to record it for a period whose manifests contradict it.
// ─────────────────────────────────────────────────────────────────────────────

// NilDeclaration is a person's declaration that the unit generated no
// hazardous waste in a financial year.
//
// Declarations are append-only like the ledger: a declaration that turns out to
// be wrong is withdrawn by recording a withdrawal, and both stay in the file.
type NilDeclaration struct {
	FinancialYear int  `json:"financialYear"`
	Withdraws     bool `json:"withdraws"`
	// By is the person making or withdrawing it, in their own words, and On is
	// the day they say they made it. RecordedAt is stamped by the register.
	By         string `json:"by"`
	On         Date   `json:"on"`
	RecordedAt string `json:"recordedAt"`
	// Statement is the declaration in the operator's own words, and Reason the
	// reason for a withdrawal.
	Statement string `json:"statement"`
	Reason    string `json:"reason"`
}

// DeclarationState is how a period's nil declaration stands.
type DeclarationState struct {
	// Declared is true only where a standing declaration says no hazardous
	// waste was generated.
	Declared    bool            `json:"declared"`
	Declaration *NilDeclaration `json:"declaration"`
	// Withdrawn carries a withdrawal that cancelled an earlier declaration.
	Withdrawn *NilDeclaration `json:"withdrawn"`
	// History is every declaration and withdrawal recorded for the period, in
	// the order they were recorded. Nothing is ever removed.
	History []NilDeclaration `json:"history"`
}

// Return is the hazardous-waste annual return for one financial year, derived
// in full by replaying the ledger. Nothing in it is stored.
type Return struct {
	FinancialYear int    `json:"financialYear"`
	Label         string `json:"label"`
	From          Date   `json:"from"`
	To            Date   `json:"to"`

	// DueOn is when the return has to reach the Board, from the Form 4
	// parameter. DueKnown is false when nobody has set that parameter, and the
	// return then says so rather than printing a date.
	DueOn      Date   `json:"dueOn"`
	DueKnown   bool   `json:"dueKnown"`
	DueWeekend bool   `json:"dueWeekend"`
	DueNote    string `json:"dueNote"`

	// Draft is true while any figure on this return came from a parameter
	// nobody has confirmed. A draft return is stamped DRAFT on its face and in
	// every export.
	Draft        bool         `json:"draft"`
	DraftBecause []ParamState `json:"draftBecause"`

	// ManifestLines is how many standing dispatch lines fall in the period.
	ManifestLines int `json:"manifestLines"`
	// Declaration is the operator's nil declaration for the period, if there
	// is one.
	Declaration DeclarationState `json:"declaration"`
	// Basis is the sentence that goes on the face of the return saying what
	// these figures are, in the words of the distinction above.
	Basis string `json:"basis"`
	// Contradiction is set loudly where the register holds manifests for a
	// period that also carries a nil declaration.
	Contradiction string `json:"contradiction"`

	Streams    []StreamLine   `json:"streams"`
	Facilities []FacilityLine `json:"facilities"`

	Dispatched   QtySet `json:"dispatched"`
	Acknowledged QtySet `json:"acknowledged"`
	Returned     QtySet `json:"returned"`
	Outstanding  QtySet `json:"outstanding"`

	Audit ReturnAudit `json:"audit"`
}

// StreamLine is one waste stream over the period, in one unit. A stream
// recorded in both kilograms and litres is two lines, because the two are not
// addable and a return that adds them is wrong.
type StreamLine struct {
	WasteStream  string `json:"wasteStream"`
	ScheduleRef  string `json:"scheduleRef"`
	Unit         Unit   `json:"unit"`
	Dispatched   Qty    `json:"dispatched"`
	Acknowledged Qty    `json:"acknowledged"`
	Returned     Qty    `json:"returned"`
	Outstanding  Qty    `json:"outstanding"`
	Lines        int    `json:"lines"`
	Note         string `json:"note"`
}

// FacilityLine is one facility the waste went to over the period, with the
// authorisation number as it was recorded against the dispatches.
type FacilityLine struct {
	Facility     string `json:"facility"`
	FacilityAuth string `json:"facilityAuth"`
	Consignments int    `json:"consignments"`
	Dispatched   QtySet `json:"dispatched"`
	Acknowledged QtySet `json:"acknowledged"`
	Returned     QtySet `json:"returned"`
}

// ReturnAudit is how the figures came about. A return with corrections in it is
// not a problem; a return that hides them is.
type ReturnAudit struct {
	EntriesReplayed  int    `json:"entriesReplayed"`
	Corrections      int    `json:"corrections"`
	Superseded       int    `json:"superseded"`
	Voided           int    `json:"voided"`
	WrittenUpLate    int    `json:"writtenUpLate"`
	CorrectedEntries []int  `json:"correctedEntries"`
	Chain            string `json:"chain"`
}

// AnnualReturn derives the return for a financial year by replaying every
// entry. It takes no running total from anywhere and keeps none: ask for it
// twice and it is computed twice, from the entries, and comes out the same.
func (r *Register) AnnualReturn(year int) Return {
	from, to := FinancialYearWindow(year)
	out := Return{
		FinancialYear: year,
		Label:         FinancialYearLabel(year),
		From:          from,
		To:            to,
		Declaration:   r.DeclarationFor(year),
	}

	if due, ok := r.Params.Form4Due.DueFor(to); ok {
		out.DueOn, out.DueKnown = due, true
		out.DueWeekend = due.Weekend()
		out.DueNote = fmt.Sprintf("due %s, from the Form 4 due-date parameter (%s). %s",
			due.Long(), r.Params.Form4Due.Text(), confirmedWord(r.Params.Form4Due.Confirmed))
		if out.DueWeekend {
			out.DueNote += fmt.Sprintf(" This due date falls on a %s. This tool does NOT move it: whether your Board accepts a filing on the next working day is its practice, not something this tool can assert.", due.Weekday())
		}
	} else {
		out.DueNote = "the Form 4 due date has not been set, so this tool will not print one. Read it off the current Rules, enter it in Settings and confirm it."
	}
	out.DraftBecause = r.Params.Unconfirmed("form4Due")
	out.Draft = len(out.DraftBecause) > 0

	dispatched, acknowledged, returned, outstanding := NewQtySet(), NewQtySet(), NewQtySet(), NewQtySet()
	type key struct {
		stream string
		unit   Unit
	}
	streams := map[key]*StreamLine{}
	facilities := map[string]*FacilityLine{}
	facilityOrder := []string{}

	// The movement view already pairs each dispatch with its receipts and
	// returns by replay; the return groups those movements by period.
	for _, m := range r.Ledger.Movements() {
		if m.MovementOn.Before(from) || m.MovementOn.After(to) {
			continue
		}
		out.ManifestLines++

		k := key{stream: m.WasteStream, unit: m.Dispatched.Unit}
		line := streams[k]
		if line == nil {
			line = &StreamLine{
				WasteStream: m.WasteStream, ScheduleRef: m.ScheduleRef, Unit: m.Dispatched.Unit,
				Dispatched:   Qty{Unit: m.Dispatched.Unit},
				Acknowledged: Qty{Unit: m.Dispatched.Unit},
				Returned:     Qty{Unit: m.Dispatched.Unit},
				Outstanding:  Qty{Unit: m.Dispatched.Unit},
			}
			streams[k] = line
		}
		line.Lines++
		line.Dispatched.Thousandths += m.Dispatched.Thousandths
		line.Acknowledged.Thousandths += m.Acknowledged.Thousandths
		line.Returned.Thousandths += m.ReturnedQty.Thousandths
		line.Outstanding.Thousandths += m.Outstanding.Thousandths

		dispatched.Add(m.Dispatched)
		acknowledged.Add(m.Acknowledged)
		returned.Add(m.ReturnedQty)
		outstanding.Add(m.Outstanding)

		facility := facilities[m.Facility]
		if facility == nil {
			facility = &FacilityLine{
				Facility: m.Facility, FacilityAuth: m.FacilityAuth,
				Dispatched: *NewQtySet(), Acknowledged: *NewQtySet(), Returned: *NewQtySet(),
			}
			facilities[m.Facility] = facility
			facilityOrder = append(facilityOrder, m.Facility)
		}
		facility.Consignments++
		facility.Dispatched.Add(m.Dispatched)
		facility.Acknowledged.Add(m.Acknowledged)
		facility.Returned.Add(m.ReturnedQty)
	}

	for _, line := range streams {
		if line.Returned.Thousandths > 0 {
			line.Note = fmt.Sprintf("includes %s rejected by the facility and returned to the unit — that quantity did not reach treatment", line.Returned)
		}
		if line.Outstanding.Thousandths < 0 {
			line.Note = "MORE HAS BEEN BOOKED BACK THAN WENT OUT on this stream. Find the lines and correct them before filing anything."
		}
		out.Streams = append(out.Streams, *line)
	}
	sort.Slice(out.Streams, func(i, j int) bool {
		if out.Streams[i].WasteStream == out.Streams[j].WasteStream {
			return out.Streams[i].Unit < out.Streams[j].Unit
		}
		return out.Streams[i].WasteStream < out.Streams[j].WasteStream
	})
	for _, name := range facilityOrder {
		out.Facilities = append(out.Facilities, *facilities[name])
	}

	out.Dispatched, out.Acknowledged, out.Returned, out.Outstanding = *dispatched, *acknowledged, *returned, *outstanding

	// The audit trail of the replay itself.
	superseded := map[int]bool{}
	for _, e := range r.Ledger.Entries {
		if e.Supersedes != 0 {
			superseded[e.Supersedes] = true
		}
	}
	for _, e := range r.Ledger.Entries {
		if e.MovementOn.Before(from) || e.MovementOn.After(to) {
			continue
		}
		switch {
		case e.Void:
			out.Audit.Voided++
		case superseded[e.Seq]:
			out.Audit.Superseded++
		default:
			out.Audit.EntriesReplayed++
		}
		if e.Correction() {
			out.Audit.Corrections++
			out.Audit.CorrectedEntries = append(out.Audit.CorrectedEntries, e.Supersedes)
		}
		if e.WrittenUpLate() {
			out.Audit.WrittenUpLate++
		}
	}
	chain := r.Ledger.Verify()
	out.Audit.Chain = chain.Detail

	out.Basis, out.Contradiction = r.returnBasis(year, out.ManifestLines, out.Declaration)
	return out
}

// returnBasis is the sentence on the face of the return, and it is the whole
// point of this file.
func (r *Register) returnBasis(year, manifestLines int, state DeclarationState) (basis, contradiction string) {
	label := FinancialYearLabel(year)
	switch {
	case manifestLines > 0 && state.Declared:
		return fmt.Sprintf("THESE TWO STATEMENTS CONTRADICT EACH OTHER. The register holds %d manifest line(s) for %s and the file also carries a declaration that no hazardous waste was generated. Nothing can be filed from this until one of them is corrected.", manifestLines, label),
			fmt.Sprintf("the register holds %d manifest line(s) for %s but the file also carries a nil declaration for the same period", manifestLines, label)
	case manifestLines > 0:
		return fmt.Sprintf("Derived by replaying %d standing manifest line(s) recorded in this register for %s. These are the movements this register holds — not, by itself, a statement that they are all the movements there were.", manifestLines, label), ""
	case state.Declared:
		who := strings.TrimSpace(state.Declaration.By)
		if who == "" {
			who = "an unnamed person"
		}
		when := state.Declaration.On
		return fmt.Sprintf("NIL RETURN BY DECLARATION. %s declared on %s that the unit generated no hazardous waste in %s. That declaration is a statement about the unit, made by a person — it is not something this register worked out. The register itself holds no manifest for the period.",
			who, dateOrUnrecorded(when), label), ""
	default:
		return fmt.Sprintf("NO MANIFEST HAS BEEN RECORDED IN THIS REGISTER FOR %s. That is a statement about this file, not about the unit: it does not mean no hazardous waste was generated, and it is NOT a nil return. If the unit genuinely generated none, record the declaration — naming who declares it — and the return will say so in those words.",
			strings.ToUpper(label)), ""
	}
}

func confirmedWord(confirmed bool) string {
	if confirmed {
		return "That parameter has been confirmed by the operator."
	}
	return "THAT PARAMETER IS UNCONFIRMED — it shipped with this build and nobody has checked it against the current Rules, so everything derived from it is a DRAFT."
}

// DeclarationFor is how the nil declaration for a financial year stands,
// replayed from the declarations in the order they were recorded.
func (r *Register) DeclarationFor(year int) DeclarationState {
	out := DeclarationState{}
	for _, d := range r.Declarations {
		if d.FinancialYear != year {
			continue
		}
		out.History = append(out.History, d)
		if d.Withdraws {
			out.Declared, out.Declaration, out.Withdrawn = false, nil, &r.Declarations[len(out.History)-1]
			withdrawal := d
			out.Withdrawn = &withdrawal
			continue
		}
		declaration := d
		out.Declared, out.Declaration, out.Withdrawn = true, &declaration, nil
	}
	return out
}

// Declare records a nil declaration or a withdrawal of one. It is append-only:
// nothing already recorded is touched.
func (r *Register) Declare(in NilDeclaration) (NilDeclaration, error) {
	if in.RecordedAt != "" {
		return NilDeclaration{}, fmt.Errorf("a declaration's recorded-at time is stamped by the register, not supplied")
	}
	if in.FinancialYear < 1900 || in.FinancialYear > 2200 {
		return NilDeclaration{}, fmt.Errorf("%d is not a financial year this tool will record a declaration for", in.FinancialYear)
	}
	in.By = strings.TrimSpace(in.By)
	in.Statement = strings.TrimSpace(in.Statement)
	in.Reason = strings.TrimSpace(in.Reason)

	state := r.DeclarationFor(in.FinancialYear)
	if in.Withdraws {
		if !state.Declared {
			return NilDeclaration{}, fmt.Errorf("there is no standing declaration for %s to withdraw", FinancialYearLabel(in.FinancialYear))
		}
		if in.Reason == "" {
			return NilDeclaration{}, fmt.Errorf("a withdrawal has to say why the declaration is being withdrawn")
		}
	} else {
		if state.Declared {
			return NilDeclaration{}, fmt.Errorf("%s already carries a declaration; withdraw it before recording another", FinancialYearLabel(in.FinancialYear))
		}
		if in.By == "" {
			return NilDeclaration{}, fmt.Errorf("a declaration to a Board is made by a person: record who is making it")
		}
		if in.On.Zero() {
			return NilDeclaration{}, fmt.Errorf("a declaration needs the day it is made on")
		}
		if in.On.After(Today()) {
			return NilDeclaration{}, fmt.Errorf("%s is in the future; a declaration cannot be made before the day it is made", in.On)
		}
		// The register's own entries are checked against the declaration,
		// because a nil return contradicted by the manifests in the same file
		// is the worst thing this tool could help somebody file.
		lines := 0
		from, to := FinancialYearWindow(in.FinancialYear)
		for _, e := range r.Ledger.Effective() {
			if e.Kind == Dispatch && !e.MovementOn.Before(from) && !e.MovementOn.After(to) {
				lines++
			}
		}
		if lines > 0 {
			return NilDeclaration{}, fmt.Errorf("this register holds %d manifest line(s) for %s, so a declaration that no hazardous waste was generated would contradict it", lines, FinancialYearLabel(in.FinancialYear))
		}
	}

	in.RecordedAt = Stamp()
	r.Declarations = append(r.Declarations, in)
	return in, nil
}

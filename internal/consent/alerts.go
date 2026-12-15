package consent

import (
	"fmt"
	"sort"
	"strings"
)

// ─────────────────────────────────────────────────────────────────────────────
// WHAT AN ALERT HAS TO SAY
//
// Every alert and every compliance line in this tool names three things:
//
//  1. the deadline — the actual date, not "soon";
//  2. the parameter it was derived from, and what that parameter is set to;
//  3. whether that parameter has been confirmed by the operator.
//
// An alert derived from an unconfirmed parameter is marked DRAFT and says which
// parameter it is waiting on. An alert that cannot be derived at all — because
// the figure it needs is not set — says exactly that, and never guesses a date
// so the dashboard can look complete.
// ─────────────────────────────────────────────────────────────────────────────

// Severity is how urgent an alert is.
type Severity string

const (
	// SeverityUnknown — the tool cannot work out where this stands. It sorts
	// to the top with the overdue items, because a compliance obligation whose
	// date nobody knows is not a quiet one.
	SeverityUnknown Severity = "unknown"
	// SeverityOverdue — the date has gone by.
	SeverityOverdue Severity = "overdue"
	// SeverityDue — inside one of the operator's reminder tiers.
	SeverityDue Severity = "due"
	// SeverityAhead — in hand.
	SeverityAhead Severity = "ahead"
	// SeverityDone — recorded as filed or granted.
	SeverityDone Severity = "done"
)

func (s Severity) rank() int {
	switch s {
	case SeverityOverdue:
		return 0
	case SeverityUnknown:
		return 1
	case SeverityDue:
		return 2
	case SeverityAhead:
		return 3
	}
	return 4
}

// Alert is one line of the compliance cockpit.
type Alert struct {
	ID       string   `json:"id"`
	Severity Severity `json:"severity"`
	Subject  string   `json:"subject"`
	Headline string   `json:"headline"`
	Detail   string   `json:"detail"`

	// The deadline, named.
	DueOn      Date   `json:"dueOn"`
	DueKnown   bool   `json:"dueKnown"`
	DueWeekend bool   `json:"dueWeekend"`
	DaysLeft   int    `json:"daysLeft"`
	DaysOver   int    `json:"daysOver"`
	DueText    string `json:"dueText"`

	// The parameter the deadline came from, and whether anybody has confirmed
	// it. Empty Parameter means the date came off a document, not a parameter.
	Parameter          string `json:"parameter"`
	ParameterValue     string `json:"parameterValue"`
	ParameterSource    string `json:"parameterSource"`
	ParameterConfirmed bool   `json:"parameterConfirmed"`

	Draft        bool         `json:"draft"`
	DraftBecause []ParamState `json:"draftBecause"`
}

// Filing is a record that a return was filed. It is append-only: a filing
// recorded wrongly is corrected by recording the right one, and both stay.
type Filing struct {
	Form          FormID `json:"form"`
	FinancialYear int    `json:"financialYear"`
	FiledOn       Date   `json:"filedOn"`
	Reference     string `json:"reference"`
	By            string `json:"by"`
	Note          string `json:"note"`
	RecordedAt    string `json:"recordedAt"`
}

// FormID names one of the three returns this tool tracks.
type FormID string

const (
	// FormV is the Environmental Statement.
	FormV FormID = "formV"
	// Form4 is the hazardous-waste annual return.
	Form4 FormID = "form4"
	// Form10 is the manifest. It has no filing date: it travels with the
	// consignment, and this tool never prints a deadline for it.
	Form10 FormID = "form10"
)

// ParseFormID reads a form from a request.
func ParseFormID(raw string) (FormID, error) {
	switch FormID(strings.TrimSpace(raw)) {
	case FormV:
		return FormV, nil
	case Form4:
		return Form4, nil
	case Form10:
		return Form10, nil
	}
	return "", fmt.Errorf("%q is not a form this tool tracks: use formV, form4 or form10", raw)
}

// Title is the form's name as its own face carries it.
func (f FormID) Title() string {
	switch f {
	case FormV:
		return "Form V — Environmental Statement"
	case Form4:
		return "Form 4 — annual return of hazardous and other wastes"
	case Form10:
		return "Form 10 — manifest for hazardous and other waste"
	}
	return string(f)
}

// RecordFiling appends a filing record.
func (r *Register) RecordFiling(in Filing) (Filing, error) {
	if in.RecordedAt != "" {
		return Filing{}, fmt.Errorf("a filing record's recorded-at time is stamped by the register, not supplied")
	}
	form, err := ParseFormID(string(in.Form))
	if err != nil {
		return Filing{}, err
	}
	if form == Form10 {
		return Filing{}, fmt.Errorf("Form 10 is a manifest that travels with the consignment, not a return that is filed on a date; record the movement in the manifest register instead")
	}
	in.Form = form
	if in.FinancialYear < 1900 || in.FinancialYear > 2200 {
		return Filing{}, fmt.Errorf("%d is not a financial year this tool will record a filing for", in.FinancialYear)
	}
	if in.FiledOn.Zero() {
		return Filing{}, fmt.Errorf("a filing record needs the day it was filed on")
	}
	if in.FiledOn.After(Today()) {
		return Filing{}, fmt.Errorf("%s is in the future; a return cannot be recorded as filed before it is filed", in.FiledOn)
	}
	in.Reference = strings.TrimSpace(in.Reference)
	in.By = strings.TrimSpace(in.By)
	in.Note = strings.TrimSpace(in.Note)
	in.RecordedAt = Stamp()
	r.Filings = append(r.Filings, in)
	return in, nil
}

// FiledFor is the latest filing recorded for a form and a financial year.
func (r *Register) FiledFor(form FormID, year int) (Filing, bool) {
	var out Filing
	found := false
	for _, f := range r.Filings {
		if f.Form == form && f.FinancialYear == year {
			out, found = f, true
		}
	}
	return out, found
}

// Returns is the returns calendar: one line per form per financial year the
// register has anything to say about.
func (r *Register) Returns(today Date) []Alert {
	out := []Alert{}
	for _, year := range r.calendarYears(today) {
		out = append(out, r.returnAlert(FormV, year, today))
		out = append(out, r.returnAlert(Form4, year, today))
	}
	return out
}

// calendarYears is the span of financial years worth showing: from the earliest
// year the register knows anything about to the one that has just ended, capped
// so a register with a twenty-year-old consent does not produce a wall.
func (r *Register) calendarYears(today Date) []int {
	latest := FinancialYearOf(today)
	// The return for a financial year is filed after it ends, so the year that
	// has just ended is the one in hand.
	if today.Month >= 4 {
		latest = FinancialYearOf(today) - 1
	} else {
		latest = FinancialYearOf(today)
	}
	earliest := latest
	note := func(d Date) {
		if fy := FinancialYearOf(d); fy != 0 && fy < earliest {
			earliest = fy
		}
	}
	for _, c := range r.Consents {
		note(c.GrantedOn)
		note(c.ValidFrom)
	}
	for _, e := range r.Ledger.Effective() {
		note(e.MovementOn)
	}
	for _, f := range r.Filings {
		if f.FinancialYear < earliest {
			earliest = f.FinancialYear
		}
	}
	if latest-earliest > 5 {
		earliest = latest - 5
	}
	out := []int{}
	for year := latest; year >= earliest; year-- {
		out = append(out, year)
	}
	return out
}

// returnAlert is one line of the returns calendar, with the deadline, the
// parameter behind it, and whether that parameter is confirmed.
func (r *Register) returnAlert(form FormID, year int, today Date) Alert {
	_, periodEnd := FinancialYearWindow(year)
	deadline := r.Params.FormVDue
	paramID := "formVDue"
	if form == Form4 {
		deadline, paramID = r.Params.Form4Due, "form4Due"
	}

	alert := Alert{
		ID:                 fmt.Sprintf("%s.%d", form, year),
		Subject:            fmt.Sprintf("%s · financial year %s", form.Title(), FinancialYearLabel(year)),
		Parameter:          paramID,
		ParameterValue:     deadline.Text(),
		ParameterSource:    deadline.Source,
		ParameterConfirmed: deadline.Confirmed,
		DraftBecause:       r.Params.Unconfirmed(paramID),
	}
	alert.Draft = len(alert.DraftBecause) > 0

	due, known := deadline.DueFor(periodEnd)
	alert.DueOn, alert.DueKnown = due, known
	if known {
		alert.DueWeekend = due.Weekend()
		alert.DueText = fmt.Sprintf("due %s, from the %s parameter set to %s", due.Long(), paramID, deadline.Text())
	} else {
		alert.DueText = fmt.Sprintf("this tool does not know when this return falls due: the %s parameter is not set (%s)", paramID, deadline.Text())
	}

	if filing, filed := r.FiledFor(form, year); filed {
		alert.Severity = SeverityDone
		ref := filing.Reference
		if ref == "" {
			ref = "no acknowledgement reference recorded"
		}
		alert.Headline = fmt.Sprintf("recorded as filed on %s", filing.FiledOn.Long())
		alert.Detail = fmt.Sprintf("%s. Recorded by %s. %s This tool records what somebody typed; it has no way to confirm that a Board received anything.",
			ref, orUnnamed(filing.By), alert.DueText)
		return alert
	}

	switch {
	case !known:
		alert.Severity = SeverityUnknown
		alert.Headline = "due date not known"
		alert.Detail = alert.DueText + ". Nothing is being counted down, because this tool will not invent a statutory date. Set it in Settings from the Rules as they stand and confirm it."
	case today.After(due):
		alert.Severity = SeverityOverdue
		alert.DaysOver = DaysBetween(due, today)
		alert.Headline = fmt.Sprintf("OVERDUE — was due %s, %s ago", due.Long(), days(alert.DaysOver))
		alert.Detail = alert.DueText + ". Not recorded as filed in this register. " + weekendNote(due)
	default:
		alert.DaysLeft = DaysBetween(today, due)
		alert.Severity = SeverityAhead
		alert.Headline = fmt.Sprintf("due %s — %s left", due.Long(), days(alert.DaysLeft))
		for i := len(r.Params.AlertDays) - 1; i >= 0; i-- {
			if alert.DaysLeft <= r.Params.AlertDays[i] {
				alert.Severity = SeverityDue
				alert.Headline = fmt.Sprintf("due %s — %s left, inside your %d-day reminder", due.Long(), days(alert.DaysLeft), r.Params.AlertDays[i])
				break
			}
		}
		alert.Detail = alert.DueText + ". " + weekendNote(due)
	}

	// Form V's own gate: rule 14 applies to a unit that holds a consent or an
	// authorisation. With nothing recorded, the tool says it cannot tell rather
	// than either demanding or excusing a return.
	if form == FormV && len(r.Consents) == 0 {
		alert.Detail += " No consent or authorisation is recorded in this register, so this tool cannot tell whether rule 14 applies to this unit — rule 14 is addressed to a person requiring consent under section 25 of the Water Act, 1974 or section 21 of the Air Act, 1981, or an authorisation under the hazardous-waste rules."
	}
	if form == Form4 {
		ret := r.AnnualReturn(year)
		if ret.ManifestLines == 0 && !ret.Declaration.Declared {
			alert.Detail += " NO MANIFEST IS RECORDED FOR THIS PERIOD, and there is no declaration that no hazardous waste was generated. Those are different statements and this tool will not file the first as the second."
		}
	}
	return alert
}

func weekendNote(due Date) string {
	if !due.Weekend() {
		return ""
	}
	return fmt.Sprintf("This due date falls on a %s. This tool does not move it to the next working day: whether your Board accepts that is its own practice, which this tool has no source for.", due.Weekday())
}

func orUnnamed(by string) string {
	if strings.TrimSpace(by) == "" {
		return "somebody who did not give a name"
	}
	return by
}

// Alerts is the whole cockpit: consents, consent conditions, the returns
// calendar and anything outstanding in the manifest register, worst first.
func (r *Register) Alerts(today Date) []Alert {
	out := []Alert{}

	for _, view := range r.ConsentViews(today) {
		if !view.Live() {
			continue
		}
		standing := view.Standing
		alert := Alert{
			ID:           fmt.Sprintf("consent.%d", view.ID),
			Subject:      view.Describe(),
			Headline:     standing.Headline,
			DueOn:        view.ValidUntil,
			DueKnown:     !view.ValidUntil.Zero(),
			DaysLeft:     standing.DaysLeft,
			DaysOver:     standing.DaysElapsed,
			DueText:      standing.Basis,
			Draft:        standing.Draft,
			DraftBecause: standing.DraftBecause,
		}
		if alert.DueKnown {
			alert.DueWeekend = view.ValidUntil.Weekend()
		}
		switch standing.State {
		case StateUnknown:
			alert.Severity = SeverityUnknown
		case StateLapsed:
			alert.Severity = SeverityOverdue
		case StateExpiring:
			alert.Severity = SeverityDue
		default:
			alert.Severity = SeverityAhead
		}
		detail := []string{standing.Basis}
		if standing.RenewalNote != "" {
			detail = append(detail, standing.RenewalNote)
		}
		if standing.ApplyByKnown {
			alert.Parameter = "renewalLeadDays"
			alert.ParameterValue = fmt.Sprintf("%d days", r.Params.RenewalLeadDays.Value)
			alert.ParameterSource = r.Params.RenewalLeadDays.Source
			alert.ParameterConfirmed = r.Params.RenewalLeadDays.Confirmed
			detail = append(detail, fmt.Sprintf("renewal application due by %s, which is %s before expiry — from the renewalLeadDays parameter. %s",
				standing.ApplyBy.Long(), days(r.Params.RenewalLeadDays.Value), confirmedWord(r.Params.RenewalLeadDays.Confirmed)))
		} else {
			alert.Parameter = "renewalLeadDays"
			alert.ParameterValue = "not set"
			alert.ParameterSource = r.Params.RenewalLeadDays.Source
			detail = append(detail, "this tool is not telling you when to apply for the renewal: the renewalLeadDays parameter is not set, and it will not invent one.")
		}
		detail = append(detail, standing.ConditionsNote)
		alert.Detail = strings.Join(detail, " ")
		out = append(out, alert)

		// A condition that carries its own date is its own deadline.
		for i, condition := range view.Conditions {
			if condition.DueOn.Zero() {
				continue
			}
			text := condition.Text
			if len(text) > 120 {
				text = text[:117] + "…"
			}
			conditionAlert := Alert{
				ID:       fmt.Sprintf("condition.%d.%d", view.ID, i),
				Subject:  fmt.Sprintf("%s · condition %s", view.Describe(), orUnnumbered(condition.Ref)),
				DueOn:    condition.DueOn,
				DueKnown: true,
				DueText:  fmt.Sprintf("date carried by the condition itself, as recorded from the consent order: %s", condition.DueOn.Long()),
				Detail:   text,
			}
			conditionAlert.DueWeekend = condition.DueOn.Weekend()
			if today.After(condition.DueOn) {
				conditionAlert.Severity = SeverityOverdue
				conditionAlert.DaysOver = DaysBetween(condition.DueOn, today)
				conditionAlert.Headline = fmt.Sprintf("condition date passed %s ago (%s)", days(conditionAlert.DaysOver), condition.DueOn.Long())
			} else {
				conditionAlert.DaysLeft = DaysBetween(today, condition.DueOn)
				conditionAlert.Severity = SeverityAhead
				conditionAlert.Headline = fmt.Sprintf("condition due %s — %s left", condition.DueOn.Long(), days(conditionAlert.DaysLeft))
				for _, tier := range r.Params.AlertDays {
					if conditionAlert.DaysLeft <= tier {
						conditionAlert.Severity = SeverityDue
					}
				}
			}
			if condition.Evidence == "" {
				conditionAlert.Detail += " No evidence reference recorded against this condition — which is not the same as no evidence existing."
			} else {
				conditionAlert.Detail += " Evidence: " + condition.Evidence
			}
			out = append(out, conditionAlert)
		}
	}

	out = append(out, r.Returns(today)...)

	// Consignments that left the unit and that no facility has acknowledged.
	// This carries no deadline, because this tool has no sourced figure for how
	// long a facility may take — so it is reported as a fact, not a countdown.
	outstanding := 0
	for _, m := range r.Ledger.Movements() {
		if m.Outstanding.Thousandths > 0 {
			outstanding++
		}
	}
	if outstanding > 0 {
		out = append(out, Alert{
			ID:       "manifests.outstanding",
			Severity: SeverityUnknown,
			Subject:  "Manifest register · consignments with no facility acknowledgement",
			Headline: fmt.Sprintf("%d consignment(s) have left the unit with no acknowledgement recorded back from the facility", outstanding),
			Detail:   "No acknowledgement recorded is not the same as no acknowledgement owed, and it is not the same as the waste being treated. This tool sets no deadline for a facility's signed copy coming back: it has no sourced figure for one. Chase the copy, then record it.",
			DueText:  "no deadline — this tool will not invent one",
		})
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Severity != out[j].Severity {
			return out[i].Severity.rank() < out[j].Severity.rank()
		}
		a, b := out[i].DueOn, out[j].DueOn
		switch {
		case a.Zero() && b.Zero():
			return out[i].ID < out[j].ID
		case a.Zero():
			return false
		case b.Zero():
			return true
		}
		return a.Before(b)
	})
	return out
}

func orUnnumbered(ref string) string {
	if strings.TrimSpace(ref) == "" {
		return "(unnumbered)"
	}
	return ref
}

// Cockpit is the summary at the top of the interface.
type Cockpit struct {
	Today    Date           `json:"today"`
	Counts   map[string]int `json:"counts"`
	Headline string         `json:"headline"`
	Draft    bool           `json:"draft"`
	Blocking []ParamState   `json:"blocking"`
	Chain    ChainResult    `json:"chain"`
	Alerts   []Alert        `json:"alerts"`
}

// Cockpit derives the summary.
func (r *Register) Cockpit(today Date) Cockpit {
	out := Cockpit{Today: today, Counts: map[string]int{}, Alerts: r.Alerts(today), Chain: r.Ledger.Verify()}
	for _, a := range out.Alerts {
		out.Counts[string(a.Severity)]++
	}
	for _, state := range r.Params.ParamStates() {
		if state.Blocking {
			out.Blocking = append(out.Blocking, state)
		}
	}
	out.Draft = len(out.Blocking) > 0

	switch {
	case len(r.Consents) == 0:
		out.Headline = "No consent, authorisation or certificate has been recorded yet. An empty register is not a clean one: it says nothing about this unit."
	case out.Counts[string(SeverityOverdue)] > 0:
		out.Headline = fmt.Sprintf("%d thing(s) are past their date, including consents recorded as lapsed. A lapsed consent is what a closure notice is written about.", out.Counts[string(SeverityOverdue)])
	case out.Counts[string(SeverityUnknown)] > 0:
		out.Headline = fmt.Sprintf("%d thing(s) cannot be worked out from what is recorded — a missing validity date or an unset parameter. Unknown is not clear.", out.Counts[string(SeverityUnknown)])
	case out.Counts[string(SeverityDue)] > 0:
		out.Headline = fmt.Sprintf("%d thing(s) fall due inside your reminder window.", out.Counts[string(SeverityDue)])
	default:
		out.Headline = "Nothing in this register is overdue or inside a reminder window today. That is a statement about what has been recorded here, not about the unit."
	}
	return out
}

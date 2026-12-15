package consent

import (
	"strings"
	"testing"
)

// Trap 10: every alert names its deadline, the parameter behind it, and whether
// that parameter has been confirmed.
func TestEveryAlertNamesItsDeadlineAndParameter(t *testing.T) {
	r := New()
	if _, err := r.AddConsent(consentRow("2026-06-30")); err != nil {
		t.Fatal(err)
	}
	mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))

	today := MustParseDate("2026-05-12")
	for _, alert := range r.Alerts(today) {
		if alert.Subject == "" || alert.Headline == "" {
			t.Errorf("alert %s has nothing to say: %+v", alert.ID, alert)
		}
		if alert.DueText == "" {
			t.Errorf("alert %s does not say where its date came from", alert.ID)
		}
		if alert.DueKnown && alert.DueOn.Zero() {
			t.Errorf("alert %s claims a known due date and has none", alert.ID)
		}
		if !alert.DueKnown && !alert.DueOn.Zero() {
			t.Errorf("alert %s printed a date it says it does not know", alert.ID)
		}
		if alert.Severity == SeverityOverdue && alert.DaysLeft != 0 {
			t.Errorf("overdue alert %s reports %d days left", alert.ID, alert.DaysLeft)
		}
		if alert.Parameter != "" && alert.ParameterSource == "" {
			t.Errorf("alert %s names parameter %q with no source", alert.ID, alert.Parameter)
		}
		if alert.Draft && len(alert.DraftBecause) == 0 {
			t.Errorf("alert %s is a draft and will not say why", alert.ID)
		}
	}
}

func TestReturnsCalendarCoversBothForms(t *testing.T) {
	r := New()
	mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))

	today := MustParseDate("2026-05-12")
	returns := r.Returns(today)
	seen := map[string]bool{}
	for _, alert := range returns {
		seen[alert.ID] = true
		if alert.Parameter == "" {
			t.Errorf("return %s names no parameter", alert.ID)
		}
		if alert.ParameterConfirmed {
			t.Errorf("return %s reports a confirmed parameter in a fresh register", alert.ID)
		}
		if !alert.Draft {
			t.Errorf("return %s rests on an unconfirmed parameter and is not a draft", alert.ID)
		}
	}
	if !seen["formV.2025"] || !seen["form4.2025"] {
		t.Errorf("the calendar for 2025-26 is missing a form: %v", seen)
	}
}

// Form V is due 30 September; in 2028 that is a Saturday. The alert names the
// weekend and does not move the date.
func TestDeadlineOnAWeekendIsNamed(t *testing.T) {
	r := New()
	alerts := r.Returns(MustParseDate("2028-05-01"))
	var formV Alert
	for _, alert := range alerts {
		if alert.ID == "formV.2027" {
			formV = alert
		}
	}
	if formV.ID == "" {
		t.Fatal("no Form V line for 2027-28")
	}
	if formV.DueOn.String() != "2028-09-30" {
		t.Fatalf("due on = %s", formV.DueOn)
	}
	if !formV.DueWeekend {
		t.Fatal("the Saturday was not flagged")
	}
	if !strings.Contains(formV.Detail, "does not move it") {
		t.Errorf("detail = %q", formV.Detail)
	}
}

func TestOverdueReturnCountsDaysOver(t *testing.T) {
	r := New()
	mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))

	// 30 June 2026 was the Form 4 date for 2025-26.
	alerts := r.Returns(MustParseDate("2026-08-01"))
	var form4 Alert
	for _, alert := range alerts {
		if alert.ID == "form4.2025" {
			form4 = alert
		}
	}
	if form4.Severity != SeverityOverdue {
		t.Fatalf("severity = %s, want overdue", form4.Severity)
	}
	if form4.DaysOver != 32 {
		t.Errorf("days over = %d, want 32", form4.DaysOver)
	}
	if !strings.Contains(form4.Headline, "OVERDUE") {
		t.Errorf("headline = %q", form4.Headline)
	}

	// Record the filing, and it stops being overdue — but the record says only
	// what somebody typed.
	if _, err := r.RecordFiling(Filing{Form: Form4, FinancialYear: 2025, FiledOn: MustParseDate("2026-06-28"),
		Reference: "ack/2026/5512", By: "A. Rao"}); err != nil {
		t.Fatal(err)
	}
	for _, alert := range r.Returns(MustParseDate("2026-08-01")) {
		if alert.ID != "form4.2025" {
			continue
		}
		if alert.Severity != SeverityDone {
			t.Errorf("after filing, severity = %s", alert.Severity)
		}
		if !strings.Contains(alert.Detail, "no way to confirm that a Board received anything") {
			t.Errorf("the filing record overclaims: %q", alert.Detail)
		}
	}
}

// A return period with no manifests at all, in the calendar.
func TestCalendarSaysWhenNothingWasRecorded(t *testing.T) {
	r := New()
	if _, err := r.AddConsent(consentRow("2027-03-31")); err != nil {
		t.Fatal(err)
	}
	for _, alert := range r.Returns(MustParseDate("2026-05-12")) {
		if alert.ID != "form4.2025" {
			continue
		}
		if !strings.Contains(alert.Detail, "NO MANIFEST IS RECORDED FOR THIS PERIOD") {
			t.Errorf("detail = %q", alert.Detail)
		}
		if !strings.Contains(alert.Detail, "different statements") {
			t.Errorf("the alert does not keep 'nothing recorded' apart from 'nothing generated': %q", alert.Detail)
		}
	}
}

// Form V's own gate: with no consent recorded the tool says it cannot tell
// whether rule 14 applies, rather than demanding or excusing a return.
func TestFormVGateWithNoConsents(t *testing.T) {
	r := New()
	for _, alert := range r.Returns(MustParseDate("2026-05-12")) {
		if alert.ID != "formV.2025" {
			continue
		}
		if !strings.Contains(alert.Detail, "cannot tell whether rule 14 applies") {
			t.Errorf("detail = %q", alert.Detail)
		}
	}
}

func TestAlertsForConsentConditions(t *testing.T) {
	r := New()
	row := consentRow("2027-03-31")
	row.Conditions = []Condition{
		{Ref: "4(a)", Text: "Install a flow meter on the final effluent outlet", DueOn: MustParseDate("2026-03-31")},
		{Ref: "4(b)", Text: "Submit analysis reports quarterly"},
	}
	if _, err := r.AddConsent(row); err != nil {
		t.Fatal(err)
	}
	alerts := r.Alerts(MustParseDate("2026-05-12"))
	found := false
	for _, alert := range alerts {
		if !strings.HasPrefix(alert.ID, "condition.") {
			continue
		}
		found = true
		if alert.Severity != SeverityOverdue {
			t.Errorf("a condition date that has gone by reads as %s", alert.Severity)
		}
		if !strings.Contains(alert.Detail, "No evidence reference recorded") {
			t.Errorf("detail = %q", alert.Detail)
		}
		if !strings.Contains(alert.Detail, "not the same as no evidence existing") {
			t.Errorf("the alert reads a missing reference as missing evidence: %q", alert.Detail)
		}
	}
	if !found {
		t.Fatal("a condition with its own date produced no alert")
	}
	// The condition with no date of its own does not invent one.
	for _, alert := range alerts {
		if alert.ID == "condition.1.1" {
			t.Error("a condition with no date produced a deadline")
		}
	}
}

func TestOutstandingConsignmentsHaveNoInventedDeadline(t *testing.T) {
	r := New()
	mustAppend(t, &r.Ledger, dispatch("2025-06-14", "M-101", "900.000", Kilograms))

	var outstanding Alert
	for _, alert := range r.Alerts(MustParseDate("2026-05-12")) {
		if alert.ID == "manifests.outstanding" {
			outstanding = alert
		}
	}
	if outstanding.ID == "" {
		t.Fatal("a dispatch with no acknowledgement produced no alert")
	}
	if outstanding.DueKnown || !outstanding.DueOn.Zero() {
		t.Error("the tool invented a deadline for a facility's signed copy")
	}
	if !strings.Contains(outstanding.Detail, "not the same as no acknowledgement owed") {
		t.Errorf("detail = %q", outstanding.Detail)
	}
}

func TestCockpitNeverReadsAsAllClearWhenItIsEmpty(t *testing.T) {
	r := New()
	cockpit := r.Cockpit(MustParseDate("2026-05-12"))
	if !strings.Contains(cockpit.Headline, "An empty register is not a clean one") {
		t.Errorf("headline = %q", cockpit.Headline)
	}
	if !cockpit.Draft {
		t.Error("a register whose parameters nobody confirmed is not flagged as blocking")
	}
	if len(cockpit.Blocking) == 0 {
		t.Error("nothing is listed as blocking in a fresh register")
	}

	// With a lapsed consent the headline is about that.
	if _, err := r.AddConsent(consentRow("2026-03-31")); err != nil {
		t.Fatal(err)
	}
	cockpit = r.Cockpit(MustParseDate("2026-05-12"))
	if !strings.Contains(cockpit.Headline, "past their date") {
		t.Errorf("headline = %q", cockpit.Headline)
	}

	// And with everything in hand it still says what it is a statement about.
	clear := New()
	if _, err := clear.AddConsent(consentRow("2030-03-31")); err != nil {
		t.Fatal(err)
	}
	// The consent was granted in 2024-25, so the calendar covers that year too
	// and both returns have to be recorded as filed for it as well.
	for _, year := range []int{2024, 2025} {
		if _, err := clear.RecordFiling(Filing{Form: FormV, FinancialYear: year, FiledOn: MustParseDate("2026-09-20")}); err != nil {
			t.Fatal(err)
		}
		if _, err := clear.RecordFiling(Filing{Form: Form4, FinancialYear: year, FiledOn: MustParseDate("2026-06-20")}); err != nil {
			t.Fatal(err)
		}
	}
	headline := clear.Cockpit(MustParseDate("2026-10-01")).Headline
	if !strings.Contains(headline, "not about the unit") {
		t.Errorf("a quiet cockpit reads as %q; it must say what it is a statement about", headline)
	}
}

func TestFilingValidation(t *testing.T) {
	r := New()
	if _, err := r.RecordFiling(Filing{Form: Form10, FinancialYear: 2025, FiledOn: MustParseDate("2026-06-20")}); err == nil {
		t.Error("a manifest was recorded as a return that gets filed on a date")
	}
	if _, err := r.RecordFiling(Filing{Form: FormV, FinancialYear: 2025}); err == nil {
		t.Error("a filing with no date was accepted")
	}
	if _, err := r.RecordFiling(Filing{Form: FormV, FinancialYear: 2025, FiledOn: AddDays(Today(), 1)}); err == nil {
		t.Error("a filing dated in the future was accepted")
	}
	if _, err := r.RecordFiling(Filing{Form: FormID("— none —"), FinancialYear: 2025, FiledOn: MustParseDate("2026-06-20")}); err == nil {
		t.Error("a select element's own label text was accepted as a form")
	}
	// The latest record for a year stands, and the earlier one is kept.
	if _, err := r.RecordFiling(Filing{Form: FormV, FinancialYear: 2025, FiledOn: MustParseDate("2026-09-20"), Reference: "first"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RecordFiling(Filing{Form: FormV, FinancialYear: 2025, FiledOn: MustParseDate("2026-09-21"), Reference: "second"}); err != nil {
		t.Fatal(err)
	}
	filing, ok := r.FiledFor(FormV, 2025)
	if !ok || filing.Reference != "second" {
		t.Errorf("latest filing = %+v", filing)
	}
	if len(r.Filings) != 2 {
		t.Error("the earlier filing record was overwritten")
	}
}

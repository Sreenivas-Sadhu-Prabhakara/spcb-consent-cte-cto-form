package consent

import (
	"strings"
	"testing"
)

func consentRow(validUntil string) Consent {
	return Consent{
		Kind: CTO, Acts: []Act{WaterAct, AirAct},
		Number: "PCB/CTO/2024/8841", Authority: "Karnataka State Pollution Control Board",
		Unit: "Unit 2, Peenya", Category: CategoryOrange,
		GrantedOn: MustParseDate("2024-04-02"), ValidFrom: MustParseDate("2024-04-02"),
		ValidUntil: MustParseDate(validUntil), ValidityNote: "clause 2 of the consent order",
		DocumentRef: "green folder, cabinet 3",
	}
}

// A consent that has already expired reads as lapsed, with the days that have
// gone by — never as "0 days left", which is how a lapsed consent gets ignored.
func TestLapsedConsentCountsDaysElapsed(t *testing.T) {
	r := New()
	consent, err := r.AddConsent(consentRow("2026-03-31"))
	if err != nil {
		t.Fatal(err)
	}
	today := MustParseDate("2026-05-12")
	standing := consent.Standing(today, r.Params)

	if standing.State != StateLapsed {
		t.Fatalf("state = %s, want lapsed", standing.State)
	}
	if standing.DaysElapsed != 42 {
		t.Errorf("days elapsed = %d, want 42", standing.DaysElapsed)
	}
	if standing.DaysLeft != 0 {
		t.Errorf("a lapsed consent reports %d days left; it must report none", standing.DaysLeft)
	}
	if !strings.Contains(standing.Headline, "LAPSED") || !strings.Contains(standing.Headline, "42 days ago") {
		t.Errorf("headline = %q, want LAPSED and the days elapsed", standing.Headline)
	}
	if strings.Contains(standing.Headline, "0 days") {
		t.Errorf("headline reads %q — a lapsed consent must never read as 0 days left", standing.Headline)
	}
	if !strings.Contains(standing.Basis, "2026-03-31") || !strings.Contains(standing.Basis, "clause 2 of the consent order") {
		t.Errorf("basis does not name the date and where it was read off: %q", standing.Basis)
	}
}

// A renewal applied for and not granted must not improve the status.
func TestRenewalAppliedDoesNotImproveStatus(t *testing.T) {
	r := New()
	row := consentRow("2026-03-31")
	row.Renewal = Renewal{
		AppliedOn: MustParseDate("2026-01-20"), ApplicationRef: "XGN-2026-0098", Outcome: Applied,
	}
	consent, err := r.AddConsent(row)
	if err != nil {
		t.Fatal(err)
	}
	today := MustParseDate("2026-05-12")
	standing := consent.Standing(today, r.Params)

	if standing.State != StateLapsed {
		t.Fatalf("a pending renewal changed the state to %s", standing.State)
	}
	if standing.DaysElapsed != 42 {
		t.Errorf("a pending renewal changed the days elapsed to %d", standing.DaysElapsed)
	}
	if !strings.Contains(standing.RenewalNote, "An application is not a consent") {
		t.Errorf("renewal note = %q", standing.RenewalNote)
	}
	if !strings.Contains(standing.RenewalNote, "XGN-2026-0098") {
		t.Errorf("the renewal note drops the application reference: %q", standing.RenewalNote)
	}

	// Refused is worse, and says so.
	row.Renewal.Outcome = Refused
	refused := row.Standing(today, r.Params)
	if !strings.Contains(refused.RenewalNote, "REFUSED") {
		t.Errorf("a refused renewal reads as %q", refused.RenewalNote)
	}
	if refused.State != StateLapsed {
		t.Errorf("a refused renewal left the state at %s", refused.State)
	}

	// An application with no date is not a record of anything.
	row.Renewal = Renewal{Outcome: Applied}
	if _, err := r.AddConsent(row); err == nil {
		t.Error("a renewal recorded as applied for with no date was accepted")
	}
}

// A consent with no validity date recorded is never shown as valid.
func TestValidityNotRecordedIsNotValid(t *testing.T) {
	r := New()
	row := consentRow("2026-03-31")
	row.ValidUntil = Date{}
	consent, err := r.AddConsent(row)
	if err != nil {
		t.Fatal(err)
	}
	standing := consent.Standing(MustParseDate("2026-05-12"), r.Params)
	if standing.State != StateUnknown {
		t.Fatalf("state = %s, want unknown", standing.State)
	}
	if standing.DaysLeft != 0 || standing.DaysElapsed != 0 {
		t.Error("a consent with no recorded validity produced a countdown")
	}
	if !strings.Contains(standing.Headline, "validity not recorded") {
		t.Errorf("headline = %q", standing.Headline)
	}
	if standing.Draft {
		t.Error("a consent with no validity should not claim to be a draft of anything")
	}
}

// Trap 11 again: no conditions captured is "conditions not recorded", which is
// a different statement from "no conditions apply".
func TestConditionsNotRecordedIsNotNoConditions(t *testing.T) {
	r := New()
	blank, err := r.AddConsent(consentRow("2027-03-31"))
	if err != nil {
		t.Fatal(err)
	}
	note := blank.Standing(MustParseDate("2026-05-12"), r.Params).ConditionsNote
	if !strings.Contains(note, "CONDITIONS NOT RECORDED") {
		t.Errorf("note = %q", note)
	}
	if strings.Contains(strings.ToLower(note), "no conditions apply") {
		t.Errorf("a blank consent reads as though no conditions applied: %q", note)
	}

	gone := consentRow("2027-03-31")
	gone.ConditionsRecorded = true
	goneThrough, err := r.AddConsent(gone)
	if err != nil {
		t.Fatal(err)
	}
	note = goneThrough.Standing(MustParseDate("2026-05-12"), r.Params).ConditionsNote
	if !strings.Contains(note, "Gone through") {
		t.Errorf("a consent somebody went through reads as %q", note)
	}

	withConditions := consentRow("2027-03-31")
	withConditions.Conditions = []Condition{
		{Ref: "4(a)", Text: "Install a flow meter on the final effluent outlet", DueOn: MustParseDate("2026-09-30"), Evidence: "invoice in the green folder"},
		{Ref: "4(b)", Text: "Submit analysis reports quarterly"},
	}
	captured, err := r.AddConsent(withConditions)
	if err != nil {
		t.Fatal(err)
	}
	if !captured.ConditionsRecorded {
		t.Error("capturing a condition did not mark the order as gone through")
	}
	if got := captured.Standing(MustParseDate("2026-05-12"), r.Params).ConditionsNote; !strings.Contains(got, "2 conditions captured") {
		t.Errorf("note = %q", got)
	}
}

func TestExpiringInsideAReminderTier(t *testing.T) {
	r := New()
	consent, err := r.AddConsent(consentRow("2026-06-30"))
	if err != nil {
		t.Fatal(err)
	}
	standing := consent.Standing(MustParseDate("2026-06-10"), r.Params)
	if standing.State != StateExpiring {
		t.Fatalf("state = %s, want expiring", standing.State)
	}
	if standing.DaysLeft != 20 {
		t.Errorf("days left = %d, want 20", standing.DaysLeft)
	}
	if !strings.Contains(standing.Headline, "30-day reminder") {
		t.Errorf("headline does not name the tier it tripped: %q", standing.Headline)
	}

	ahead := consent.Standing(MustParseDate("2026-01-01"), r.Params)
	if ahead.State != StateValid {
		t.Errorf("state well before expiry = %s", ahead.State)
	}
}

// The apply-by date is the one figure on a standing that comes from a
// parameter, so it is the one thing that makes it a draft.
func TestApplyByNeedsTheParameter(t *testing.T) {
	r := New()
	consent, err := r.AddConsent(consentRow("2026-06-30"))
	if err != nil {
		t.Fatal(err)
	}
	standing := consent.Standing(MustParseDate("2026-01-01"), r.Params)
	if standing.ApplyByKnown {
		t.Error("an apply-by date was produced from a parameter nobody set")
	}
	if !standing.Draft {
		t.Error("a standing resting on an unconfirmed parameter is not marked draft")
	}

	r.Params.RenewalLeadDays = Figure{Value: 120, Confirmation: Confirmation{
		Source: "condition 9 of our own consent order", Confirmed: true, By: "A. Rao", On: MustParseDate("2026-01-01")}}
	standing = consent.Standing(MustParseDate("2026-01-01"), r.Params)
	if !standing.ApplyByKnown || standing.ApplyBy.String() != "2026-03-02" {
		t.Errorf("apply by = %s (known %v), want 2026-03-02", standing.ApplyBy, standing.ApplyByKnown)
	}
	if standing.Draft {
		t.Error("a confirmed parameter still leaves the standing a draft")
	}
}

func TestConsentValidation(t *testing.T) {
	r := New()
	anonymous := consentRow("2027-03-31")
	anonymous.Number, anonymous.Unit = "", ""
	if _, err := r.AddConsent(anonymous); err == nil {
		t.Error("a consent with neither a number nor a unit was accepted")
	}
	backwards := consentRow("2023-03-31")
	backwards.ValidFrom = MustParseDate("2024-04-02")
	if _, err := r.AddConsent(backwards); err == nil {
		t.Error("a consent that expires before it starts was accepted")
	}
	badCategory := consentRow("2027-03-31")
	badCategory.Category = Category("— not recorded —")
	if _, err := r.AddConsent(badCategory); err == nil {
		t.Error("a select element's own label text was accepted as a category")
	}
	blankCategory := consentRow("2027-03-31")
	blankCategory.Category = CategoryNotRecorded
	saved, err := r.AddConsent(blankCategory)
	if err != nil {
		t.Fatalf("a consent whose category nobody recorded was refused: %v", err)
	}
	if saved.Category.Label() != "category not recorded" {
		t.Errorf("a blank category reads as %q", saved.Category.Label())
	}
	badAct := consentRow("2027-03-31")
	badAct.Acts = []Act{Act("everything")}
	if _, err := r.AddConsent(badAct); err == nil {
		t.Error("an unknown statute was accepted")
	}
	emptyCondition := consentRow("2027-03-31")
	emptyCondition.Conditions = []Condition{{Ref: "4(a)"}}
	if _, err := r.AddConsent(emptyCondition); err == nil {
		t.Error("a condition with a number and no text was accepted")
	}
}

func TestConsentViewsSortSoonestFirst(t *testing.T) {
	r := New()
	if _, err := r.AddConsent(consentRow("2028-03-31")); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AddConsent(consentRow("2026-03-31")); err != nil {
		t.Fatal(err)
	}
	undated := consentRow("2027-03-31")
	undated.ValidUntil = Date{}
	if _, err := r.AddConsent(undated); err != nil {
		t.Fatal(err)
	}
	views := r.ConsentViews(MustParseDate("2026-05-12"))
	if len(views) != 3 {
		t.Fatalf("got %d views", len(views))
	}
	if views[0].ValidUntil.String() != "2026-03-31" {
		t.Errorf("first view expires %s", views[0].ValidUntil)
	}
	if !views[2].ValidUntil.Zero() {
		t.Error("the consent with no recorded validity is not last — but it must still be in the list")
	}
}

func TestReplaceAndRemoveConsent(t *testing.T) {
	r := New()
	saved, err := r.AddConsent(consentRow("2027-03-31"))
	if err != nil {
		t.Fatal(err)
	}
	fixed := consentRow("2027-03-31")
	fixed.Number = "PCB/CTO/2024/8842"
	replaced, err := r.ReplaceConsent(saved.ID, fixed)
	if err != nil {
		t.Fatal(err)
	}
	if replaced.Number != "PCB/CTO/2024/8842" || replaced.ID != saved.ID {
		t.Errorf("replace produced %+v", replaced)
	}
	if replaced.RecordedAt != saved.RecordedAt {
		t.Error("correcting a typo rewrote when the row was first recorded")
	}
	if _, err := r.ReplaceConsent(999, fixed); err == nil {
		t.Error("a consent that does not exist was replaced")
	}
	if err := r.RemoveConsent(saved.ID); err != nil {
		t.Fatal(err)
	}
	if len(r.Consents) != 0 {
		t.Error("remove left the row behind")
	}
	if err := r.RemoveConsent(saved.ID); err == nil {
		t.Error("removing a row twice succeeded")
	}
}

func TestHazardousAuthorisationIsFoundForForm10(t *testing.T) {
	r := New()
	if _, found := r.HazardousAuthorisation(); found {
		t.Error("an authorisation was found in an empty register")
	}
	auth := consentRow("2027-03-31")
	auth.Kind = Authorisation
	auth.Acts = []Act{HazardousWasteRules}
	auth.Number = "HWM/AUTH/2024/0031"
	if _, err := r.AddConsent(auth); err != nil {
		t.Fatal(err)
	}
	found, ok := r.HazardousAuthorisation()
	if !ok || found.Number != "HWM/AUTH/2024/0031" {
		t.Errorf("authorisation = %+v, found %v", found, ok)
	}
}

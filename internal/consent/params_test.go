package consent

import (
	"strings"
	"testing"
	"time"
)

// Trap 3: the shipped figures are unconfirmed, and unconfirmed is structurally
// blocking rather than advisory.
func TestShippedParametersAreUnconfirmedAndBlocking(t *testing.T) {
	p := DefaultParams()
	for _, state := range p.ParamStates() {
		if state.Confirmed {
			t.Errorf("parameter %s ships confirmed", state.ID)
		}
		if !state.Blocking {
			t.Errorf("parameter %s ships unconfirmed and does not block", state.ID)
		}
		if state.Source == "" {
			t.Errorf("parameter %s ships with no source note", state.ID)
		}
		if state.Why == "" {
			t.Errorf("parameter %s blocks without saying why", state.ID)
		}
	}
	if len(p.Unconfirmed("formVDue", "form4Due", "renewalLeadDays")) != 3 {
		t.Error("the three statutory parameters are not all reported as unconfirmed")
	}
}

// Nothing this build could not source ships with a value.
func TestUnsourcedFiguresShipEmpty(t *testing.T) {
	p := DefaultParams()
	if p.RenewalLeadDays.Set() {
		t.Error("a renewal lead time was shipped; this build has no source for one")
	}
	if !strings.Contains(p.RenewalLeadDays.Source, "NOT SET BY THIS BUILD") {
		t.Errorf("source = %q", p.RenewalLeadDays.Source)
	}
	if len(p.Categories) != 4 {
		t.Fatalf("got %d categories", len(p.Categories))
	}
	for _, category := range p.Categories {
		if category.Criteria != "" {
			t.Errorf("the %s category shipped with a criterion: %q", category.Name, category.Criteria)
		}
		if !strings.Contains(category.Source, "NOT SET BY THIS BUILD") {
			t.Errorf("the %s category source = %q", category.Name, category.Source)
		}
	}
}

func TestShippedDeadlinesCarryTheirCitation(t *testing.T) {
	p := DefaultParams()
	if p.FormVDue.Day != 30 || p.FormVDue.Month != time.September {
		t.Errorf("Form V ships as %s", p.FormVDue.Text())
	}
	if !strings.Contains(p.FormVDue.Source, "Rule 14 of the Environment (Protection) Rules, 1986") {
		t.Errorf("Form V source = %q", p.FormVDue.Source)
	}
	if p.Form4Due.Day != 30 || p.Form4Due.Month != time.June {
		t.Errorf("Form 4 ships as %s", p.Form4Due.Text())
	}
	if !strings.Contains(p.Form4Due.Source, "rule 6(5)") {
		t.Errorf("Form 4 source does not name the rule the deadline is in: %q", p.Form4Due.Source)
	}
	for _, source := range []string{p.FormVDue.Source, p.Form4Due.Source} {
		if !strings.Contains(source, "NOT SWEPT FOR LATER AMENDMENTS") {
			t.Errorf("a source note does not say what was not checked: %q", source)
		}
	}
}

func TestDeadlineDueForLandsInTheRightYear(t *testing.T) {
	_, marchEnd := FinancialYearWindow(2027)
	cases := []struct {
		deadline Deadline
		want     string
	}{
		// 30 September after a 31 March period end: later in the same calendar
		// year.
		{Deadline{Day: 30, Month: time.September}, "2028-09-30"},
		// 30 June after a 31 March period end: later in the same calendar year.
		{Deadline{Day: 30, Month: time.June}, "2028-06-30"},
		// A January deadline falls in the year after the period ends.
		{Deadline{Day: 15, Month: time.January}, "2029-01-15"},
	}
	for _, c := range cases {
		got, ok := c.deadline.DueFor(marchEnd)
		if !ok {
			t.Fatalf("%s produced no date", c.deadline.Text())
		}
		if got.String() != c.want {
			t.Errorf("%s -> %s, want %s", c.deadline.Text(), got, c.want)
		}
	}

	// An unset deadline produces nothing at all.
	if _, ok := (Deadline{}).DueFor(marchEnd); ok {
		t.Error("an unset deadline produced a date")
	}
	// 31 September is not a date, and the tool does not move it to 1 October.
	if _, ok := (Deadline{Day: 31, Month: time.September}).DueFor(marchEnd); ok {
		t.Error("31 September produced a date")
	}
	if _, ok := (Deadline{Day: 30, Month: time.September}).DueFor(Date{}); ok {
		t.Error("a deadline against an unrecorded period end produced a date")
	}
}

func TestNormaliseRepairsAHandEditedFile(t *testing.T) {
	p := Params{
		FormVDue:  Deadline{Day: 45, Month: time.Month(13)},
		Form4Due:  Deadline{Day: 30, Month: time.June, Confirmation: Confirmation{Confirmed: false, By: "left over", On: MustParseDate("2020-01-01")}},
		AlertDays: []int{0, 30, 30, -5, 90, 9999},
		Categories: []CategoryRule{
			{Name: CategoryRed, Criteria: " smelting "},
			{Name: Category("purple"), Criteria: "nonsense"},
		},
	}
	p.Normalise()

	if p.FormVDue.Set() {
		t.Errorf("an impossible date survived normalise: %s", p.FormVDue.Text())
	}
	if p.Form4Due.By != "" || !p.Form4Due.Confirmation.On.Zero() {
		t.Error("an unconfirmed parameter kept a stale confirmer")
	}
	want := []int{90, 30}
	if len(p.AlertDays) != len(want) {
		t.Fatalf("alert tiers = %v, want %v", p.AlertDays, want)
	}
	for i := range want {
		if p.AlertDays[i] != want[i] {
			t.Errorf("alert tiers = %v, want %v (largest first)", p.AlertDays, want)
		}
	}
	if len(p.Categories) != 4 {
		t.Fatalf("categories = %d, want all four always present", len(p.Categories))
	}
	names := map[Category]string{}
	for _, c := range p.Categories {
		names[c.Name] = c.Criteria
	}
	if names[CategoryRed] != "smelting" {
		t.Errorf("the Red criterion was mangled: %q", names[CategoryRed])
	}
	for _, name := range Categories() {
		if _, ok := names[name]; !ok {
			t.Errorf("the %s category disappeared", name)
		}
	}
	if _, ok := names[Category("purple")]; ok {
		t.Error("an invented category survived normalise")
	}
	if p.Categories[1].Source == "" {
		t.Error("a rebuilt category lost its source note")
	}

	empty := Params{}
	empty.Normalise()
	if len(empty.AlertDays) == 0 {
		t.Error("a file with no reminder tiers was left with none")
	}
}

func TestCategoryNamesButNeverCriteria(t *testing.T) {
	for _, raw := range []string{"red", "RED", " Orange ", "green", "white", ""} {
		if _, err := ParseCategory(raw); err != nil {
			t.Errorf("ParseCategory(%q): %v", raw, err)
		}
	}
	for _, raw := range []string{"— not recorded —", "Red category", "amber"} {
		if _, err := ParseCategory(raw); err == nil {
			t.Errorf("ParseCategory(%q) was accepted", raw)
		}
	}
	if CategoryNotRecorded.Label() != "category not recorded" {
		t.Errorf("a blank category reads as %q", CategoryNotRecorded.Label())
	}
	p := DefaultParams()
	rule, ok := p.CategoryRuleFor(CategoryRed)
	if !ok {
		t.Fatal("the Red category is not in the parameters")
	}
	if rule.Criteria != "" {
		t.Errorf("Red ships with a criterion: %q", rule.Criteria)
	}
	if _, ok := p.CategoryRuleFor(Category("amber")); ok {
		t.Error("a category that does not exist was found")
	}
}

func TestParseHelpersRefuseLabelText(t *testing.T) {
	// Trap 12: a select element that submits its own label text must not get
	// past the server.
	if _, err := ParseKind("— choose —"); err == nil {
		t.Error("label text was accepted as a consent kind")
	}
	if _, err := ParseAct("— none —"); err == nil {
		t.Error("label text was accepted as a statute")
	}
	if _, err := ParseOutcome("— not applied —"); err == nil {
		t.Error("label text was accepted as a renewal outcome")
	}
	if _, err := ParseEntryKind(""); err == nil {
		t.Error("an empty movement kind was accepted")
	}
	if _, err := ParseUnit(""); err == nil {
		t.Error("an empty unit was accepted")
	}
	if outcome, err := ParseOutcome(""); err != nil || outcome != NotApplied {
		t.Error("a blank renewal outcome should mean not applied")
	}
}

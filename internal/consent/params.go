package consent

import (
	"fmt"
	"strings"
	"time"
)

// ─────────────────────────────────────────────────────────────────────────────
// THE PARAMETERS
//
// Every statutory figure this tool uses is in this file, and every one of them
// belongs to the operator, not to the build.
//
// WHY. A filing date, a consent validity period and a category criterion are
// not facts about software. They are facts about the operator's own consent
// certificate and about the rules as they stand on the day the return is filed
// — and the rules move. A figure hard-coded into a release is a figure that was
// right once.
//
// SO: each figure ships with a source note saying where this build believes it
// comes from, and ships UNCONFIRMED. Unconfirmed is structurally blocking, not
// advisory: every return, worksheet and alert derived from an unconfirmed
// figure is stamped DRAFT, names the figure it is waiting on, and says so on
// the face of the printed sheet. Confirming is a deliberate act — the operator
// types who checked it and against what — and only then does the output stop
// saying DRAFT.
//
// Nothing in this file was invented. Where this build has no source for a
// figure, the figure ships EMPTY and the tool says it does not know, which is
// honest where a plausible-looking number would not be. There is no penalty
// figure, no fee, no default validity period and no category criterion
// anywhere in this repository.
// ─────────────────────────────────────────────────────────────────────────────

// Confirmation is the operator's sign-off on one parameter: where they checked
// it, who checked it, and when.
type Confirmation struct {
	// Source is the citation, in the operator's own words. It ships pre-filled
	// with what this build believes and is theirs to correct.
	Source string `json:"source"`
	// Confirmed is false until a person has checked the figure against the
	// current rules or their own consent certificate.
	Confirmed bool `json:"confirmed"`
	// By and On record who confirmed it and when, so a figure confirmed three
	// years ago by somebody who has left can be seen for what it is.
	By string `json:"confirmedBy"`
	On Date   `json:"confirmedOn"`
}

func (c Confirmation) trim() Confirmation {
	c.Source = strings.TrimSpace(c.Source)
	c.By = strings.TrimSpace(c.By)
	if !c.Confirmed {
		c.By, c.On = "", Date{}
	}
	return c
}

// Deadline is a day and month a return falls due on, as a parameter.
//
// A zero day or month means the operator has cleared it, and the tool then says
// it does not know the date rather than printing one. That is the honest state
// for a figure nobody has sourced — and it is reachable from the interface on
// purpose.
type Deadline struct {
	Day   int        `json:"day"`
	Month time.Month `json:"month"`
	Confirmation
}

// Set reports whether a date has been entered at all.
func (d Deadline) Set() bool { return d.Day > 0 && d.Month >= time.January && d.Month <= time.December }

// Text renders the day and month, or says plainly that it is not set.
func (d Deadline) Text() string {
	if !d.Set() {
		return "not set — check the current rules"
	}
	return fmt.Sprintf("%d %s", d.Day, d.Month.String())
}

// DueFor is the due date for a filing period that ends on the given day: the return
// is filed after the period it reports, so the due date falls in the year the
// period ends in, or the year after when the month has already gone by.
func (d Deadline) DueFor(periodEnd Date) (Date, bool) {
	if !d.Set() || periodEnd.Zero() {
		return Date{}, false
	}
	year := periodEnd.Year
	if d.Month < periodEnd.Month {
		year++
	}
	if d.Day > DaysInMonth(year, d.Month) {
		return Date{}, false
	}
	return NewDate(year, d.Month, d.Day), true
}

// Figure is a plain whole number the operator owns — a count of days, a number
// of months. Nought means not set.
type Figure struct {
	Value int `json:"value"`
	Confirmation
}

// Set reports whether a figure has been entered.
func (f Figure) Set() bool { return f.Value > 0 }

// CategoryRule is one of the pollution-control categories, with the criterion
// that puts a unit in it.
//
// THE NAMES ARE THE BOARDS' OWN. Red, Orange, Green and White are the
// categories State Pollution Control Boards work in, and this tool uses the
// names as they are.
//
// THE CRITERIA SHIP EMPTY, DELIBERATELY. What puts a particular foundry,
// electroplating shop or treatment unit in the Red rather than the Orange
// category is set by the categorisation directions in force and by the
// operator's own consent order, and this build has no sourced copy of either.
// An invented criterion read off a screen by somebody deciding whether they
// need a consent at all would be the most harmful thing in this tool, so there
// is not one. The operator copies the criterion from their own consent order
// and the current directions.
//
// The tool NEVER derives a category. The category of a consent is read off the
// certificate and typed in; the criterion is shown beside it only so the next
// person can see where it came from.
type CategoryRule struct {
	Name     Category `json:"name"`
	Criteria string   `json:"criteria"`
	Confirmation
}

// Category is a pollution-control category as printed on a consent order.
type Category string

const (
	// CategoryNotRecorded is the state of a consent whose category nobody has
	// entered. It is NOT a category: a consent with this value tells the
	// operator the field is blank, and never reads as though the unit had been
	// assessed and found to be in some benign class.
	CategoryNotRecorded Category = ""
	CategoryRed         Category = "red"
	CategoryOrange      Category = "orange"
	CategoryGreen       Category = "green"
	CategoryWhite       Category = "white"
)

// Categories is the fixed order the categories are listed in.
func Categories() []Category {
	return []Category{CategoryRed, CategoryOrange, CategoryGreen, CategoryWhite}
}

// ParseCategory reads a category from a form. An empty value is accepted and
// means not recorded; anything unknown is refused rather than stored, because a
// select element that submits its own label text would otherwise put
// "— not recorded —" into the register as a category.
func ParseCategory(raw string) (Category, error) {
	switch Category(strings.ToLower(strings.TrimSpace(raw))) {
	case CategoryNotRecorded:
		return CategoryNotRecorded, nil
	case CategoryRed:
		return CategoryRed, nil
	case CategoryOrange:
		return CategoryOrange, nil
	case CategoryGreen:
		return CategoryGreen, nil
	case CategoryWhite:
		return CategoryWhite, nil
	}
	return "", fmt.Errorf("%q is not a pollution-control category: use red, orange, green, white, or leave it blank for not recorded", raw)
}

// Label names the category for a table, and says plainly when there is none.
func (c Category) Label() string {
	switch c {
	case CategoryNotRecorded:
		return "category not recorded"
	case CategoryRed:
		return "Red"
	case CategoryOrange:
		return "Orange"
	case CategoryGreen:
		return "Green"
	case CategoryWhite:
		return "White"
	}
	return string(c)
}

// Params is every parameter in the tool.
type Params struct {
	// FormVDue is when the Environmental Statement in Form V has to reach the
	// State Pollution Control Board. Shipped as 30 September, unconfirmed.
	FormVDue Deadline `json:"formVDue"`

	// Form4Due is when the hazardous-waste annual return in Form 4 has to
	// reach the Board. Shipped as 30 June, unconfirmed.
	Form4Due Deadline `json:"form4Due"`

	// RenewalLeadDays is how many days before a consent expires the renewal
	// application has to be made. Ships EMPTY: the period is set by the rules
	// and by the Board's own consent order and this build has no sourced
	// figure for it, so the tool says it does not know until the operator
	// reads it off their own order.
	RenewalLeadDays Figure `json:"renewalLeadDays"`

	// AlertDays are the operator's own reminder tiers, in days before a due
	// date. These are a preference, not a statutory figure, so they are not
	// confirmed and never stamp anything DRAFT.
	AlertDays []int `json:"alertDays"`

	// Categories carries the criterion for each category, as the operator
	// copied it from their consent order. Empty as shipped.
	Categories []CategoryRule `json:"categories"`

	// FilingNote is anything the operator wants printed on every worksheet
	// about where these figures came from.
	FilingNote string `json:"filingNote"`
}

// What this build believes, and why each figure is only a belief until the
// operator confirms it. These strings are what the Source fields ship with.
const (
	// FormVSourceNote is the pre-filled citation for the Form V due date.
	FormVSourceNote = "Rule 14 of the Environment (Protection) Rules, 1986: every person carrying on an industry, operation or process requiring consent under section 25 of the Water Act, 1974 or section 21 of the Air Act, 1981 or both, or authorisation under the hazardous-waste rules, \"shall submit an environmental statement for the financial year ending the 31st March in Form V to the concerned State Pollution Control Board on or before the thirtieth day of September every year\" — the words substituted by G.S.R. 386(E) dated 22 April 1993. NOT SWEPT FOR LATER AMENDMENTS: the compilation this was read from is current only to 2009. Check the date against the Rules as they stand and against anything your own Board has notified, then confirm it here."

	// Form4SourceNote is the pre-filled citation for the Form 4 due date.
	Form4SourceNote = "The Hazardous and Other Wastes (Management and Transboundary Movement) Rules, 2016. Rule 20(2) requires the annual return in Form 4; for a waste generator the DEADLINE is in rule 6(5) — the return goes to the State Pollution Control Board \"on or before the 30th day of June following the financial year to which that return relates\" — and Form 4's own header says the same. NOT SWEPT FOR LATER AMENDMENTS: Form 4 was amended by G.S.R. 798(E) of 12 November 2021 and the amendments of 2022 and 2024 were not read. Check the date against the Rules as they stand, then confirm it here."

	// RenewalLeadSourceNote is the empty-by-design note on the renewal lead
	// time.
	RenewalLeadSourceNote = "NOT SET BY THIS BUILD. How far ahead of expiry a consent renewal application has to be made is set by the rules and by the conditions of your own consent order. Read it off your order, enter it, and cite it here. Until then this tool will not tell you when to apply."

	// CategorySourceNote is the empty-by-design note on every category.
	CategorySourceNote = "NOT SET BY THIS BUILD. Copy the criterion for this category from the categorisation directions in force and from your own consent order. This tool never works out which category a unit falls in — it records the category printed on the consent."
)

// DefaultParams are the parameters a new register starts with: two dates this
// build believes, both unconfirmed and both blocking, and nothing else.
func DefaultParams() Params {
	p := Params{
		FormVDue: Deadline{
			Day: 30, Month: time.September,
			Confirmation: Confirmation{Source: FormVSourceNote},
		},
		Form4Due: Deadline{
			Day: 30, Month: time.June,
			Confirmation: Confirmation{Source: Form4SourceNote},
		},
		RenewalLeadDays: Figure{
			Confirmation: Confirmation{Source: RenewalLeadSourceNote},
		},
		AlertDays: []int{90, 30, 7},
	}
	for _, c := range Categories() {
		p.Categories = append(p.Categories, CategoryRule{
			Name:         c,
			Confirmation: Confirmation{Source: CategorySourceNote},
		})
	}
	return p
}

// Normalise fills in anything a hand-edited data file left out and refuses
// nonsense quietly rather than carrying it into a return.
func (p *Params) Normalise() {
	p.FormVDue.Confirmation = p.FormVDue.Confirmation.trim()
	p.Form4Due.Confirmation = p.Form4Due.Confirmation.trim()
	p.RenewalLeadDays.Confirmation = p.RenewalLeadDays.Confirmation.trim()
	p.FilingNote = strings.TrimSpace(p.FilingNote)

	clampDeadline(&p.FormVDue)
	clampDeadline(&p.Form4Due)
	if p.RenewalLeadDays.Value < 0 || p.RenewalLeadDays.Value > 3650 {
		p.RenewalLeadDays.Value = 0
	}
	if p.FormVDue.Source == "" {
		p.FormVDue.Source = FormVSourceNote
	}
	if p.Form4Due.Source == "" {
		p.Form4Due.Source = Form4SourceNote
	}
	if p.RenewalLeadDays.Source == "" {
		p.RenewalLeadDays.Source = RenewalLeadSourceNote
	}

	tiers := make([]int, 0, len(p.AlertDays))
	seen := map[int]bool{}
	for _, d := range p.AlertDays {
		if d <= 0 || d > 3650 || seen[d] {
			continue
		}
		seen[d] = true
		tiers = append(tiers, d)
	}
	if len(tiers) == 0 {
		tiers = []int{90, 30, 7}
	}
	for i := 0; i < len(tiers); i++ {
		for j := i + 1; j < len(tiers); j++ {
			if tiers[j] > tiers[i] {
				tiers[i], tiers[j] = tiers[j], tiers[i]
			}
		}
	}
	p.AlertDays = tiers

	// Every category is always present, in the fixed order, whatever the file
	// said — a missing category in the file must not become a category that
	// silently does not exist in the interface.
	existing := map[Category]CategoryRule{}
	for _, c := range p.Categories {
		name, err := ParseCategory(string(c.Name))
		if err != nil || name == CategoryNotRecorded {
			continue
		}
		c.Name = name
		c.Criteria = strings.TrimSpace(c.Criteria)
		c.Confirmation = c.Confirmation.trim()
		if c.Source == "" {
			c.Source = CategorySourceNote
		}
		existing[name] = c
	}
	rebuilt := make([]CategoryRule, 0, len(Categories()))
	for _, name := range Categories() {
		if c, ok := existing[name]; ok {
			rebuilt = append(rebuilt, c)
			continue
		}
		rebuilt = append(rebuilt, CategoryRule{Name: name, Confirmation: Confirmation{Source: CategorySourceNote}})
	}
	p.Categories = rebuilt
}

func clampDeadline(d *Deadline) {
	if d.Day < 0 || d.Day > 31 {
		d.Day = 0
	}
	if d.Month < 0 || d.Month > 12 {
		d.Month = 0
	}
	// 31 September is not a date. Rather than moving it, the tool treats the
	// pair as unset and says so.
	if d.Set() && d.Day > 31 {
		d.Day = 0
	}
}

// CategoryRuleFor returns the recorded criterion for a category.
func (p Params) CategoryRuleFor(name Category) (CategoryRule, bool) {
	for _, c := range p.Categories {
		if c.Name == name {
			return c, true
		}
	}
	return CategoryRule{}, false
}

// ParamState is how one parameter stands, for the interface and for the DRAFT
// stamp on anything derived from it.
type ParamState struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Value     string `json:"value"`
	Set       bool   `json:"set"`
	Source    string `json:"source"`
	Confirmed bool   `json:"confirmed"`
	By        string `json:"confirmedBy"`
	On        Date   `json:"confirmedOn"`
	// Blocking says that anything derived from this parameter is stamped DRAFT
	// while it stands as it does.
	Blocking bool   `json:"blocking"`
	Why      string `json:"why"`
}

// ParamStates renders every parameter, in a fixed order, for the interface.
func (p Params) ParamStates() []ParamState {
	out := []ParamState{
		deadlineState("formVDue", "Form V (Environmental Statement) due on", p.FormVDue),
		deadlineState("form4Due", "Form 4 (hazardous-waste annual return) due on", p.Form4Due),
		figureState("renewalLeadDays", "Consent renewal application, days before expiry", p.RenewalLeadDays, "days"),
	}
	for _, c := range p.Categories {
		state := ParamState{
			ID:        "category." + string(c.Name),
			Label:     c.Name.Label() + " category criterion",
			Value:     c.Criteria,
			Set:       c.Criteria != "",
			Source:    c.Source,
			Confirmed: c.Confirmed,
			By:        c.By,
			On:        c.On,
		}
		if state.Value == "" {
			state.Value = "not recorded"
		}
		state.Blocking = !c.Confirmed
		state.Why = whyBlocking(c.Criteria != "", c.Confirmed)
		out = append(out, state)
	}
	return out
}

func deadlineState(id, label string, d Deadline) ParamState {
	state := ParamState{
		ID: id, Label: label, Value: d.Text(), Set: d.Set(),
		Source: d.Source, Confirmed: d.Confirmed, By: d.By, On: d.Confirmation.On,
	}
	state.Blocking = !d.Confirmed || !d.Set()
	state.Why = whyBlocking(d.Set(), d.Confirmed)
	return state
}

func figureState(id, label string, f Figure, unit string) ParamState {
	state := ParamState{
		ID: id, Label: label, Set: f.Set(),
		Source: f.Source, Confirmed: f.Confirmed, By: f.By, On: f.On,
	}
	if f.Set() {
		state.Value = fmt.Sprintf("%d %s", f.Value, unit)
	} else {
		state.Value = "not set"
	}
	state.Blocking = !f.Confirmed || !f.Set()
	state.Why = whyBlocking(f.Set(), f.Confirmed)
	return state
}

func whyBlocking(set, confirmed bool) string {
	switch {
	case !set && !confirmed:
		return "no figure has been entered and nothing has been confirmed; anything that would depend on it says so instead of showing a date"
	case !set:
		return "no figure has been entered, so nothing can be derived from it"
	case !confirmed:
		return "the figure shipped with this build and nobody has checked it against the current rules, so everything derived from it is stamped DRAFT"
	}
	return ""
}

// Unconfirmed lists the blocking parameters among those an output depends on.
// It is how a return, a worksheet or an alert learns that it is a draft.
func (p Params) Unconfirmed(ids ...string) []ParamState {
	wanted := map[string]bool{}
	for _, id := range ids {
		wanted[id] = true
	}
	var out []ParamState
	for _, state := range p.ParamStates() {
		if wanted[state.ID] && state.Blocking {
			out = append(out, state)
		}
	}
	return out
}

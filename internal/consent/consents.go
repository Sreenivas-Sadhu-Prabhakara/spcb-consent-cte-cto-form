package consent

import (
	"fmt"
	"sort"
	"strings"
)

// Kind is whether a consent is to establish or to operate.
type Kind string

const (
	// CTE is the Consent to Establish, granted before the unit is built.
	CTE Kind = "cte"
	// CTO is the Consent to Operate, granted before it runs and renewed.
	CTO Kind = "cto"
	// Authorisation is the hazardous-waste authorisation a generator holds
	// under the Hazardous and Other Wastes (Management and Transboundary
	// Movement) Rules, 2016. It is tracked here because it lapses the same way
	// a consent does and the same renewal pack answers for it.
	Authorisation Kind = "authorisation"
)

// ParseKind reads a kind from a form, refusing anything it does not know.
func ParseKind(raw string) (Kind, error) {
	switch Kind(strings.ToLower(strings.TrimSpace(raw))) {
	case CTE:
		return CTE, nil
	case CTO:
		return CTO, nil
	case Authorisation:
		return Authorisation, nil
	}
	return "", fmt.Errorf("%q is not a kind of consent: use cte, cto or authorisation", raw)
}

// Label names the kind for a table.
func (k Kind) Label() string {
	switch k {
	case CTE:
		return "Consent to Establish"
	case CTO:
		return "Consent to Operate"
	case Authorisation:
		return "Hazardous-waste authorisation"
	}
	return string(k)
}

// Act is the statute a consent is granted under. A single consent order
// commonly covers both, and some Boards issue them separately, so this is a
// list on the consent rather than one value.
type Act string

const (
	// WaterAct is the Water (Prevention and Control of Pollution) Act, 1974.
	WaterAct Act = "water"
	// AirAct is the Air (Prevention and Control of Pollution) Act, 1981.
	AirAct Act = "air"
	// HazardousWasteRules is the authorisation under the Hazardous and Other
	// Wastes (Management and Transboundary Movement) Rules, 2016.
	HazardousWasteRules Act = "hw"
)

// Acts is the fixed order acts are listed in.
func Acts() []Act { return []Act{WaterAct, AirAct, HazardousWasteRules} }

// ParseAct reads an act from a form.
func ParseAct(raw string) (Act, error) {
	switch Act(strings.ToLower(strings.TrimSpace(raw))) {
	case WaterAct:
		return WaterAct, nil
	case AirAct:
		return AirAct, nil
	case HazardousWasteRules:
		return HazardousWasteRules, nil
	}
	return "", fmt.Errorf("%q is not a statute this register knows: use water, air or hw", raw)
}

// Label is the statute's real name.
func (a Act) Label() string {
	switch a {
	case WaterAct:
		return "Water (Prevention and Control of Pollution) Act, 1974"
	case AirAct:
		return "Air (Prevention and Control of Pollution) Act, 1981"
	case HazardousWasteRules:
		return "Hazardous and Other Wastes (Management and Transboundary Movement) Rules, 2016"
	}
	return string(a)
}

// Short is the statute's name in a pill.
func (a Act) Short() string {
	switch a {
	case WaterAct:
		return "Water Act 1974"
	case AirAct:
		return "Air Act 1981"
	case HazardousWasteRules:
		return "HOWM Rules 2016"
	}
	return string(a)
}

// Condition is one condition of a consent order, as the operator copied it off
// the order. Nothing here is interpreted: the tool does not know what a
// condition means, only that it exists, what it says and where the evidence of
// complying with it is kept.
type Condition struct {
	Ref      string `json:"ref"`      // the condition's own number on the order
	Text     string `json:"text"`     // the condition, in the order's words or a summary
	DueOn    Date   `json:"dueOn"`    // a date the condition itself carries, if it has one
	Evidence string `json:"evidence"` // where the proof is kept, in the operator's own words
}

// Outcome is where a renewal application has got to.
type Outcome string

const (
	// NotApplied is the state before an application is made.
	NotApplied Outcome = ""
	// Applied means the application has gone in and nothing has come back.
	Applied Outcome = "applied"
	// Granted means a fresh consent has been granted. The fresh consent is
	// entered as its own row; this one keeps its own dates.
	Granted Outcome = "granted"
	// Refused means the Board refused it.
	Refused Outcome = "refused"
)

// ParseOutcome reads a renewal outcome from a form.
func ParseOutcome(raw string) (Outcome, error) {
	switch Outcome(strings.ToLower(strings.TrimSpace(raw))) {
	case NotApplied:
		return NotApplied, nil
	case Applied:
		return Applied, nil
	case Granted:
		return Granted, nil
	case Refused:
		return Refused, nil
	}
	return "", fmt.Errorf("%q is not a renewal outcome: use applied, granted, refused, or leave it blank", raw)
}

// Renewal is the renewal application against a consent.
//
// AN APPLICATION IS NOT A CONSENT. Nothing in this struct can improve the
// status of the consent it hangs off. A renewal applied for and not granted
// leaves a lapsed consent lapsed, and the interface says so in those words.
// Some States provide for a consent to continue while a timely application is
// pending; whether that applies to a particular unit is a question for the
// Board and for the operator's own order, and this tool does not assert it
// either way.
type Renewal struct {
	AppliedOn      Date    `json:"appliedOn"`
	ApplicationRef string  `json:"applicationRef"`
	AcknowledgedOn Date    `json:"acknowledgedOn"`
	Outcome        Outcome `json:"outcome"`
	Note           string  `json:"note"`
}

// Consent is one consent order, authorisation or certificate the unit holds.
//
// Every date and every number on it is read off the paper and typed in. The
// tool validates nothing against any Board, makes no outbound call of any kind,
// and cannot tell whether a consent number is real or current.
type Consent struct {
	ID   int  `json:"id"`
	Kind Kind `json:"kind"`
	// Acts the order is granted under, as printed on it.
	Acts []Act `json:"acts"`
	// Number, Authority and Unit are as printed on the order.
	Number    string `json:"number"`
	Authority string `json:"authority"`
	Unit      string `json:"unit"`
	// Category as printed on the order. Never derived — see CategoryRule.
	Category Category `json:"category"`
	// Capacity is the production capacity the consent is granted for, as
	// printed, in the order's own words and units.
	Capacity string `json:"capacity"`

	GrantedOn  Date `json:"grantedOn"`
	ValidFrom  Date `json:"validFrom"`
	ValidUntil Date `json:"validUntil"`
	// ValidityNote is where the operator read the validity off: "clause 2 of
	// the order", "the covering letter". A validity period is not a fact about
	// software, so the tool keeps the operator's own source for it.
	ValidityNote string `json:"validityNote"`

	// ConditionsRecorded says that somebody has been through the order and
	// captured its conditions.
	//
	// THIS IS NOT len(Conditions) > 0. A consent with no conditions captured is
	// a consent whose CONDITIONS ARE NOT RECORDED, which is a completely
	// different statement from a consent that carries no conditions — and the
	// second statement is one almost no consent order supports. The interface,
	// the renewal pack and every export keep the two apart, and the tool will
	// not print "no conditions apply" unless a person has ticked that they went
	// through the order and found none.
	ConditionsRecorded bool        `json:"conditionsRecorded"`
	Conditions         []Condition `json:"conditions"`

	// DocumentRef is where the certificate itself is kept — a folder, a drawer,
	// a path. No document is ever uploaded to or stored by this tool.
	DocumentRef string `json:"documentRef"`

	Renewal Renewal `json:"renewal"`
	Note    string  `json:"note"`

	// RecordedAt is when the row was written, stamped by the register.
	RecordedAt string `json:"recordedAt"`
}

// State is a consent's standing today, derived from its own dates.
type State string

const (
	// StateUnknown — no valid-until date has been recorded, so the tool cannot
	// say anything about it. It is never shown as valid.
	StateUnknown State = "unknown"
	// StateValid — in force today.
	StateValid State = "valid"
	// StateExpiring — in force today, but inside one of the operator's
	// reminder tiers.
	StateExpiring State = "expiring"
	// StateLapsed — the valid-until date has gone by.
	StateLapsed State = "lapsed"
)

// Standing is the answer to "where does this consent stand today", with
// everything needed to show the working.
type Standing struct {
	ConsentID int    `json:"consentId"`
	State     State  `json:"state"`
	Headline  string `json:"headline"`
	// DaysLeft is set only while the consent is in force. DaysElapsed is set
	// only once it has lapsed. Exactly one of them is meaningful, and a lapsed
	// consent never reads as "0 days left".
	DaysLeft    int `json:"daysLeft"`
	DaysElapsed int `json:"daysElapsed"`
	// Basis names the date this came from and where that date was read off, so
	// the status can be checked against the paper.
	Basis string `json:"basis"`
	// RenewalNote is what the renewal application does to this status, which
	// is nothing.
	RenewalNote string `json:"renewalNote"`
	// ApplyBy is the date the renewal application is due, derived from the
	// renewal lead-time parameter. Known is false when that parameter is unset.
	ApplyBy      Date `json:"applyBy"`
	ApplyByKnown bool `json:"applyByKnown"`
	// Draft is true when anything on this standing came from a parameter nobody
	// has confirmed. DraftBecause names them.
	Draft        bool         `json:"draft"`
	DraftBecause []ParamState `json:"draftBecause"`
	// ConditionsNote keeps "conditions not recorded" apart from "no conditions
	// apply".
	ConditionsNote string `json:"conditionsNote"`
}

// Standing derives where a consent stands on a given day.
func (c Consent) Standing(today Date, p Params) Standing {
	out := Standing{ConsentID: c.ID, ConditionsNote: c.conditionsNote()}

	where := strings.TrimSpace(c.ValidityNote)
	if where == "" {
		where = "the consent order itself"
	}

	switch {
	case c.ValidUntil.Zero():
		out.State = StateUnknown
		out.Headline = "validity not recorded — this tool cannot say whether this consent is in force"
		out.Basis = "no valid-until date has been entered from " + where + ". An unrecorded date is not a long date: until somebody reads it off the order, the tool will not call this consent valid."
	case today.After(c.ValidUntil):
		out.State = StateLapsed
		out.DaysElapsed = DaysBetween(c.ValidUntil, today)
		out.Headline = fmt.Sprintf("LAPSED — expired on %s, %s ago", c.ValidUntil.Long(), days(out.DaysElapsed))
		out.Basis = fmt.Sprintf("valid until %s, read off %s", c.ValidUntil, where)
	default:
		out.DaysLeft = DaysBetween(today, c.ValidUntil)
		out.State = StateValid
		out.Headline = fmt.Sprintf("in force until %s — %s left", c.ValidUntil.Long(), days(out.DaysLeft))
		out.Basis = fmt.Sprintf("valid until %s, read off %s", c.ValidUntil, where)
		// The tiers are held largest first, so this walks them backwards: the
		// message names the TIGHTEST reminder the date has fallen inside, not
		// the loosest, which is the one a person wants to hear about.
		for i := len(p.AlertDays) - 1; i >= 0; i-- {
			if out.DaysLeft <= p.AlertDays[i] {
				out.State = StateExpiring
				out.Headline = fmt.Sprintf("expires on %s — %s left, inside your %d-day reminder", c.ValidUntil.Long(), days(out.DaysLeft), p.AlertDays[i])
				break
			}
		}
	}

	// The renewal application, which changes nothing about the standing above.
	switch c.Renewal.Outcome {
	case Applied:
		ref := strings.TrimSpace(c.Renewal.ApplicationRef)
		if ref == "" {
			ref = "no application reference recorded"
		}
		out.RenewalNote = fmt.Sprintf("renewal applied for on %s (%s) and NOT yet granted. An application is not a consent: this does not extend the date above or improve the status. If your State provides for a pending application to continue a consent, that is a question for your Board and your own order — this tool does not assert it.",
			dateOrUnrecorded(c.Renewal.AppliedOn), ref)
	case Granted:
		out.RenewalNote = "renewal recorded as granted. The fresh consent is a row of its own, with its own dates — this row keeps the dates printed on it."
	case Refused:
		out.RenewalNote = "renewal recorded as REFUSED. Nothing in this tool can treat a refused application as a consent."
	case NotApplied:
		if out.State == StateLapsed || out.State == StateExpiring {
			out.RenewalNote = "no renewal application recorded against this consent."
		}
	}

	// The apply-by date is the one figure here that comes from a parameter
	// rather than from the paper, so it is the one thing that can make this a
	// draft.
	if !c.ValidUntil.Zero() && p.RenewalLeadDays.Set() {
		out.ApplyBy = AddDays(c.ValidUntil, -p.RenewalLeadDays.Value)
		out.ApplyByKnown = true
	}
	if !c.ValidUntil.Zero() {
		out.DraftBecause = p.Unconfirmed("renewalLeadDays")
		out.Draft = len(out.DraftBecause) > 0
	}
	return out
}

// conditionsNote is the sentence that keeps "not recorded" apart from "none".
func (c Consent) conditionsNote() string {
	switch {
	case !c.ConditionsRecorded:
		return "CONDITIONS NOT RECORDED. Nobody has been through this order and captured its conditions. That is not the same as the order carrying no conditions, and this tool will not say it is."
	case len(c.Conditions) == 0:
		return "Gone through, and no conditions were captured from this order. That is a person's assertion about this order, recorded as such."
	case len(c.Conditions) == 1:
		return "1 condition captured from this order."
	default:
		return fmt.Sprintf("%d conditions captured from this order.", len(c.Conditions))
	}
}

// Live reports whether this consent is one the tool should be watching: a
// granted renewal means a fresh row has taken over.
func (c Consent) Live() bool { return c.Renewal.Outcome != Granted }

// Describe is the consent in one line, for an alert or a list.
func (c Consent) Describe() string {
	parts := []string{c.Kind.Label()}
	if n := strings.TrimSpace(c.Number); n != "" {
		parts = append(parts, "no. "+n)
	}
	if u := strings.TrimSpace(c.Unit); u != "" {
		parts = append(parts, "for "+u)
	}
	return strings.Join(parts, " ")
}

// validate checks a consent before it goes into the register. It is deliberately
// permissive about missing detail — a half-entered consent is better than none —
// and strict about anything that could be read as a fact the operator did not
// state.
func (c *Consent) validate() error {
	if _, err := ParseKind(string(c.Kind)); err != nil {
		return err
	}
	category, err := ParseCategory(string(c.Category))
	if err != nil {
		return err
	}
	c.Category = category

	acts := make([]Act, 0, len(c.Acts))
	seen := map[Act]bool{}
	for _, raw := range c.Acts {
		act, err := ParseAct(string(raw))
		if err != nil {
			return err
		}
		if !seen[act] {
			seen[act] = true
			acts = append(acts, act)
		}
	}
	sort.Slice(acts, func(i, j int) bool { return indexOfAct(acts[i]) < indexOfAct(acts[j]) })
	c.Acts = acts

	outcome, err := ParseOutcome(string(c.Renewal.Outcome))
	if err != nil {
		return err
	}
	c.Renewal.Outcome = outcome
	if outcome == Applied && c.Renewal.AppliedOn.Zero() {
		return fmt.Errorf("a renewal recorded as applied for needs the date it was applied on")
	}

	c.Number = strings.TrimSpace(c.Number)
	c.Authority = strings.TrimSpace(c.Authority)
	c.Unit = strings.TrimSpace(c.Unit)
	c.Capacity = strings.TrimSpace(c.Capacity)
	c.ValidityNote = strings.TrimSpace(c.ValidityNote)
	c.DocumentRef = strings.TrimSpace(c.DocumentRef)
	c.Note = strings.TrimSpace(c.Note)
	c.Renewal.ApplicationRef = strings.TrimSpace(c.Renewal.ApplicationRef)
	c.Renewal.Note = strings.TrimSpace(c.Renewal.Note)

	if c.Number == "" && c.Unit == "" {
		return fmt.Errorf("a consent needs at least its number or the unit it covers, so it can be told from the others")
	}
	if !c.ValidFrom.Zero() && !c.ValidUntil.Zero() && c.ValidUntil.Before(c.ValidFrom) {
		return fmt.Errorf("this consent is valid until %s, before it is valid from %s", c.ValidUntil, c.ValidFrom)
	}

	conditions := make([]Condition, 0, len(c.Conditions))
	for _, cond := range c.Conditions {
		cond.Ref = strings.TrimSpace(cond.Ref)
		cond.Text = strings.TrimSpace(cond.Text)
		cond.Evidence = strings.TrimSpace(cond.Evidence)
		if cond.Text == "" && cond.Ref == "" {
			continue
		}
		if cond.Text == "" {
			return fmt.Errorf("condition %s has no text; record what the condition says or leave it out", cond.Ref)
		}
		conditions = append(conditions, cond)
	}
	c.Conditions = conditions
	if len(conditions) > 0 {
		// Capturing a condition is going through the order, so the flag follows.
		c.ConditionsRecorded = true
	}
	return nil
}

func indexOfAct(a Act) int {
	for i, known := range Acts() {
		if known == a {
			return i
		}
	}
	return len(Acts())
}

func days(n int) string {
	if n == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", n)
}

func dateOrUnrecorded(d Date) string {
	if d.Zero() {
		return "a date nobody recorded"
	}
	return d.String()
}

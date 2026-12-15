package consent

import (
	"fmt"
	"sort"
	"strings"
)

// Occupier is the unit keeping this register — "occupier" being the word the
// Hazardous and Other Wastes (Management and Transboundary Movement) Rules,
// 2016 use, and "owner/occupier" the words Form V uses.
//
// Nothing here is validated against anything. This tool makes no outbound
// network call of any kind and has no connection to any Pollution Control
// Board: it cannot confirm that a consent number, an authorisation number or an
// STC code is real or current. The field notes say which item of which form each
// one fills, so filling in Settings once fills the top of every worksheet.
type Occupier struct {
	Name    string `json:"name"`    // Form V A(i), Form 4 item 1, Form 10 item 1
	Address string `json:"address"` // the same items
	Phone   string `json:"phone"`   // Form 4 item 3, Form 10 item 1
	Fax     string `json:"fax"`     // Form 4 item 3
	Email   string `json:"email"`   // Form 4 item 3, Form 10 item 1

	AuthorisedPerson string `json:"authorisedPerson"` // Form 4 item 3
	Designation      string `json:"designation"`      // for the signature block

	IndustryPrimary   string `json:"industryPrimary"`   // Form V A(ii) primary, the STC code
	IndustrySecondary string `json:"industrySecondary"` // Form V A(ii) secondary
	Products          string `json:"products"`          // Form 4 item 4, in the operator's words
	Capacity          string `json:"capacity"`          // Form V A(iii), with its own units as printed
	YearEstablished   string `json:"yearEstablished"`   // Form V A(iv)
	LastStatementOn   Date   `json:"lastStatementOn"`   // Form V A(v)

	Board string `json:"board"` // the State Pollution Control Board the returns go to
	State string `json:"state"`
}

// Register is everything in the data file.
type Register struct {
	Occupier Occupier `json:"occupier"`
	Params   Params   `json:"params"`
	// Consents is the operator's own record of the certificates they hold. It
	// is NOT append-only and does not claim to be: it is a copy of papers that
	// live in a drawer, and a typed consent number has to be correctable. The
	// manifest ledger below is the record that cannot be edited.
	Consents []Consent `json:"consents"`
	// Ledger is the append-only, hash-chained manifest register.
	Ledger Ledger `json:"ledger"`
	// Declarations are nil-return declarations, append-only.
	Declarations []NilDeclaration `json:"declarations"`
	// Filings are records that a return was filed, append-only.
	Filings []Filing `json:"filings"`
	// Documents is the vault: where each paper is kept, never the paper
	// itself. Nothing is ever uploaded to or stored by this tool.
	Documents []Document `json:"documents"`
}

// New starts an empty register with the shipped parameters.
func New() *Register {
	return &Register{
		Params:       DefaultParams(),
		Consents:     []Consent{},
		Declarations: []NilDeclaration{},
		Filings:      []Filing{},
		Documents:    []Document{},
	}
}

// Normalise fills in anything a hand-edited file left out.
func (r *Register) Normalise() {
	r.Params.Normalise()
	if r.Consents == nil {
		r.Consents = []Consent{}
	}
	if r.Declarations == nil {
		r.Declarations = []NilDeclaration{}
	}
	if r.Filings == nil {
		r.Filings = []Filing{}
	}
	if r.Documents == nil {
		r.Documents = []Document{}
	}
	r.Occupier.Name = strings.TrimSpace(r.Occupier.Name)
	r.Occupier.Board = strings.TrimSpace(r.Occupier.Board)
	for i := range r.Consents {
		if r.Consents[i].Acts == nil {
			r.Consents[i].Acts = []Act{}
		}
		if r.Consents[i].Conditions == nil {
			r.Consents[i].Conditions = []Condition{}
		}
	}
}

// AddConsent files a consent and returns it with its id.
func (r *Register) AddConsent(in Consent) (Consent, error) {
	if err := in.validate(); err != nil {
		return Consent{}, err
	}
	in.ID = r.nextConsentID()
	in.RecordedAt = Stamp()
	r.Consents = append(r.Consents, in)
	return in, nil
}

// ReplaceConsent overwrites a consent with a corrected copy.
//
// This is an edit, deliberately: a consent row is the operator's transcription
// of a certificate in their own drawer, and a mistyped number has to be
// fixable. Nothing about this register is claimed to be tamper-evident, and the
// interface and the documentation both say so. The manifest ledger is the
// record with the guarantee, and it has no edit path at all.
func (r *Register) ReplaceConsent(id int, in Consent) (Consent, error) {
	index := -1
	for i, c := range r.Consents {
		if c.ID == id {
			index = i
			break
		}
	}
	if index < 0 {
		return Consent{}, fmt.Errorf("there is no consent %d in this register", id)
	}
	if err := in.validate(); err != nil {
		return Consent{}, err
	}
	in.ID = id
	in.RecordedAt = r.Consents[index].RecordedAt
	r.Consents[index] = in
	return in, nil
}

// RemoveConsent drops a consent row — a duplicate, or one entered against the
// wrong unit.
func (r *Register) RemoveConsent(id int) error {
	for i, c := range r.Consents {
		if c.ID == id {
			r.Consents = append(r.Consents[:i], r.Consents[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("there is no consent %d in this register", id)
}

// FindConsent returns a consent by id.
func (r *Register) FindConsent(id int) (Consent, bool) {
	for _, c := range r.Consents {
		if c.ID == id {
			return c, true
		}
	}
	return Consent{}, false
}

func (r *Register) nextConsentID() int {
	next := 1
	for _, c := range r.Consents {
		if c.ID >= next {
			next = c.ID + 1
		}
	}
	return next
}

// Append adds a line to the manifest ledger.
func (r *Register) Append(in Entry) (Entry, error) { return r.Ledger.Append(in) }

// ConsentView is a consent with its derived standing, which is what the
// interface shows.
type ConsentView struct {
	Consent
	KindLabel     string   `json:"kindLabel"`
	CategoryLabel string   `json:"categoryLabel"`
	ActLabels     []string `json:"actLabels"`
	Standing      Standing `json:"standing"`
}

// ConsentViews renders every consent with its standing, soonest expiry first so
// the one that needs attention is at the top. A consent with no recorded
// validity sorts to the end of the list but is never hidden.
func (r *Register) ConsentViews(today Date) []ConsentView {
	out := make([]ConsentView, 0, len(r.Consents))
	for _, c := range r.Consents {
		view := ConsentView{
			Consent: c, KindLabel: c.Kind.Label(), CategoryLabel: c.Category.Label(),
			ActLabels: []string{}, Standing: c.Standing(today, r.Params),
		}
		for _, a := range c.Acts {
			view.ActLabels = append(view.ActLabels, a.Short())
		}
		out = append(out, view)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].ValidUntil, out[j].ValidUntil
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

// HazardousAuthorisation is the unit's own hazardous-waste authorisation, used
// to fill item 2 of Form 10 — the sender's authorisation number — rather than
// having it typed again on every manifest.
//
// It returns the authorisation with the latest recorded validity, and whether
// one was found at all. A manifest whose sender's authorisation cannot be
// filled in says so on its face; it does not print a blank.
func (r *Register) HazardousAuthorisation() (Consent, bool) {
	var best Consent
	found := false
	for _, c := range r.Consents {
		if c.Kind != Authorisation || !c.Live() {
			continue
		}
		if !found || best.ValidUntil.Before(c.ValidUntil) {
			best, found = c, true
		}
	}
	return best, found
}

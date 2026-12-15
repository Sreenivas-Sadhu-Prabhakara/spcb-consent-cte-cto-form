package consent

import (
	"fmt"
	"sort"
	"strings"
)

// Document is one paper in the vault.
//
// THE VAULT HOLDS REFERENCES, NOT PAPERS. No document is ever uploaded to or
// stored by this tool. Each row says what the paper is and where it is kept —
// a folder, a drawer, a path on the office machine — in the operator's own
// words. That is deliberate: a consent file holds a unit's analysis reports and
// site plans, and the safest place for them is wherever the operator already
// keeps them, not inside a tool's data file.
type Document struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Ref      string `json:"ref"`
	IssuedOn Date   `json:"issuedOn"`
	Note     string `json:"note"`
	// RecordedAt is stamped by the register.
	RecordedAt string `json:"recordedAt"`
}

// AddDocument files a document reference.
func (r *Register) AddDocument(in Document) (Document, error) {
	if in.RecordedAt != "" {
		return Document{}, fmt.Errorf("a document's recorded-at time is stamped by the register, not supplied")
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Ref = strings.TrimSpace(in.Ref)
	in.Note = strings.TrimSpace(in.Note)
	if in.Name == "" {
		return Document{}, fmt.Errorf("a document needs a name, so the next person can tell what it is")
	}
	if in.Ref == "" {
		return Document{}, fmt.Errorf("a document needs to say where it is kept; that reference is the whole of what this vault holds")
	}
	next := 1
	for _, d := range r.Documents {
		if d.ID >= next {
			next = d.ID + 1
		}
	}
	in.ID, in.RecordedAt = next, Stamp()
	r.Documents = append(r.Documents, in)
	return in, nil
}

// RemoveDocument drops a document reference.
func (r *Register) RemoveDocument(id int) error {
	for i, d := range r.Documents {
		if d.ID == id {
			r.Documents = append(r.Documents[:i], r.Documents[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("there is no document %d in this vault", id)
}

// PackItem is one line of a renewal pack.
type PackItem struct {
	Label string `json:"label"`
	// Held is true only where the register holds a reference to the thing. It
	// is never true because something is probably in the file somewhere.
	Held   bool   `json:"held"`
	Where  string `json:"where"`
	Detail string `json:"detail"`
}

// RenewalPack is the checklist for the next renewal of one consent, assembled
// from what the register already holds.
//
// WHAT IT IS NOT. It is not the Board's checklist and it is not an application.
// Every State Pollution Control Board publishes its own list of what a renewal
// application has to carry, and that list governs. This is the operator's own
// file, listed out, so the next renewal starts from what is already recorded
// rather than from an empty desk — and so the gaps are visible before the
// application rather than after it.
type RenewalPack struct {
	ConsentID int        `json:"consentId"`
	Subject   string     `json:"subject"`
	Standing  Standing   `json:"standing"`
	Items     []PackItem `json:"items"`
	Held      int        `json:"held"`
	Missing   int        `json:"missing"`
	Notice    string     `json:"notice"`
}

// PackNotice is the disclosure printed at the head of every renewal pack.
const PackNotice = "This is the operator's own file listed out, not an application and not a Board's checklist. Every State Pollution Control Board publishes its own list of what a renewal application must carry, and that list governs. A line marked not recorded means this register holds no reference to it — it does not mean the paper does not exist."

// RenewalPack assembles the pack for a consent.
func (r *Register) RenewalPack(id int, today Date) (RenewalPack, error) {
	consent, ok := r.FindConsent(id)
	if !ok {
		return RenewalPack{}, fmt.Errorf("there is no consent %d in this register", id)
	}
	out := RenewalPack{
		ConsentID: id,
		Subject:   consent.Describe(),
		Standing:  consent.Standing(today, r.Params),
		Notice:    PackNotice,
	}

	add := func(label, where, detail string) {
		item := PackItem{Label: label, Where: where, Detail: detail, Held: strings.TrimSpace(where) != ""}
		if !item.Held {
			item.Where = "not recorded in this register"
		}
		out.Items = append(out.Items, item)
	}

	add("The consent order being renewed", consent.DocumentRef,
		fmt.Sprintf("%s, %s", consent.Describe(), validityText(consent)))

	if auth, found := r.HazardousAuthorisation(); found {
		add("Hazardous-waste authorisation", auth.DocumentRef,
			fmt.Sprintf("no. %s, %s", orUnnumbered(auth.Number), validityText(auth)))
	} else {
		add("Hazardous-waste authorisation", "",
			"no hazardous-waste authorisation is recorded in this register. If this unit generates hazardous waste, that is a gap; if it does not, record that in the note on this consent so the next person knows it was considered.")
	}

	// The last two returns of each kind, which a renewal application usually
	// asks for.
	for _, form := range []FormID{FormV, Form4} {
		shown := 0
		for _, year := range r.calendarYears(today) {
			filing, filed := r.FiledFor(form, year)
			if !filed {
				continue
			}
			add(fmt.Sprintf("%s · %s", form.Title(), FinancialYearLabel(year)),
				filing.Reference,
				fmt.Sprintf("recorded as filed on %s by %s", filing.FiledOn.Long(), orUnnamed(filing.By)))
			shown++
			if shown == 2 {
				break
			}
		}
		if shown == 0 {
			add(form.Title(), "", "no filing of this return is recorded in this register for any year it covers.")
		}
	}

	switch {
	case !consent.ConditionsRecorded:
		out.Items = append(out.Items, PackItem{
			Label:  "Evidence of compliance with the consent conditions",
			Where:  "CONDITIONS NOT RECORDED",
			Detail: "Nobody has been through this order and captured its conditions, so this pack cannot list the evidence for them. That is not the same as the order carrying no conditions.",
		})
	case len(consent.Conditions) == 0:
		out.Items = append(out.Items, PackItem{
			Label:  "Evidence of compliance with the consent conditions",
			Held:   true,
			Where:  "gone through — no conditions captured",
			Detail: "Somebody recorded that they went through this order and captured no conditions from it. That is a person's assertion about this order.",
		})
	default:
		for _, condition := range consent.Conditions {
			detail := condition.Text
			if !condition.DueOn.Zero() {
				detail += fmt.Sprintf(" (date on the condition: %s)", condition.DueOn)
			}
			add(fmt.Sprintf("Condition %s", orUnnumbered(condition.Ref)), condition.Evidence, detail)
		}
	}

	documents := append([]Document{}, r.Documents...)
	sort.Slice(documents, func(i, j int) bool { return documents[i].Name < documents[j].Name })
	for _, d := range documents {
		add(d.Name, d.Ref, strings.TrimSpace(d.Note+" "+issuedText(d)))
	}

	for _, item := range out.Items {
		if item.Held {
			out.Held++
		} else {
			out.Missing++
		}
	}
	return out, nil
}

func validityText(c Consent) string {
	if c.ValidUntil.Zero() {
		return "validity not recorded"
	}
	return "valid until " + c.ValidUntil.String()
}

func issuedText(d Document) string {
	if d.IssuedOn.Zero() {
		return ""
	}
	return "issued " + d.IssuedOn.String()
}

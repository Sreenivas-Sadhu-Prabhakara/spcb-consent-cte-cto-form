package consent

import (
	"fmt"
	"strconv"
	"strings"
)

// ─────────────────────────────────────────────────────────────────────────────
// THIS FILE IS THE ONLY PLACE ANY FORM LAYOUT LIVES.
//
// Three prescribed forms are rendered here — Form V, Form 4 and Form 10 — and
// nothing anywhere else in this repository knows what is on any of them. If a
// form changes, this file is the change.
//
// WHAT IS SOURCED, AND WHAT IS NOT.
//
// The FIELD LISTS below — the parts, the item numbers, the item wording and the
// order — were read off published government copies of the forms, named against
// each form in the constants that follow. They are not this tool's invention.
//
// The LAYOUT is this tool's own. What the tool prints is a WORKSHEET: the
// prescribed items, in the prescribed order, with the figures filled in from
// the register. It is not a facsimile of the printed form, not a filing, and
// not a substitute for the form the operator's own State Pollution Control
// Board currently issues. Boards ask for more on their own copies, the Rules
// are amended, and a page produced by a tool is not a gazette.
//
// So every sheet carries its own notice, in the same words, in the interface,
// in the README, in the docs and on the printed sheet itself: check it against
// the form your Board currently issues, and transcribe the figures onto that
// form before you file.
// ─────────────────────────────────────────────────────────────────────────────

// The field lists were read from these copies.
const (
	// FormVSource names where Form V's field list was read from.
	FormVSource = "The Environment (Protection) Rules, 1986, Appendix A, Form V (See rule 14), read from the Delhi Pollution Control Committee's compilation of the Rules as amended, cross-checked against the Government of Puducherry's copy of the form and against the rule text as published by the Ministry of Environment, Forest and Climate Change and by FAOLEX. The compilation read from is current to 2009 and was NOT swept for later amendments."

	// Form4Source names where Form 4's field list was read from.
	Form4Source = "The Hazardous and Other Wastes (Management and Transboundary Movement) Rules, 2016 (G.S.R. 395(E), 4 April 2016), Form 4, read from the gazette notification and cross-checked against the Government of Puducherry's forms copy. Form 4 was amended by G.S.R. 798(E) of 12 November 2021, which inserted item 4a and added \"or importers\" to the Part A heading; both changes are applied below from the amending notification, because no consolidated reprint was found. Amendments of 2022 and 2024 were NOT read."

	// Form10Source names where Form 10's field list was read from.
	Form10Source = "The Hazardous and Other Wastes (Management and Transboundary Movement) Rules, 2016 (G.S.R. 395(E), 4 April 2016), Form 10 (See rule 19(1)), sixteen numbered items, read from the gazette notification and cross-checked against the Government of Puducherry's forms copy. Amendments of 2022 and 2024 were NOT read."
)

// WorkingLayoutNotice is the disclosure printed verbatim wherever a sheet
// appears — the interface, the CSV exports, the README and the docs.
const WorkingLayoutNotice = "WORKSHEET, NOT A FILING AND NOT A FACSIMILE. The items and their numbering follow the field list of the prescribed form as published; the page layout is this tool's own working layout. Check it against the form your own State Pollution Control Board currently issues — a Board may ask for more on its own copy and the Rules are amended — and transcribe the figures onto that form before you file."

// Form10UnitNotice is the disclosure every Form 10 worksheet carries about the
// unit of quantity, which is the one place this register and the prescribed
// form do not line up.
const Form10UnitNotice = "UNIT: item 11 of Form 10 asks for the total quantity in cubic metres or metric tonnes. This register keeps kilograms or litres, because that is what a weighbridge slip and a drum gauge give, and it will NOT convert for you: converting a weight to a volume needs a density nobody has recorded here. Convert item 11 yourself, from the figure below, before you file."

// Citation is how each form cites itself on its own face.
func (f FormID) Citation() string {
	switch f {
	case FormV:
		return "FORM V (See Rule 14) — Environmental Statement for the financial year ending the 31st March"
	case Form4:
		return "FORM 4 [See rules 6(5), 13(8), 16(6) and 20 (2)] — FORM FOR FILING ANNUAL RETURNS [To be submitted to State Pollution Control Board by 30th day of June of every year for the preceding period April to March]"
	case Form10:
		return "FORM 10 [See rule 19 (1)] — MANIFEST FOR HAZARDOUS AND OTHER WASTE"
	}
	return string(f)
}

// FieldListSource is where this build read the form's field list.
func (f FormID) FieldListSource() string {
	switch f {
	case FormV:
		return FormVSource
	case Form4:
		return Form4Source
	case Form10:
		return Form10Source
	}
	return ""
}

// Origin says where a line on a sheet came from, so a reader can tell a figure
// the register derived from a figure somebody typed.
type Origin string

const (
	// FromRegister — derived by replaying the manifest register.
	FromRegister Origin = "register"
	// FromConsents — taken from the consent register.
	FromConsents Origin = "consents"
	// FromOccupier — typed into Settings by the operator.
	FromOccupier Origin = "occupier"
	// NotHeld — this register does not hold it, and the operator answers it on
	// the prescribed form itself. Said plainly rather than left blank.
	NotHeld Origin = "not-held"
	// NotApplicable — the item is for somebody else: a treatment facility
	// operator, a recycler or an importer, not the waste generator this tool
	// is built for.
	NotApplicable Origin = "not-applicable"
)

// FormItem is one line of a worksheet.
type FormItem struct {
	Number string `json:"number"`
	Label  string `json:"label"`
	Value  string `json:"value"`
	Note   string `json:"note"`
	Origin Origin `json:"origin"`
	// Missing is set where something is needed and has not been supplied, so
	// the gap is visible on the sheet rather than printing an empty line
	// somebody files.
	Missing bool `json:"missing"`
}

// FormSection is one part or numbered item of a form, with its lines.
type FormSection struct {
	Number string `json:"number"`
	Title  string `json:"title"`
	// Prose is set on the parts of Form V that are published as an instruction
	// rather than as a field list — F, G, H and I. Rendering them as a field
	// list would be inventing structure the form does not have.
	Prose string     `json:"prose"`
	Items []FormItem `json:"items"`
}

// Sheet is a rendered worksheet.
type Sheet struct {
	Form     FormID `json:"form"`
	Title    string `json:"title"`
	Citation string `json:"citation"`
	Period   string `json:"period"`
	// Draft is true while any figure on the sheet came from a parameter nobody
	// has confirmed, and the sheet is stamped DRAFT on its face.
	Draft        bool          `json:"draft"`
	DraftBecause []ParamState  `json:"draftBecause"`
	Notice       string        `json:"notice"`
	FieldSource  string        `json:"fieldSource"`
	UnitNotice   string        `json:"unitNotice"`
	Sections     []FormSection `json:"sections"`
	// Basis is the sentence about what the figures on this sheet are — on a
	// Form 4 it is the "no manifest recorded" / "nil by declaration"
	// distinction, printed on the face of the sheet.
	Basis         string `json:"basis"`
	Contradiction string `json:"contradiction"`
}

// item helpers, shared by all three sheets.
func supplied(number, label, value, note string) FormItem {
	out := FormItem{Number: number, Label: label, Value: strings.TrimSpace(value), Note: note, Origin: FromOccupier}
	if out.Value == "" {
		out.Missing, out.Value = true, "— not supplied —"
	}
	return out
}

func derived(number, label, value, note string) FormItem {
	return FormItem{Number: number, Label: label, Value: value, Note: note, Origin: FromRegister}
}

func fromConsents(number, label, value, note string) FormItem {
	out := FormItem{Number: number, Label: label, Value: strings.TrimSpace(value), Note: note, Origin: FromConsents}
	if out.Value == "" {
		out.Missing, out.Value = true, "— nothing recorded in the consent register —"
	}
	return out
}

func notHeld(number, label, note string) FormItem {
	return FormItem{Number: number, Label: label, Value: "— answer on the prescribed form —", Note: note, Origin: NotHeld}
}

func notApplicable(number, label, note string) FormItem {
	return FormItem{Number: number, Label: label, Value: "— not for a waste generator —", Note: note, Origin: NotApplicable}
}

// ─────────────────────────────────────────────────────────────────────────────
// FORM V — the Environmental Statement
//
// Published structure: a title line, then PART A to PART I.
//
//   - PART A carries items (i) to (v) and HAS NO HEADING OF ITS OWN in the
//     published form. This tool does not print one.
//   - PART B is "Water and Raw Material Consumption", with water consumption
//     in m3/d split process / cooling / domestic, then two tables.
//   - PART C is "Pollution discharged to environment/unit of output (Parameter
//     as specified in the consent issued)", with rows (a) Water and (b) Air.
//   - PART D is "Hazardous Wastes", total quantity in kg, previous financial
//     year and current financial year, split (a) from process and (b) from
//     pollution control facilities. The published parenthetical cites the
//     hazardous-waste rules of 1989 in one copy and of 2008 in another; no
//     notification substituting the 2016 Rules was found, and this tool says so
//     rather than silently modernising the citation.
//   - PART E is "Solid Wastes", with (a), (b) and (c)(1)(2)(3).
//   - PARTS F, G, H and I are published as prose instructions with no
//     sub-items.
// ─────────────────────────────────────────────────────────────────────────────

// FormVPartDNote is the honest note on Part D's own citation.
const FormVPartDNote = "The published Part D heading cites the hazardous-waste rules by year — the Government of Puducherry's copy says the Hazardous Wastes (Management and Handling) Rules, 1989 and the Delhi compilation shows it substituted to the 2008 Rules. No notification substituting the 2016 Rules into Form V was found. The figures below come from a register kept under the 2016 Rules; the heading on the form you file is whatever your copy prints."

// FormVSheet renders the Environmental Statement worksheet for a financial
// year.
func (r *Register) FormVSheet(year int) Sheet {
	from, to := FinancialYearWindow(year)
	ret := r.AnnualReturn(year)
	previous := r.AnnualReturn(year - 1)

	out := Sheet{
		Form:        FormV,
		Title:       FormV.Title(),
		Citation:    FormV.Citation(),
		Period:      fmt.Sprintf("financial year ending 31 March %d (%s to %s)", to.Year, from, to),
		Notice:      WorkingLayoutNotice,
		FieldSource: FormVSource,
	}
	out.DraftBecause = r.Params.Unconfirmed("formVDue")
	out.Draft = len(out.DraftBecause) > 0

	consents := []string{}
	for _, view := range r.ConsentViews(Today()) {
		if !view.Live() {
			continue
		}
		consents = append(consents, fmt.Sprintf("%s no. %s (%s)", view.KindLabel, orUnnumbered(view.Number), view.Standing.Headline))
	}

	out.Sections = []FormSection{
		{
			Number: "A",
			Title:  "PART A",
			Items: []FormItem{
				supplied("(i)", "Name and address of the owner/occupier of the industry operation or process", joinLines(r.Occupier.Name, r.Occupier.Address), ""),
				supplied("(ii)", "Industry category Primary – (STC Code) Secondary – (SIC Code)", joinSlash(r.Occupier.IndustryPrimary, r.Occupier.IndustrySecondary),
					"the two published copies differ on whether the second code is the SIC or the STC code; print whichever your own copy of the form asks for"),
				supplied("(iii)", "Production capacity – Units", r.Occupier.Capacity, "as printed on the consent, in its own units"),
				supplied("(iv)", "Year of Establishment", r.Occupier.YearEstablished, ""),
				supplied("(v)", "Date of last environmental statement submitted", lastStatementText(r, year), "taken from the filing recorded for the previous year where there is one, otherwise from Settings"),
			},
		},
		{
			Number: "B",
			Title:  "PART B — Water and Raw Material Consumption",
			Items: []FormItem{
				notHeld("B(i)", "Water consumption m3/d — process, cooling, domestic",
					"this tool is a consent and hazardous-waste register; it keeps no water meter readings. Answer from your own water records."),
				notHeld("B(i) table", "Name of products · process water consumption per unit of product output, previous and current financial year", ""),
				notHeld("B(ii)", "Raw material consumption per unit of output, previous and current financial year",
					"the published footnote: industry may use codes if disclosing details of raw material would violate contractual obligations, otherwise all industries have to name the raw materials used"),
			},
		},
		{
			Number: "C",
			Title:  "PART C — Pollution discharged to environment/unit of output (Parameter as specified in the consent issued)",
			Items: []FormItem{
				notHeld("C(a)", "Water — pollutants, quantity discharged (mass/day), concentration (mass/volume), percentage of variation from prescribed standards with reasons",
					"from your own analysis reports against the parameters in your consent. One published copy heads this column \"Quality of Pollutants discharged\" and the other \"Quantity of pollutants discharged\"; the sense is quantity."),
				notHeld("C(b)", "Air — pollutants, quantity discharged (mass/day), concentration (mass/volume), percentage of variation from prescribed standards with reasons", ""),
				fromConsents("C ref", "The consent whose parameters apply", strings.Join(consents, "; "), "from the consent register in this tool"),
			},
		},
		{
			Number: "D",
			Title:  "PART D — Hazardous Wastes",
			Items: []FormItem{
				derived("D(a) current", "From process — total quantity, current financial year",
					quantityText(ret.Dispatched, "nothing recorded"),
					"derived by replaying this register for "+FinancialYearLabel(year)+". "+FormVPartDNote),
				derived("D(a) previous", "From process — total quantity, previous financial year",
					quantityText(previous.Dispatched, "nothing recorded"),
					"derived by replaying this register for "+FinancialYearLabel(year-1)),
				notHeld("D(b)", "From pollution control facilities — total quantity, previous and current financial year",
					"this register records what was dispatched on a manifest, not where inside the unit it arose. Split it from your own records."),
				derived("D note", "What the figure above is, and is not", ret.Basis, "printed on the face of the sheet"),
			},
		},
		{
			Number: "E",
			Title:  "PART E — Solid Wastes",
			Items: []FormItem{
				notHeld("E(a)", "From process — total quantity, previous and current financial year", "non-hazardous solid waste is outside this register"),
				notHeld("E(b)", "From pollution control facilities", ""),
				notHeld("E(c)", "(1) Quantity recycled or re-utilized within the unit (2) Sold (3) Disposed", ""),
			},
		},
		{
			Number: "F",
			Title:  "PART F",
			Prose:  "Please specify the characterizations (in terms of composition of quantum) of hazardous as well as solid wastes and indicate disposal practice adopted for both these categories of wastes.",
			Items: []FormItem{
				derived("F", "Hazardous waste streams and where they went, from this register", r.streamsText(year),
					"the characterisation itself is the operator's: this register holds the waste description in the words the operator's own authorisation uses"),
			},
		},
		{
			Number: "G",
			Title:  "PART G",
			Prose:  "Impact of the pollution abatement measures taken on conservation of natural resources and on the cost of production.",
		},
		{
			Number: "H",
			Title:  "PART H",
			Prose:  "Additional measures/investment proposal for environmental protection including abatement of pollution, prevention of pollution.",
		},
		{
			Number: "I",
			Title:  "PART I",
			Prose:  "Any other particulars for improving the quality of the environment.",
		},
	}
	out.Basis = ret.Basis
	out.Contradiction = ret.Contradiction
	return out
}

// ─────────────────────────────────────────────────────────────────────────────
// FORM 4 — the annual return
//
// Published structure: four common items, then item 4a inserted by
// G.S.R. 798(E) of 12 November 2021, then Part A for generators (the heading
// amended by the same notification to "hazardous waste generators or
// importers"), Part B for treatment, storage and disposal facility operators
// and Part C for recyclers, co-processors and other users. The numbering
// RESTARTS AT 1 INSIDE EACH PART; there is no continuous numbering across the
// form.
//
// This tool is built for a waste generator, so Parts B and C are rendered as
// not applicable rather than left off: a sheet that silently drops two thirds
// of a form invites somebody to file it as the whole return.
// ─────────────────────────────────────────────────────────────────────────────

// Form4Sheet renders the hazardous-waste annual return worksheet.
func (r *Register) Form4Sheet(year int) Sheet {
	ret := r.AnnualReturn(year)
	authorisation, hasAuthorisation := r.HazardousAuthorisation()

	out := Sheet{
		Form:          Form4,
		Title:         Form4.Title(),
		Citation:      Form4.Citation(),
		Period:        fmt.Sprintf("financial year %s (%s to %s)", FinancialYearLabel(year), ret.From, ret.To),
		Notice:        WorkingLayoutNotice,
		FieldSource:   Form4Source,
		Basis:         ret.Basis,
		Contradiction: ret.Contradiction,
		Draft:         ret.Draft,
		DraftBecause:  ret.DraftBecause,
	}

	authorisationValue := ""
	if hasAuthorisation {
		authorisationValue = fmt.Sprintf("%s, issued %s, %s",
			orUnnumbered(authorisation.Number), dateOrUnrecorded(authorisation.GrantedOn), validityText(authorisation))
	}

	common := FormSection{
		Number: "1-4a",
		Title:  "Particulars",
		Items: []FormItem{
			supplied("1", "Name and address of facility", joinLines(r.Occupier.Name, r.Occupier.Address), ""),
			fromConsents("2", "Authorisation No. and Date of issue", authorisationValue,
				"taken from the hazardous-waste authorisation recorded in the consent register, not typed again here"),
			supplied("3", "Name of the authorised person and full address with telephone, fax number and e-mail",
				joinLines(r.Occupier.AuthorisedPerson, r.Occupier.Address, joinSlash(r.Occupier.Phone, r.Occupier.Fax), r.Occupier.Email), ""),
			supplied("4", "Production during the year (product wise), wherever applicable", r.Occupier.Products, ""),
			notHeld("4a", "Import of wastes during the year (waste-wise), wherever applicable",
				"inserted by G.S.R. 798(E) of 12 November 2021. This register records movements to a facility within the country; it holds nothing about imports."),
		},
	}

	partA := FormSection{
		Number: "A",
		Title:  "Part A. To be filled by hazardous waste generators or importers",
		Items: []FormItem{
			derived("A.1", "Total quantity of waste generated category wise", r.streamsText(year),
				"THIS REGISTER RECORDS WHAT LEFT ON A MANIFEST, NOT WHAT AROSE. A unit that generated waste and has not yet dispatched it will show less here than it generated: add the quantity still in store from your own records before filing."),
			derived("A.2(i)", "Quantity dispatched to disposal facility", quantityText(ret.Dispatched, "nothing recorded"),
				"the register does not know whether a facility is a disposal facility, a recycler or a pre-processor — that is on the facility's own authorisation. Split items 2(i), 2(ii) and 2(iii) by facility from the list below."),
			derived("A.2(ii)", "Quantity dispatched to recycler or co-processors or pre-processor", "see the split by facility below", ""),
			derived("A.2(iii)", "Quantity dispatched — others", "see the split by facility below", ""),
			notHeld("A.3", "Quantity utilised in-house, if any",
				"this register records movements out of the unit; in-house utilisation never appears on a manifest."),
			notHeld("A.4", "Quantity in storage at the end of the year",
				"this register holds no generation entries, so it cannot derive closing storage. Take it from your own Form 3 records."),
		},
	}
	if ret.Returned.Of(Kilograms).Thousandths > 0 || ret.Returned.Of(Litres).Thousandths > 0 {
		partA.Items = append(partA.Items, derived("A.2 note", "Rejected by the facility and returned to the unit",
			quantityText(ret.Returned, "none"),
			"THIS QUANTITY LEFT ON A MANIFEST AND CAME BACK. It did not reach treatment, and it was on the premises at the end of the movement. Do not report it as dispatched without saying so."))
	}
	partA.Items = append(partA.Items,
		derived("A.2 outstanding", "Dispatched with no acknowledgement recorded back from the facility",
			quantityText(ret.Outstanding, "none"),
			"no acknowledgement recorded is not the same as no acknowledgement owed"))

	for _, facility := range ret.Facilities {
		partA.Items = append(partA.Items, derived(
			"A.2 facility",
			fmt.Sprintf("%s (authorisation %s)", facility.Facility, orUnnumbered(facility.FacilityAuth)),
			fmt.Sprintf("%d consignment(s), %s dispatched, %s acknowledged, %s returned",
				facility.Consignments, quantityText(facility.Dispatched, "nothing"),
				quantityText(facility.Acknowledged, "nothing"), quantityText(facility.Returned, "nothing")),
			"the authorisation number as it was recorded against the dispatches; this tool cannot confirm it"))
	}

	out.Sections = []FormSection{
		common,
		partA,
		{
			Number: "B",
			Title:  "Part B. To be filled by Treatment, storage and disposal facility operators",
			Items: []FormItem{
				notApplicable("B.1-7", "Total quantity received · in stock at the beginning · treated · disposed in landfills · incinerated · processed otherwise · in storage at the end of the year",
					"this tool is built for a waste generator. If this unit is also a treatment, storage and disposal facility operator, Part B is answered from that facility's own records."),
			},
		},
		{
			Number: "C",
			Title:  "Part C. To be filled by recyclers or co-processors or other users",
			Items: []FormItem{
				notApplicable("C.1-8", "Quantity received · in stock at the beginning · recycled or co-processed or used · products dispatched · waste generated · waste disposed · re-exported · in storage at the end of the year",
					"as for Part B."),
			},
		},
		{
			Number: "sign",
			Title:  "Signature of the Occupier or Operator of the disposal facility",
			Items: []FormItem{
				supplied("signed", "Name and designation", joinSlash(r.Occupier.AuthorisedPerson, r.Occupier.Designation), ""),
				derived("due", "Due on", dueText(ret), "from the Form 4 due-date parameter"),
				derived("audit", "How these figures were arrived at",
					fmt.Sprintf("%d manifest line(s) replayed; %d correction(s); %d line(s) superseded; %d void; %d written up after the day they record. Chain: %s",
						ret.Audit.EntriesReplayed, ret.Audit.Corrections, ret.Audit.Superseded, ret.Audit.Voided, ret.Audit.WrittenUpLate, ret.Audit.Chain),
					"a return with corrections in it is not a problem; a return that hides them is"),
			},
		},
	}
	return out
}

// ─────────────────────────────────────────────────────────────────────────────
// FORM 10 — the manifest
//
// Published structure: sixteen numbered items. Items 14, 15 and 16 are the
// certificate and acknowledgement blocks, each with a name, a stamp, a
// signature and a month/day/year box, and they are signed on paper: this tool
// renders the block and the words, and signs nothing.
//
// THE SEVEN COPIES ARE NOT PART OF FORM 10. Rule 19(1) requires the sender to
// prepare seven copies and lists the colour code and who each copy goes to in a
// table inside the rule, not in the form. The routing is reproduced here from
// rule 19 and labelled as the rule's, because printing it as part of the form
// would misattribute it.
// ─────────────────────────────────────────────────────────────────────────────

// Form10Copies is the colour code and routing from rule 19(1) and 19(2) to
// 19(6) — the rule's table, not the form's.
func Form10Copies() []FormItem {
	return []FormItem{
		{Number: "Copy 1 (White)", Label: "To be forwarded by the sender to the State Pollution Control Board after signing all the seven copies", Origin: NotHeld},
		{Number: "Copy 2 (Yellow)", Label: "To be retained by the sender after taking signature on it from the transporter and the rest of the five signed copies to be carried by the transporter", Origin: NotHeld},
		{Number: "Copy 3 (Pink)", Label: "To be retained by the receiver (actual user or treatment storage and disposal facility operator) after receiving the waste and the remaining four copies are to be duly signed by the receiver", Origin: NotHeld},
		{Number: "Copy 4 (Orange)", Label: "To be handed over to the transporter by the receiver after accepting waste", Origin: NotHeld},
		{Number: "Copy 5 (Green)", Label: "To be sent by the receiver to the State Pollution Control Board", Origin: NotHeld},
		{Number: "Copy 6 (Blue)", Label: "To be sent by the receiver to the sender", Origin: NotHeld},
		{Number: "Copy 7 (Grey)", Label: "To be sent by the receiver to the State Pollution Control Board of the sender in case the sender is in another State", Origin: NotHeld},
	}
}

// Form10Sheet renders the manifest worksheet for one dispatch line.
func (r *Register) Form10Sheet(seq int) (Sheet, error) {
	entry, ok := r.Ledger.Find(seq)
	if !ok {
		return Sheet{}, fmt.Errorf("there is no entry %d in this register", seq)
	}
	if entry.Kind != Dispatch {
		return Sheet{}, fmt.Errorf("entry %d is a %s line; a manifest is printed for a dispatch", seq, entry.Kind)
	}
	if by := r.Ledger.SupersededBy(seq); by != 0 {
		return Sheet{}, fmt.Errorf("entry %d has been superseded by entry %d; print the manifest from that line", seq, by)
	}

	authorisation, hasAuthorisation := r.HazardousAuthorisation()
	senderAuth := ""
	authNote := "taken from the hazardous-waste authorisation recorded in the consent register"
	if hasAuthorisation {
		senderAuth = orUnnumbered(authorisation.Number)
		standing := authorisation.Standing(entry.MovementOn, r.Params)
		switch standing.State {
		case StateLapsed:
			authNote = fmt.Sprintf("THIS AUTHORISATION WAS ALREADY %s ON THE DAY OF THIS DISPATCH — it expired on %s, %s before %s. %s",
				strings.ToUpper(string(standing.State)), authorisation.ValidUntil, days(DaysBetween(authorisation.ValidUntil, entry.MovementOn)), entry.MovementOn, authNote)
		case StateUnknown:
			authNote = "THE VALIDITY OF THIS AUTHORISATION IS NOT RECORDED, so this tool cannot say whether it was in force on the day of this dispatch. " + authNote
		default:
			authNote = fmt.Sprintf("recorded as in force on %s (valid until %s). %s", entry.MovementOn, authorisation.ValidUntil, authNote)
		}
	}

	movement := Movement{}
	for _, m := range r.Ledger.Movements() {
		if m.DispatchSeq == seq {
			movement = m
			break
		}
	}

	out := Sheet{
		Form:        Form10,
		Title:       Form10.Title(),
		Citation:    Form10.Citation(),
		Period:      fmt.Sprintf("consignment dispatched %s, entry %d of this register", entry.MovementOn, entry.Seq),
		Notice:      WorkingLayoutNotice,
		FieldSource: Form10Source,
		UnitNotice:  Form10UnitNotice,
	}

	out.Sections = []FormSection{
		{
			Number: "1-16",
			Title:  "The sixteen numbered items",
			Items: []FormItem{
				supplied("1", "Sender's name and mailing address (including Phone No. and e-mail)",
					joinLines(r.Occupier.Name, r.Occupier.Address, r.Occupier.Phone, r.Occupier.Email), ""),
				fromConsents("2", "Sender's authorisation No.", senderAuth, authNote),
				{Number: "3", Label: "Manifest Document No.", Value: orUnnumbered(entry.ManifestNo), Origin: FromRegister,
					Note: "the number on the paper that travelled with this movement, as recorded", Missing: entry.ManifestNo == ""},
				{Number: "4", Label: "Transporter's name and address (including Phone No. and e-mail)", Value: orNotRecorded(entry.Transporter), Origin: FromRegister, Missing: entry.Transporter == ""},
				{Number: "5", Label: "Type of vehicle (Truck/Tanker/Special Vehicle)", Value: orNotRecorded(entry.VehicleType), Origin: FromRegister, Missing: entry.VehicleType == ""},
				{Number: "6", Label: "Transporter's registration No.", Value: orNotRecorded(entry.TransporterAuth), Origin: FromRegister, Missing: entry.TransporterAuth == ""},
				{Number: "7", Label: "Vehicle registration No.", Value: orNotRecorded(entry.Vehicle), Origin: FromRegister, Missing: entry.Vehicle == ""},
				{Number: "8", Label: "Receiver's name and mailing address (including Phone No. and e-mail)", Value: orNotRecorded(entry.Facility), Origin: FromRegister, Missing: entry.Facility == ""},
				{Number: "9", Label: "Receiver's authorisation No.", Value: orNotRecorded(entry.FacilityAuth), Origin: FromRegister,
					Note: "as recorded from the facility's own papers. This tool has no connection to any Board and cannot confirm that it is real or current.", Missing: entry.FacilityAuth == ""},
				{Number: "10", Label: "Waste description", Value: orNotRecorded(entry.WasteStream), Origin: FromRegister,
					Note: "in the words the operator's own authorisation uses" + scheduleNote(entry.ScheduleRef), Missing: entry.WasteStream == ""},
				{Number: "11", Label: "Total quantity (m3 or MT) · No. of Containers (Nos.)",
					Value:  fmt.Sprintf("%s · %s containers", entry.Quantity, containersText(entry.Containers)),
					Origin: FromRegister, Note: Form10UnitNotice, Missing: entry.Containers == 0},
				{Number: "12", Label: "Physical form (Solid/Semi-Solid/Sludge/Oily/Tarry/Slurry/Liquid)", Value: orNotRecorded(entry.PhysicalForm), Origin: FromRegister, Missing: entry.PhysicalForm == ""},
				{Number: "13", Label: "Special handling instructions and additional information", Value: orNotRecorded(joinLines(entry.SpecialHandling, entry.Packaging)), Origin: FromRegister, Missing: entry.SpecialHandling == ""},
				{Number: "14", Label: "Sender's Certificate", Value: SenderCertificate, Origin: NotHeld,
					Note: "the published wording. Signed on paper by the sender, with name, stamp and date — this tool signs nothing."},
				{Number: "15", Label: "Transporter acknowledgement of receipt of Wastes", Value: "— signed on paper: name and stamp, signature, month, day, year —", Origin: NotHeld},
				{Number: "16", Label: "Receiver's certification for receipt of hazardous and other waste", Value: receiverText(movement), Origin: FromRegister,
					Note: "signed on paper by the receiver. What this register holds about the receipt is shown; a signature is not something a tool can produce."},
			},
		},
		{
			Number: "rule19",
			Title:  "The seven copies — from rule 19(1) and 19(2) to 19(6), NOT from Form 10",
			Prose:  "The sender of the waste shall prepare seven copies of the manifest in Form 10 comprising of colour code indicated below and all seven copies shall be signed by the sender. — rule 19(1). This table is the rule's, not the form's.",
			Items:  Form10Copies(),
		},
	}
	return out, nil
}

// SenderCertificate is item 14's published wording.
const SenderCertificate = "I hereby declare that the contents of the consignment are fully and accurately described above by proper shipping name and are categorised, packed, marked, and labelled, and are in all respects in proper conditions for transport by road according to applicable national government regulations."

// ─────────────────────────────────────────────────────────────────────────────
// small renderers
// ─────────────────────────────────────────────────────────────────────────────

func (r *Register) streamsText(year int) string {
	ret := r.AnnualReturn(year)
	if len(ret.Streams) == 0 {
		return ret.Basis
	}
	parts := make([]string, 0, len(ret.Streams))
	for _, line := range ret.Streams {
		part := fmt.Sprintf("%s: %s dispatched", orNotRecorded(line.WasteStream), line.Dispatched)
		if line.ScheduleRef != "" {
			part += " (" + line.ScheduleRef + ")"
		}
		if line.Returned.Thousandths > 0 {
			part += fmt.Sprintf(", of which %s rejected and returned", line.Returned)
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, "; ")
}

func quantityText(set QtySet, empty string) string {
	if text := set.Text(); text != "" {
		return text
	}
	return empty
}

func dueText(ret Return) string {
	if !ret.DueKnown {
		return "not known — " + ret.DueNote
	}
	return ret.DueOn.Long() + " — " + ret.DueNote
}

func receiverText(m Movement) string {
	if m.DispatchSeq == 0 {
		return "— signed on paper: name and stamp, signature, month, day, year —"
	}
	switch {
	case m.ReturnedQty.Thousandths > 0 && m.Acknowledged.Thousandths == 0:
		return fmt.Sprintf("REJECTED AND RETURNED: %s came back to the unit. No receiver certification of acceptance exists for it.", m.ReturnedQty)
	case m.Acknowledged.Thousandths == 0:
		return "NOTHING ACKNOWLEDGED IN THIS REGISTER. The receiver's signed copy has not been recorded back — which is not the same as the consignment having been accepted."
	case m.Outstanding.Thousandths == 0:
		return fmt.Sprintf("%s acknowledged by the receiver, per this register. The signature itself is on the paper copy.", m.Acknowledged)
	default:
		return fmt.Sprintf("%s of %s acknowledged; %s neither acknowledged nor returned.", m.Acknowledged, m.Dispatched, m.Outstanding)
	}
}

func lastStatementText(r *Register, year int) string {
	if filing, ok := r.FiledFor(FormV, year-1); ok {
		return fmt.Sprintf("%s (financial year %s, reference %s)", filing.FiledOn, FinancialYearLabel(year-1), orUnnumbered(filing.Reference))
	}
	if !r.Occupier.LastStatementOn.Zero() {
		return r.Occupier.LastStatementOn.String()
	}
	return ""
}

func scheduleNote(ref string) string {
	if strings.TrimSpace(ref) == "" {
		return ". No schedule entry was recorded against this waste; this tool ships no waste-category list and will not guess one."
	}
	return ". Schedule entry as recorded by the operator: " + ref
}

func containersText(n int) string {
	if n == 0 {
		return "not recorded"
	}
	return strconv.Itoa(n)
}

func orNotRecorded(value string) string {
	if strings.TrimSpace(value) == "" {
		return "— not recorded —"
	}
	return value
}

func joinLines(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, ", ")
}

func joinSlash(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " / ")
}

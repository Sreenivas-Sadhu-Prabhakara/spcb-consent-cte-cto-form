package consent

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
)

// The exports exist so the figures can be checked in a spreadsheet, pasted into
// the prescribed form, or handed to an accountant. Every one of them carries the
// worksheet notice in its first rows: an export that loses the disclosure is an
// export somebody files.

// WriteSheetCSV writes a worksheet — Form V, Form 4 or Form 10 — as CSV.
func WriteSheetCSV(w io.Writer, sheet Sheet, occupier Occupier) error {
	out := csv.NewWriter(w)
	rows := [][]string{
		{"THIS IS NOT A FILING", WorkingLayoutNotice},
		{"form", sheet.Title},
		{"the form cites itself as", sheet.Citation},
		{"field list read from", sheet.FieldSource},
		{"period", sheet.Period},
		{"unit", occupier.Name},
		{"board", occupier.Board},
	}
	if sheet.Draft {
		rows = append(rows, []string{"DRAFT", "this sheet is derived from a parameter nobody has confirmed and must not be filed as it stands"})
		for _, state := range sheet.DraftBecause {
			rows = append(rows, []string{"unconfirmed parameter", state.Label + " = " + state.Value + " — " + state.Why})
		}
	}
	if sheet.UnitNotice != "" {
		rows = append(rows, []string{"UNIT", sheet.UnitNotice})
	}
	if sheet.Basis != "" {
		rows = append(rows, []string{"basis of these figures", sheet.Basis})
	}
	if sheet.Contradiction != "" {
		rows = append(rows, []string{"CONTRADICTION", sheet.Contradiction})
	}
	rows = append(rows, []string{}, []string{"part", "item", "label", "value", "where it came from", "note"})
	for _, section := range sheet.Sections {
		if section.Prose != "" {
			rows = append(rows, []string{section.Number, "", section.Title, section.Prose, "published instruction", ""})
		} else {
			rows = append(rows, []string{section.Number, "", section.Title, "", "", ""})
		}
		for _, item := range section.Items {
			value := item.Value
			if item.Missing {
				value = "MISSING: " + value
			}
			rows = append(rows, []string{section.Number, item.Number, item.Label, value, string(item.Origin), item.Note})
		}
	}
	if err := out.WriteAll(rows); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}

// WriteLedgerCSV writes every line of the manifest register, standing or
// superseded, with the hash each line was written under.
func WriteLedgerCSV(w io.Writer, l *Ledger) error {
	out := csv.NewWriter(w)
	chain := l.Verify()
	rows := [][]string{
		{"APPEND-ONLY MANIFEST REGISTER", "a superseded line is kept, never removed; quantities are exact integers in the unit stated on each line"},
		{"chain", string(chain.State) + ": " + chain.Detail},
		{},
		{"seq", "status", "recorded at (stamped)", "movement on (asserted)", "written up late", "kind",
			"consignment ref", "manifest no", "waste stream", "schedule ref",
			"quantity", "unit", "quantity thousandths of unit", "containers",
			"physical form", "packaging", "special handling",
			"transporter", "transporter registration no", "vehicle", "vehicle type",
			"facility", "facility authorisation", "answers dispatch", "supersedes", "reason", "void",
			"note", "by", "canonical version", "prev hash", "hash"},
	}
	for _, row := range l.Rows() {
		e := row.Entry
		rows = append(rows, []string{
			strconv.Itoa(e.Seq), row.Status, e.RecordedAt, e.MovementOn.String(), yesNo(row.WrittenUpLate), string(e.Kind),
			e.ConsignmentRef, e.ManifestNo, e.WasteStream, e.ScheduleRef,
			e.Quantity.Decimal(), string(e.Quantity.Unit), strconv.FormatInt(e.Quantity.Thousandths, 10), strconv.Itoa(e.Containers),
			e.PhysicalForm, e.Packaging, e.SpecialHandling,
			e.Transporter, e.TransporterAuth, e.Vehicle, e.VehicleType,
			e.Facility, e.FacilityAuth, itoaOrBlank(e.DispatchSeq), itoaOrBlank(e.Supersedes), e.Reason, yesNo(e.Void),
			e.Note, e.By, e.Version, e.PrevHash, e.Hash,
		})
	}
	if err := out.WriteAll(rows); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}

// WriteCalendarCSV writes the returns calendar and the alerts, each naming its
// deadline, the parameter behind it and whether that parameter is confirmed.
func WriteCalendarCSV(w io.Writer, cockpit Cockpit) error {
	out := csv.NewWriter(w)
	rows := [][]string{
		{"COMPLIANCE CALENDAR", cockpit.Headline},
		{"as at", cockpit.Today.String()},
		{},
		{"severity", "subject", "headline", "due on", "due known", "due falls on a weekend", "days left", "days over",
			"parameter", "parameter value", "parameter confirmed", "parameter source", "draft", "detail"},
	}
	for _, a := range cockpit.Alerts {
		rows = append(rows, []string{
			string(a.Severity), a.Subject, a.Headline, a.DueOn.String(), yesNo(a.DueKnown), yesNo(a.DueWeekend),
			itoaOrBlank(a.DaysLeft), itoaOrBlank(a.DaysOver),
			a.Parameter, a.ParameterValue, yesNo(a.ParameterConfirmed), a.ParameterSource, yesNo(a.Draft), a.Detail,
		})
	}
	if err := out.WriteAll(rows); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}

// WriteConsentsCSV writes the consent register with each row's derived
// standing.
func WriteConsentsCSV(w io.Writer, views []ConsentView) error {
	out := csv.NewWriter(w)
	rows := [][]string{
		{"CONSENT REGISTER", "every date here was read off a certificate and typed in; this tool confirms nothing against any Board"},
		{},
		{"id", "kind", "acts", "number", "authority", "unit", "category as printed", "capacity",
			"granted on", "valid from", "valid until", "validity read from", "state", "days left", "days elapsed",
			"renewal outcome", "renewal applied on", "renewal reference", "renewal note",
			"conditions", "apply by", "apply by known", "draft", "document reference", "note"},
	}
	for _, v := range views {
		acts := ""
		for i, label := range v.ActLabels {
			if i > 0 {
				acts += "; "
			}
			acts += label
		}
		rows = append(rows, []string{
			strconv.Itoa(v.ID), v.KindLabel, acts, v.Number, v.Authority, v.Unit, v.CategoryLabel, v.Capacity,
			v.GrantedOn.String(), v.ValidFrom.String(), v.ValidUntil.String(), v.ValidityNote,
			string(v.Standing.State), itoaOrBlank(v.Standing.DaysLeft), itoaOrBlank(v.Standing.DaysElapsed),
			string(v.Renewal.Outcome), v.Renewal.AppliedOn.String(), v.Renewal.ApplicationRef, v.Standing.RenewalNote,
			v.Standing.ConditionsNote, v.Standing.ApplyBy.String(), yesNo(v.Standing.ApplyByKnown), yesNo(v.Standing.Draft),
			v.DocumentRef, v.Note,
		})
	}
	if err := out.WriteAll(rows); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}

// WritePackCSV writes a renewal pack checklist.
func WritePackCSV(w io.Writer, pack RenewalPack) error {
	out := csv.NewWriter(w)
	rows := [][]string{
		{"RENEWAL PACK", pack.Notice},
		{"consent", pack.Subject},
		{"standing", pack.Standing.Headline},
		{"held", strconv.Itoa(pack.Held)},
		{"not recorded", strconv.Itoa(pack.Missing)},
		{},
		{"item", "held", "where it is kept", "detail"},
	}
	for _, item := range pack.Items {
		rows = append(rows, []string{item.Label, yesNo(item.Held), item.Where, item.Detail})
	}
	if err := out.WriteAll(rows); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func itoaOrBlank(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%d", n)
}

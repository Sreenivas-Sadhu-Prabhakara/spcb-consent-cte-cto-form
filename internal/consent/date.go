// Package consent is the whole of this tool's reasoning: the consent register,
// the append-only hazardous-waste manifest ledger, the returns calendar and the
// three worksheets it prints. Nothing above this package works anything out.
package consent

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Date is a calendar day with no time and no zone.
//
// Every date here is a day printed on a document a State Pollution Control
// Board may read — "consent valid until 31 March 2028", "consignment dispatched
// on 14 June 2027". A clock or a zone has no business near it: comparing two
// time.Time values parsed in different zones is the standard way to put a
// dispatch in the wrong financial year, and the wrong financial year is the
// wrong annual return.
type Date struct {
	Year  int        `json:"year"`
	Month time.Month `json:"month"`
	Day   int        `json:"day"`
}

// ISO is the only date format read or written: YYYY-MM-DD, which is what an
// <input type="date"> sends and what a spreadsheet sorts correctly.
const ISO = "2006-01-02"

// NewDate normalises as it builds. Callers that must reject an impossible day
// use ParseDate.
func NewDate(year int, month time.Month, day int) Date {
	return fromTime(time.Date(year, month, day, 0, 0, 0, 0, time.UTC))
}

func fromTime(t time.Time) Date {
	return Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

// Time is the midnight-UTC instant of the day, used only as the engine for date
// arithmetic. It never leaves this package as a time.
func (d Date) Time() time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}

// Zero reports whether the date was never set. A zero date is "not recorded",
// which is a different statement from any particular day, and the tool keeps
// the difference everywhere.
func (d Date) Zero() bool { return d.Year == 0 && d.Month == 0 && d.Day == 0 }

// String renders YYYY-MM-DD, or "" for a date that was never set.
func (d Date) String() string {
	if d.Zero() {
		return ""
	}
	return d.Time().Format(ISO)
}

// Long renders the day the way a covering letter writes it.
func (d Date) Long() string {
	if d.Zero() {
		return ""
	}
	return d.Time().Format("2 January 2006")
}

func (d Date) Before(o Date) bool { return d.Time().Before(o.Time()) }
func (d Date) After(o Date) bool  { return d.Time().After(o.Time()) }
func (d Date) Equal(o Date) bool  { return d == o }

// Weekday is the day of the week the date falls on.
func (d Date) Weekday() time.Weekday { return d.Time().Weekday() }

// Weekend reports whether the date is a Saturday or a Sunday.
//
// The tool reports this and does NOT move the date. Whether a board accepts a
// filing on the next working day, or whether its own office is open on the
// second Saturday of the month, is a state practice this tool has no source
// for — so it says "this due date is a Sunday" and leaves the decision with the
// operator rather than quietly shifting a statutory deadline.
func (d Date) Weekend() bool {
	switch d.Weekday() {
	case time.Saturday, time.Sunday:
		return true
	}
	return false
}

// ParseDate reads YYYY-MM-DD and rejects a day that does not exist in its
// month, so 2027-02-30 is an error rather than quietly becoming March. An empty
// string parses to the zero date without complaint.
func ParseDate(raw string) (Date, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Date{}, nil
	}
	t, err := time.ParseInLocation(ISO, raw, time.UTC)
	if err != nil {
		return Date{}, fmt.Errorf("%q is not a date in YYYY-MM-DD form", raw)
	}
	// time.Parse normalises an impossible day instead of refusing it, so the
	// only reliable check is to format it back and compare.
	if t.Format(ISO) != raw {
		return Date{}, fmt.Errorf("%q is not a real date", raw)
	}
	return fromTime(t), nil
}

// MustParseDate is for tests and literals in this repository, where a bad date
// is a bug rather than bad input.
func MustParseDate(raw string) Date {
	d, err := ParseDate(raw)
	if err != nil {
		panic(err)
	}
	return d
}

// MarshalJSON writes the ISO string, and the zero date as "" rather than a
// 0000-00-00 that no date input will accept.
func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON accepts the ISO string, and also the {year,month,day} object a
// hand-edited file might carry.
func (d *Date) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		parsed, err := ParseDate(s)
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	}
	var shape struct {
		Year  int        `json:"year"`
		Month time.Month `json:"month"`
		Day   int        `json:"day"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		return fmt.Errorf("could not read a date from %s", string(raw))
	}
	if shape.Year == 0 && shape.Month == 0 && shape.Day == 0 {
		*d = Date{}
		return nil
	}
	*d = NewDate(shape.Year, shape.Month, shape.Day)
	return nil
}

// Today is the day on this machine, in this machine's own zone — the factory's
// local day is the one that goes on the record.
func Today() Date {
	now := time.Now()
	return NewDate(now.Year(), now.Month(), now.Day())
}

// DaysBetween counts whole days from a to b, negative when b is earlier. A zero
// date at either end gives 0 and the caller is expected to have checked Zero
// first — a distance from a date nobody recorded is not a number.
func DaysBetween(a, b Date) int {
	if a.Zero() || b.Zero() {
		return 0
	}
	return int(b.Time().Sub(a.Time()).Hours() / 24)
}

// AddDays moves a date by whole days.
func AddDays(d Date, days int) Date {
	if d.Zero() {
		return d
	}
	return fromTime(d.Time().AddDate(0, 0, days))
}

// AddMonths moves a date by whole months, clamping to the end of the month the
// way a certificate does: one month after 31 January is 28 February, not
// 3 March.
func AddMonths(d Date, months int) Date {
	if d.Zero() {
		return d
	}
	t := d.Time()
	year, month := t.Year(), int(t.Month())+months
	year += (month - 1) / 12
	month = (month-1)%12 + 1
	if month < 1 {
		month += 12
		year--
	}
	day := t.Day()
	if max := DaysInMonth(year, time.Month(month)); day > max {
		day = max
	}
	return NewDate(year, time.Month(month), day)
}

// DaysInMonth is the length of one month, 29 for February in a leap year.
func DaysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// FinancialYearOf is the Indian financial year a day falls in, named by the
// year it starts in: 14 June 2027 and 3 March 2028 are both 2027-28.
func FinancialYearOf(d Date) int {
	if d.Zero() {
		return 0
	}
	if d.Month < time.April {
		return d.Year - 1
	}
	return d.Year
}

// FinancialYearWindow is the first and last day of the financial year starting
// in the given year: 2027 is 1 April 2027 to 31 March 2028.
func FinancialYearWindow(startYear int) (from, to Date) {
	return NewDate(startYear, time.April, 1), NewDate(startYear+1, time.March, 31)
}

// FinancialYearLabel names the year the way a return heads it.
func FinancialYearLabel(startYear int) string {
	return fmt.Sprintf("%d-%02d", startYear, (startYear+1)%100)
}

// Stamp is the recording clock: UTC, to the second. Entries are stamped with
// it and never with anything a caller supplied.
func Stamp() string { return time.Now().UTC().Truncate(time.Second).Format(time.RFC3339) }

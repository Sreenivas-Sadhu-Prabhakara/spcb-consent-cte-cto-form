package consent

import (
	"testing"
	"time"
)

func TestParseDateRejectsImpossibleDays(t *testing.T) {
	for _, raw := range []string{"2027-02-30", "2027-13-01", "2027-00-10", "27-01-01", "2027/01/01", "1 April 2027"} {
		if _, err := ParseDate(raw); err == nil {
			t.Errorf("ParseDate(%q) was accepted", raw)
		}
	}
	if d, err := ParseDate(""); err != nil || !d.Zero() {
		t.Errorf("an empty date should parse to the zero date, got %v %v", d, err)
	}
	if d, err := ParseDate("2028-02-29"); err != nil || d.Day != 29 {
		t.Errorf("29 February in a leap year was refused: %v %v", d, err)
	}
}

func TestZeroDateIsNotADay(t *testing.T) {
	var d Date
	if !d.Zero() {
		t.Fatal("the zero value does not report as zero")
	}
	if d.String() != "" {
		t.Errorf("the zero date renders as %q; it must render as nothing", d.String())
	}
	if DaysBetween(d, Today()) != 0 {
		t.Error("a distance from an unrecorded date should be 0, for the caller to notice")
	}
}

func TestWeekendIsReportedNotMoved(t *testing.T) {
	// 30 September 2028 is a Saturday; 30 June 2029 is a Saturday.
	saturday := MustParseDate("2028-09-30")
	if !saturday.Weekend() || saturday.Weekday() != time.Saturday {
		t.Fatalf("%s should be a Saturday, got %s", saturday, saturday.Weekday())
	}
	sunday := MustParseDate("2029-09-30")
	if !sunday.Weekend() || sunday.Weekday() != time.Sunday {
		t.Fatalf("%s should be a Sunday, got %s", sunday, sunday.Weekday())
	}
	weekday := MustParseDate("2027-09-30")
	if weekday.Weekend() {
		t.Fatalf("%s is a %s and should not report as a weekend", weekday, weekday.Weekday())
	}
}

func TestFinancialYear(t *testing.T) {
	cases := map[string]int{
		"2027-04-01": 2027,
		"2027-06-14": 2027,
		"2028-03-31": 2027,
		"2028-04-01": 2028,
		"2027-01-15": 2026,
	}
	for raw, want := range cases {
		if got := FinancialYearOf(MustParseDate(raw)); got != want {
			t.Errorf("FinancialYearOf(%s) = %d, want %d", raw, got, want)
		}
	}
	from, to := FinancialYearWindow(2027)
	if from.String() != "2027-04-01" || to.String() != "2028-03-31" {
		t.Errorf("financial year 2027 runs %s to %s", from, to)
	}
	if FinancialYearLabel(2027) != "2027-28" {
		t.Errorf("label = %s", FinancialYearLabel(2027))
	}
	if FinancialYearLabel(2099) != "2099-00" {
		t.Errorf("label across the century = %s", FinancialYearLabel(2099))
	}
	if FinancialYearOf(Date{}) != 0 {
		t.Error("an unrecorded date has no financial year")
	}
}

func TestAddMonthsClampsToTheEndOfTheMonth(t *testing.T) {
	cases := map[string]string{
		"2027-01-31": "2027-02-28",
		"2028-01-31": "2028-02-29",
		"2027-03-31": "2027-04-30",
		"2027-12-15": "2028-01-15",
	}
	for raw, want := range cases {
		if got := AddMonths(MustParseDate(raw), 1); got.String() != want {
			t.Errorf("AddMonths(%s, 1) = %s, want %s", raw, got, want)
		}
	}
	if got := AddMonths(MustParseDate("2027-06-15"), -12); got.String() != "2026-06-15" {
		t.Errorf("AddMonths back a year = %s", got)
	}
	if !AddMonths(Date{}, 3).Zero() {
		t.Error("moving an unrecorded date produced a date")
	}
}

func TestDaysInMonth(t *testing.T) {
	if DaysInMonth(2027, time.February) != 28 || DaysInMonth(2028, time.February) != 29 {
		t.Error("February is wrong")
	}
	if DaysInMonth(2027, time.September) != 30 {
		t.Error("September is wrong")
	}
}

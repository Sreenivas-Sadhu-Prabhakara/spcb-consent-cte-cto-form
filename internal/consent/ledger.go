package consent

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ─────────────────────────────────────────────────────────────────────────────
// THE MANIFEST LEDGER
//
// A hazardous-waste manifest is an environmental chain-of-custody record. It
// says that a named quantity of a named waste left a named unit on a named day,
// in a named vehicle, and reached a named treatment, storage and disposal
// facility. A State Pollution Control Board reconciles the generator's copy
// against the facility's copy and against the annual return.
//
// So this ledger is append-only, and the shape of the program is the guarantee:
//
//   - there is no update function and no delete function in this file, in this
//     package, or on the API above it;
//   - the recording clock is stamped by the ledger and an entry that arrives
//     with one already set is refused, so nothing can be back-dated;
//   - the day a movement happened and the moment the line was written are two
//     separate, separately-labelled fields;
//   - a correction is a NEW entry that names and supersedes the original; the
//     original stays in the file, in the interface and in every export,
//     marked as superseded;
//   - no quantity is ever stored as a total. Every figure the tool reports is
//     recomputed by replaying the entries, so a correction entered in March
//     changes the figure for the June it corrects, and the annual return cannot
//     say something the entries do not.
// ─────────────────────────────────────────────────────────────────────────────

// EntryCanonicalVersion tags the bytes a ledger entry's SHA-256 hash is taken
// over. It is stored ON EACH ENTRY, not globally: adding a field to the Entry
// struct in a later release means a new tag, entries written under the old tag
// keep hashing under the old rendering, and chains already in the field stay
// verifiable instead of all turning red on upgrade.
const EntryCanonicalVersion = "omsme-spcb-manifest-entry/1"

// EntryKind is what a line of the ledger records.
type EntryKind string

const (
	// Dispatch — a quantity of waste left the unit for a facility. A
	// consignment that goes in two lorries is two dispatch lines sharing one
	// consignment reference.
	Dispatch EntryKind = "dispatch"
	// Received — the facility acknowledged a dispatch, usually by returning a
	// signed copy of the manifest.
	Received EntryKind = "received"
	// Returned — the facility rejected the consignment and it came back. The
	// waste is on the unit's premises again and the dispatch no longer counts
	// as sent.
	Returned EntryKind = "returned"
)

// ParseEntryKind reads a kind from a form, refusing anything it does not know
// rather than storing a select element's own label text.
func ParseEntryKind(raw string) (EntryKind, error) {
	switch EntryKind(strings.ToLower(strings.TrimSpace(raw))) {
	case Dispatch:
		return Dispatch, nil
	case Received:
		return Received, nil
	case Returned:
		return Returned, nil
	}
	return "", fmt.Errorf("%q is not a movement this ledger records: use dispatch, received or returned", raw)
}

// Label names the kind for a table.
func (k EntryKind) Label() string {
	switch k {
	case Dispatch:
		return "Dispatched to facility"
	case Received:
		return "Receipt acknowledged by facility"
	case Returned:
		return "Rejected and returned to the unit"
	}
	return string(k)
}

// Entry is one line of the ledger, and it is never changed once written.
type Entry struct {
	// Seq is the position in the chain, from 1, with no gaps and never reused.
	Seq int `json:"seq"`
	// Version is the canonical form this entry's hash was taken over.
	Version string `json:"version"`
	// RecordedAt is the moment this line was written, stamped by the ledger
	// from the clock. It is never supplied by a caller.
	RecordedAt string `json:"recordedAt"`

	Kind EntryKind `json:"kind"`

	// MovementOn is the day the movement happened, as asserted by the person
	// recording it. Writing up Tuesday's lorry on Wednesday is ordinary
	// practice and is recorded as exactly that — MovementOn Tuesday,
	// RecordedAt Wednesday — and the register shows which lines were written
	// up late. What is impossible is making Wednesday's line look as though it
	// was written on Tuesday.
	MovementOn Date `json:"movementOn"`

	// ConsignmentRef groups the trips of one consignment, in the operator's own
	// words or numbering. Two lorries on two days under one consignment share
	// it; each still carries its own manifest document number.
	ConsignmentRef string `json:"consignmentRef"`
	// ManifestNo is the manifest document number on the paper that travelled
	// with this movement.
	ManifestNo string `json:"manifestNo"`

	// WasteStream and ScheduleRef describe the waste in the operator's own
	// words and their own citation — the entry in the schedule to their
	// authorisation. This tool ships NO waste-category list and validates
	// neither field against anything: an invented waste code on a manifest
	// would be worse than a blank one.
	WasteStream string `json:"wasteStream"`
	ScheduleRef string `json:"scheduleRef"`

	// Quantity carries its own unit. Kilograms or litres, exact integers.
	//
	// NOTE ON THE UNIT AND THE PRESCRIBED FORM. Item 11 of Form 10 asks for the
	// total quantity in cubic metres or metric tonnes. This register keeps
	// kilograms or litres, because that is what a weighbridge slip and a drum
	// gauge give an MSME, and it will not silently convert: converting needs a
	// density nobody has recorded. The Form 10 worksheet prints the figure in
	// the unit it was recorded in and says, on its face, that item 11 has to be
	// converted before filing.
	Quantity Qty `json:"quantity"`
	// Containers is the second half of item 11, "No. of Containers".
	Containers int `json:"containers"`

	// PhysicalForm is item 12. The seven options the form lists are offered in
	// the interface; anything else the operator types is kept as typed.
	PhysicalForm    string `json:"physicalForm"`
	Packaging       string `json:"packaging"`
	SpecialHandling string `json:"specialHandling"`

	Transporter string `json:"transporter"`
	// TransporterAuth is item 6, the transporter's registration number.
	TransporterAuth string `json:"transporterAuth"`
	Vehicle         string `json:"vehicle"`
	// VehicleType is item 5: truck, tanker or special vehicle, in the form's
	// own words.
	VehicleType string `json:"vehicleType"`

	// Facility is the treatment, storage and disposal facility, and
	// FacilityAuth its authorisation number as printed on its papers. Neither
	// is checked against anything: this tool has no connection to any Board
	// and cannot confirm that an authorisation is real or current.
	Facility     string `json:"facility"`
	FacilityAuth string `json:"facilityAuth"`

	// DispatchSeq is the dispatch line a receipt or a return answers.
	DispatchSeq int `json:"dispatchSeq"`

	// Supersedes names the entry this one replaces. Reason is required on a
	// correction, because the question an inspector asks is why the figure
	// changed. Void withdraws an entry without putting a figure in its place.
	Supersedes int    `json:"supersedes"`
	Reason     string `json:"reason"`
	Void       bool   `json:"void"`

	Note string `json:"note"`
	By   string `json:"by"`

	// The chain. PrevHash is the hash of the entry before this one, empty for
	// the first. Hash covers PrevHash and every field above.
	PrevHash string `json:"prevHash"`
	Hash     string `json:"hash"`
}

// Correction reports whether this entry replaces an earlier one.
func (e Entry) Correction() bool { return e.Supersedes != 0 && !e.Void }

// WrittenUpLate reports whether the line was written on a later day than the day
// it records.
func (e Entry) WrittenUpLate() bool {
	if e.MovementOn.Zero() || len(e.RecordedAt) < 10 {
		return false
	}
	written, err := ParseDate(e.RecordedAt[:10])
	if err != nil {
		return false
	}
	return written.After(e.MovementOn)
}

// Canonical renders the entry as the exact bytes its hash is taken over.
//
// Every field goes in as name, byte length, value, so no value can be made to
// look like a field boundary: a note reading "quantity=5:1.000" encodes as one
// 16-byte value and cannot be read as anything else. Without the length prefix
// a canonical form built by joining fields is forgeable by typing separators
// into a free-text box.
//
// The rendering is chosen by the entry's OWN version tag. An entry written
// under a version this build does not know is reported as not verifiable by
// this build — never as broken.
func (e Entry) Canonical() ([]byte, error) {
	switch e.Version {
	case EntryCanonicalVersion:
		return e.canonicalV1(), nil
	case "":
		return nil, fmt.Errorf("entry %d carries no canonical-form version, so there is no way to know which bytes were hashed", e.Seq)
	default:
		return nil, fmt.Errorf("entry %d was written under canonical form %q, which this build cannot re-hash", e.Seq, e.Version)
	}
}

func (e Entry) canonicalV1() []byte {
	var b strings.Builder
	b.WriteString(EntryCanonicalVersion)
	b.WriteByte('\n')

	field := func(name, value string) {
		b.WriteString(name)
		b.WriteByte('=')
		b.WriteString(strconv.Itoa(len(value)))
		b.WriteByte(':')
		b.WriteString(value)
		b.WriteString(";\n")
	}
	num := func(name string, value int64) { field(name, strconv.FormatInt(value, 10)) }

	field("prevHash", e.PrevHash)
	num("seq", int64(e.Seq))
	field("recordedAt", e.RecordedAt)
	field("kind", string(e.Kind))
	field("movementOn", e.MovementOn.String())
	field("consignmentRef", e.ConsignmentRef)
	field("manifestNo", e.ManifestNo)
	field("wasteStream", e.WasteStream)
	field("scheduleRef", e.ScheduleRef)
	// The quantity goes in as its exact integer and its unit, separately. A
	// rendered decimal would hash the same for two different units.
	num("quantityThousandths", e.Quantity.Thousandths)
	field("quantityUnit", string(e.Quantity.Unit))
	num("containers", int64(e.Containers))
	field("physicalForm", e.PhysicalForm)
	field("packaging", e.Packaging)
	field("specialHandling", e.SpecialHandling)
	field("transporter", e.Transporter)
	field("transporterAuth", e.TransporterAuth)
	field("vehicle", e.Vehicle)
	field("vehicleType", e.VehicleType)
	field("facility", e.Facility)
	field("facilityAuth", e.FacilityAuth)
	num("dispatchSeq", int64(e.DispatchSeq))
	num("supersedes", int64(e.Supersedes))
	field("reason", e.Reason)
	field("void", strconv.FormatBool(e.Void))
	field("note", e.Note)
	field("by", e.By)
	return []byte(b.String())
}

// computeHash is the SHA-256 of the canonical form, hex-encoded.
func (e Entry) computeHash() (string, error) {
	raw, err := e.Canonical()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// Short is the first eight characters of the hash — what a person can compare
// by eye against a printed register.
func (e Entry) Short() string {
	if len(e.Hash) < 8 {
		return e.Hash
	}
	return e.Hash[:8]
}

// Ledger is the append-only register: the entries, in the order they were
// written, and nothing else. There is no total in it anywhere.
type Ledger struct {
	Entries []Entry `json:"entries"`
}

// Append writes a new line. It is the only way an entry enters the ledger.
func (l *Ledger) Append(in Entry) (Entry, error) {
	if in.RecordedAt != "" {
		return Entry{}, fmt.Errorf("an entry's recorded-at time is stamped by the register, not supplied: it cannot be back-dated")
	}
	if in.Seq != 0 {
		return Entry{}, fmt.Errorf("an entry's sequence number is assigned by the register, not supplied")
	}
	if in.Hash != "" || in.PrevHash != "" {
		return Entry{}, fmt.Errorf("an entry's hashes are computed by the register, not supplied")
	}

	in.trim()
	if err := l.validate(&in); err != nil {
		return Entry{}, err
	}

	in.Seq = len(l.Entries) + 1
	in.Version = EntryCanonicalVersion
	in.RecordedAt = Stamp()
	if len(l.Entries) > 0 {
		in.PrevHash = l.Entries[len(l.Entries)-1].Hash
	}
	hash, err := in.computeHash()
	if err != nil {
		return Entry{}, err
	}
	in.Hash = hash
	l.Entries = append(l.Entries, in)
	return in, nil
}

func (e *Entry) trim() {
	e.ConsignmentRef = strings.TrimSpace(e.ConsignmentRef)
	e.ManifestNo = strings.TrimSpace(e.ManifestNo)
	e.WasteStream = strings.TrimSpace(e.WasteStream)
	e.ScheduleRef = strings.TrimSpace(e.ScheduleRef)
	e.PhysicalForm = strings.TrimSpace(e.PhysicalForm)
	e.Packaging = strings.TrimSpace(e.Packaging)
	e.SpecialHandling = strings.TrimSpace(e.SpecialHandling)
	e.Transporter = strings.TrimSpace(e.Transporter)
	e.TransporterAuth = strings.TrimSpace(e.TransporterAuth)
	e.Vehicle = strings.TrimSpace(e.Vehicle)
	e.VehicleType = strings.TrimSpace(e.VehicleType)
	e.Facility = strings.TrimSpace(e.Facility)
	e.FacilityAuth = strings.TrimSpace(e.FacilityAuth)
	e.Reason = strings.TrimSpace(e.Reason)
	e.Note = strings.TrimSpace(e.Note)
	e.By = strings.TrimSpace(e.By)
}

func (l *Ledger) validate(in *Entry) error {
	kind, err := ParseEntryKind(string(in.Kind))
	if err != nil {
		return err
	}
	in.Kind = kind

	if in.MovementOn.Zero() {
		return fmt.Errorf("every line needs the date the movement happened on")
	}
	if in.MovementOn.After(Today()) {
		return fmt.Errorf("%s is in the future; a movement cannot be recorded before it happens", in.MovementOn)
	}

	if in.Void {
		if in.Supersedes == 0 {
			return fmt.Errorf("a void withdraws an earlier line, so it has to name the line it withdraws")
		}
		if in.Reason == "" {
			return fmt.Errorf("a void has to say why the line is being withdrawn")
		}
		// A void puts no figure in the register in place of the one it
		// withdraws, so it carries none.
		in.Quantity = Qty{}
	} else {
		if err := in.Quantity.Validate(); err != nil {
			return err
		}
		if in.Containers < 0 || in.Containers > 100000 {
			return fmt.Errorf("%d is not a number of containers", in.Containers)
		}
	}

	if in.Supersedes != 0 {
		original, ok := l.Find(in.Supersedes)
		if !ok {
			return fmt.Errorf("there is no entry %d in this register to correct", in.Supersedes)
		}
		if by := l.SupersededBy(in.Supersedes); by != 0 {
			return fmt.Errorf("entry %d has already been corrected by entry %d; correct that one instead", in.Supersedes, by)
		}
		if original.Kind != in.Kind {
			return fmt.Errorf("entry %d is a %s line and cannot be corrected by a %s one", in.Supersedes, original.Kind, in.Kind)
		}
		if in.Reason == "" {
			return fmt.Errorf("a correction has to say why the record changed")
		}
		if !in.Void && original.Quantity.Unit != "" && in.Quantity.Unit != original.Quantity.Unit {
			return fmt.Errorf("entry %d is in %s; a correction cannot change the unit — withdraw it with a void and record the movement again",
				in.Supersedes, original.Quantity.Unit.Label())
		}
	}

	if in.Void {
		return nil
	}

	switch kind {
	case Dispatch:
		if in.Facility == "" {
			return fmt.Errorf("a dispatch needs the name of the facility the waste went to")
		}
		if in.WasteStream == "" {
			return fmt.Errorf("a dispatch needs the waste described, in the words your authorisation uses")
		}
		if in.DispatchSeq != 0 {
			return fmt.Errorf("a dispatch does not answer another line; leave the dispatch reference empty")
		}
	case Received, Returned:
		if in.DispatchSeq == 0 {
			return fmt.Errorf("a %s line has to name the dispatch it answers", kind)
		}
		dispatch, ok := l.Find(in.DispatchSeq)
		if !ok {
			return fmt.Errorf("there is no entry %d in this register", in.DispatchSeq)
		}
		if dispatch.Kind != Dispatch {
			return fmt.Errorf("entry %d is a %s line, not a dispatch", in.DispatchSeq, dispatch.Kind)
		}
		if by := l.SupersededBy(dispatch.Seq); by != 0 && in.Supersedes == 0 {
			return fmt.Errorf("entry %d has been superseded by entry %d; answer that line instead", dispatch.Seq, by)
		}
		if in.Quantity.Unit != dispatch.Quantity.Unit {
			return fmt.Errorf("entry %d dispatched %s; this line is in %s and the two cannot be reconciled",
				dispatch.Seq, dispatch.Quantity, in.Quantity.Unit.Label())
		}
		answered := l.answered(dispatch.Seq, kind, in.Supersedes)
		if in.Quantity.Thousandths+answered.Thousandths > dispatch.Quantity.Thousandths {
			return fmt.Errorf("entry %d dispatched %s and %s has already been recorded as %s against it; %s more cannot be",
				dispatch.Seq, dispatch.Quantity, answered, kind, in.Quantity)
		}
		// The facility and the waste are the dispatch's, not re-typed here, so
		// a receipt cannot silently disagree with the consignment it answers.
		in.Facility, in.FacilityAuth = dispatch.Facility, dispatch.FacilityAuth
		in.WasteStream, in.ScheduleRef = dispatch.WasteStream, dispatch.ScheduleRef
		in.ConsignmentRef = dispatch.ConsignmentRef
		if in.ManifestNo == "" {
			in.ManifestNo = dispatch.ManifestNo
		}
	}
	return nil
}

// answered is how much of a dispatch has already been acknowledged or returned,
// ignoring an entry that is about to be superseded.
func (l *Ledger) answered(dispatchSeq int, kind EntryKind, ignoring int) Qty {
	total := Qty{}
	for _, e := range l.Effective() {
		if e.DispatchSeq != dispatchSeq || e.Kind != kind || e.Seq == ignoring {
			continue
		}
		total.Unit = e.Quantity.Unit
		total.Thousandths += e.Quantity.Thousandths
	}
	return total
}

// Find returns the entry with a sequence number.
func (l *Ledger) Find(seq int) (Entry, bool) {
	for _, e := range l.Entries {
		if e.Seq == seq {
			return e, true
		}
	}
	return Entry{}, false
}

// SupersededBy returns the sequence number of the entry that corrected or
// withdrew this one, or 0 if it still stands.
func (l *Ledger) SupersededBy(seq int) int {
	for _, e := range l.Entries {
		if e.Supersedes == seq {
			return e.Seq
		}
	}
	return 0
}

// Effective returns the entries that count, replayed from the file: a
// superseded entry drops out, a void contributes nothing, and the last line of
// a correction chain carries the figure. Every report in this tool goes through
// here, and this is the only place the question "which lines stand?" is
// answered.
func (l *Ledger) Effective() []Entry {
	superseded := make(map[int]bool, len(l.Entries))
	for _, e := range l.Entries {
		if e.Supersedes != 0 {
			superseded[e.Supersedes] = true
		}
	}
	out := make([]Entry, 0, len(l.Entries))
	for _, e := range l.Entries {
		if superseded[e.Seq] || e.Void {
			continue
		}
		out = append(out, e)
	}
	return out
}

// Row is one line of the register for display or export, carrying whether it
// still stands and what replaced it. Nothing is hidden: a superseded line is
// shown struck through, not removed, because removing it would be the silent
// edit this register exists to make impossible.
type Row struct {
	Entry
	Stands        bool   `json:"stands"`
	SupersededBy  int    `json:"supersededBy"`
	Status        string `json:"status"`
	QuantityText  string `json:"quantityText"`
	WrittenUpLate bool   `json:"writtenUpLate"`
}

// Rows renders the register newest first.
func (l *Ledger) Rows() []Row {
	out := make([]Row, 0, len(l.Entries))
	for _, e := range l.Entries {
		by := l.SupersededBy(e.Seq)
		row := Row{Entry: e, SupersededBy: by, QuantityText: e.Quantity.String(), WrittenUpLate: e.WrittenUpLate()}
		switch {
		case by != 0:
			row.Status = fmt.Sprintf("superseded by entry %d", by)
		case e.Void:
			row.Status = fmt.Sprintf("void — withdraws entry %d", e.Supersedes)
		case e.Supersedes != 0:
			row.Stands = true
			row.Status = fmt.Sprintf("correction of entry %d", e.Supersedes)
		default:
			row.Stands = true
			row.Status = "stands"
		}
		if e.Quantity.Unit == "" {
			row.QuantityText = "—"
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Seq > out[j].Seq })
	return out
}

// ─────────────────────────────────────────────────────────────────────────────
// Tamper-evidence
// ─────────────────────────────────────────────────────────────────────────────

// ChainState is the verdict on re-walking the chain.
type ChainState string

const (
	// ChainOK — every entry re-hashes to the value stored with it and each
	// commits to the one before it.
	ChainOK ChainState = "ok"
	// ChainBroken — an entry was altered, reordered, inserted or removed after
	// it was written. BreakSeq names it.
	ChainBroken ChainState = "broken"
	// ChainUnverifiable — an entry was written under a canonical form this
	// build does not know, so this build cannot re-hash it. That is NOT the
	// same as broken and is never reported as broken: a file from a later
	// release is unreadable by this one, not forged.
	ChainUnverifiable ChainState = "unverifiable"
)

// ChainResult is what a verify reports.
type ChainResult struct {
	State   ChainState `json:"state"`
	OK      bool       `json:"ok"`
	Entries int        `json:"entries"`
	// BreakSeq is the sequence number of the first entry that failed, and
	// BreakIndex its position in the file counted from 0. Both zero when OK.
	BreakSeq   int    `json:"breakSeq"`
	BreakIndex int    `json:"breakIndex"`
	Detail     string `json:"detail"`
}

// VerifyChain re-walks the ledger and names where it breaks.
//
// WHAT THIS PROVES. The entries in this file have not been altered, reordered,
// removed from the middle or inserted into the middle since this tool wrote
// them — because changing any byte of any entry changes its hash, and every
// later entry commits to it.
//
// WHAT IT DOES NOT PROVE. It is not a signature. Anyone holding the file can
// delete entries from the END and re-walk cleanly, or rewrite the whole file
// and compute a consistent chain. It says nothing about whether the quantity
// typed in was the quantity on the weighbridge, or whether the facility's
// authorisation was current. It detects an edit, in the middle, by somebody who
// did not recompute the chain. That is a real and common case, and it is all
// this is for.
func VerifyChain(entries []Entry) ChainResult {
	out := ChainResult{State: ChainOK, OK: true, Entries: len(entries)}
	prev := ""
	for i, e := range entries {
		if e.Seq != i+1 {
			return breakAt(out, e.Seq, i, fmt.Sprintf(
				"the entry at position %d is numbered %d; this register is numbered from 1 with no gaps, so a line has been removed, inserted or renumbered", i, e.Seq))
		}
		want, err := e.computeHash()
		if err != nil {
			out.State, out.OK = ChainUnverifiable, false
			out.BreakSeq, out.BreakIndex = e.Seq, i
			out.Detail = err.Error() + " — this file cannot be verified by this build. It is not evidence of tampering: a register written by a later release is unreadable by this one. Verify it with the release that wrote it."
			return out
		}
		if e.PrevHash != prev {
			return breakAt(out, e.Seq, i, fmt.Sprintf(
				"entry %d records the previous hash as %s but the line before it hashes to %s, so the chain was broken at or before this line", e.Seq, shortHash(e.PrevHash), shortHash(prev)))
		}
		if e.Hash != want {
			return breakAt(out, e.Seq, i, fmt.Sprintf(
				"entry %d (%s, %s) stores the hash %s but its contents hash to %s, so this line was altered after it was written", e.Seq, e.Kind, e.MovementOn, shortHash(e.Hash), shortHash(want)))
		}
		prev = e.Hash
	}
	if len(entries) == 0 {
		out.Detail = "the register is empty — there is nothing to verify, which is not the same as a register that has been checked and found sound"
		return out
	}
	out.Detail = fmt.Sprintf("all %d lines re-hash to the values stored with them and each one commits to the line before it", len(entries))
	return out
}

func breakAt(out ChainResult, seq, index int, detail string) ChainResult {
	out.State, out.OK = ChainBroken, false
	out.BreakSeq, out.BreakIndex, out.Detail = seq, index, detail
	return out
}

func shortHash(hash string) string {
	if hash == "" {
		return "(nothing — the start of the register)"
	}
	if len(hash) <= 12 {
		return hash
	}
	return hash[:12] + "…"
}

// Verify re-walks this ledger.
func (l *Ledger) Verify() ChainResult { return VerifyChain(l.Entries) }

// ─────────────────────────────────────────────────────────────────────────────
// Replay
// ─────────────────────────────────────────────────────────────────────────────

// Movement is what the register says about one consignment line, derived by
// replay: what went out, what the facility acknowledged, and what came back.
type Movement struct {
	DispatchSeq    int    `json:"dispatchSeq"`
	ConsignmentRef string `json:"consignmentRef"`
	ManifestNo     string `json:"manifestNo"`
	MovementOn     Date   `json:"movementOn"`
	WasteStream    string `json:"wasteStream"`
	ScheduleRef    string `json:"scheduleRef"`
	Facility       string `json:"facility"`
	FacilityAuth   string `json:"facilityAuth"`
	Vehicle        string `json:"vehicle"`
	Transporter    string `json:"transporter"`

	Dispatched   Qty `json:"dispatched"`
	Acknowledged Qty `json:"acknowledged"`
	ReturnedQty  Qty `json:"returned"`
	// Outstanding is dispatched less acknowledged less returned: the quantity
	// that has left the unit and that no facility has acknowledged. It is the
	// figure a Board asks about.
	Outstanding Qty    `json:"outstanding"`
	Status      string `json:"status"`
}

// Movements replays the register into one line per standing dispatch, newest
// first.
func (l *Ledger) Movements() []Movement {
	byDispatch := map[int]*Movement{}
	order := []int{}
	for _, e := range l.Effective() {
		if e.Kind != Dispatch {
			continue
		}
		byDispatch[e.Seq] = &Movement{
			DispatchSeq: e.Seq, ConsignmentRef: e.ConsignmentRef, ManifestNo: e.ManifestNo,
			MovementOn: e.MovementOn, WasteStream: e.WasteStream, ScheduleRef: e.ScheduleRef,
			Facility: e.Facility, FacilityAuth: e.FacilityAuth, Vehicle: e.Vehicle,
			Transporter: e.Transporter, Dispatched: e.Quantity,
			Acknowledged: Qty{Unit: e.Quantity.Unit},
			ReturnedQty:  Qty{Unit: e.Quantity.Unit},
		}
		order = append(order, e.Seq)
	}
	for _, e := range l.Effective() {
		m := byDispatch[e.DispatchSeq]
		if m == nil {
			continue
		}
		switch e.Kind {
		case Received:
			m.Acknowledged.Thousandths += e.Quantity.Thousandths
		case Returned:
			m.ReturnedQty.Thousandths += e.Quantity.Thousandths
		}
	}
	out := make([]Movement, 0, len(order))
	for _, seq := range order {
		m := byDispatch[seq]
		m.Outstanding = Qty{
			Thousandths: m.Dispatched.Thousandths - m.Acknowledged.Thousandths - m.ReturnedQty.Thousandths,
			Unit:        m.Dispatched.Unit,
		}
		m.Status = movementStatus(*m)
		out = append(out, *m)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].DispatchSeq > out[j].DispatchSeq })
	return out
}

func movementStatus(m Movement) string {
	switch {
	case m.Outstanding.Thousandths < 0:
		return fmt.Sprintf("MORE HAS BEEN BOOKED BACK THAN WENT OUT — %s dispatched, %s acknowledged, %s returned. This is a bookkeeping error, not a quantity: find it and correct the lines.",
			m.Dispatched, m.Acknowledged, m.ReturnedQty)
	case m.ReturnedQty.Thousandths > 0 && m.Outstanding.Thousandths == 0 && m.Acknowledged.Thousandths == 0:
		return fmt.Sprintf("rejected and returned in full (%s) — this waste is back on the premises and has NOT been treated", m.ReturnedQty)
	case m.ReturnedQty.Thousandths > 0:
		return fmt.Sprintf("part returned: %s acknowledged, %s returned, %s neither acknowledged nor returned", m.Acknowledged, m.ReturnedQty, m.Outstanding)
	case m.Outstanding.Thousandths == 0:
		return "acknowledged in full by the facility"
	case m.Acknowledged.Thousandths == 0:
		return fmt.Sprintf("dispatched, nothing acknowledged yet — %s outstanding. NOTHING ACKNOWLEDGED IS NOT NOTHING OWED: the facility's signed copy has not come back.", m.Outstanding)
	default:
		return fmt.Sprintf("part acknowledged: %s of %s", m.Acknowledged, m.Dispatched)
	}
}

// Facilities lists every facility the register has sent waste to, with its
// authorisation number as recorded, for the interface's pick-list.
func (l *Ledger) Facilities() []Entry {
	seen := map[string]bool{}
	out := []Entry{}
	for _, e := range l.Effective() {
		if e.Facility == "" || seen[e.Facility] {
			continue
		}
		seen[e.Facility] = true
		out = append(out, Entry{Facility: e.Facility, FacilityAuth: e.FacilityAuth, Transporter: e.Transporter, Vehicle: e.Vehicle})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Facility < out[j].Facility })
	return out
}

// FinancialYears lists the financial years the register has movements in,
// newest first, for the year picker.
func (l *Ledger) FinancialYears() []int {
	seen := map[int]bool{}
	out := []int{}
	for _, e := range l.Effective() {
		fy := FinancialYearOf(e.MovementOn)
		if fy == 0 || seen[fy] {
			continue
		}
		seen[fy] = true
		out = append(out, fy)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(out)))
	return out
}

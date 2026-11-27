package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const dateLayout = "2006-01-02"

// Entry is one day (or shift) of work.
type Entry struct {
	ID       int64   `json:"id"`
	Date     string  `json:"date"`     // YYYY-MM-DD
	Location string  `json:"location"` //
	Start    string  `json:"start"`    // HH:MM (24h)
	End      string  `json:"end"`      // HH:MM (24h)
	Hours    float64 `json:"hours"`
	Km       float64 `json:"km"`
}

func (e Entry) Time() time.Time {
	t, _ := time.Parse(dateLayout, e.Date)
	return t
}

// Settings remembers invoice details between runs.
type Settings struct {
	FromDetails    string `json:"fromDetails"`
	BillTo         string `json:"billTo"`
	Rate           string `json:"rate"`
	Tax            string `json:"tax"`
	NextInvoice    int    `json:"nextInvoice"`
	LastInvoiceEnd string `json:"lastInvoiceEnd"`
}

// InvoiceRecord remembers what an invoice was made from, so it can be
// re-opened, edited and regenerated later.
type InvoiceRecord struct {
	Number      int    `json:"number"`
	IssueDate   string `json:"issueDate"`
	PeriodStart string `json:"periodStart"`
	BillTo      string `json:"billTo"`
	FromDetails string `json:"fromDetails"`
	Rate        string `json:"rate"`
	Tax         string `json:"tax"`
	File        string `json:"file"`
}

func InvoiceNo(n int) string { return fmt.Sprintf("%03d", n) }

func (r InvoiceRecord) Label() string {
	ps, err := time.Parse(dateLayout, r.PeriodStart)
	period := r.PeriodStart
	if err == nil {
		period = periodText(ps, PeriodEnd(ps))
	}
	who := strings.TrimSpace(strings.Split(strings.ReplaceAll(r.BillTo, "\r", ""), "\n")[0])
	return InvoiceNo(r.Number) + "   " + who + "   (" + period + ")"
}

type Store struct {
	Entries  []Entry         `json:"entries"`
	Invoices []InvoiceRecord `json:"invoices"`
	Settings Settings        `json:"settings"`
	path     string
}

func (s *Store) FindInvoice(n int) (InvoiceRecord, bool) {
	for _, r := range s.Invoices {
		if r.Number == n {
			return r, true
		}
	}
	return InvoiceRecord{}, false
}

func (s *Store) UpsertInvoice(r InvoiceRecord) {
	for i := range s.Invoices {
		if s.Invoices[i].Number == r.Number {
			s.Invoices[i] = r
			return
		}
	}
	s.Invoices = append(s.Invoices, r)
	sort.Slice(s.Invoices, func(i, j int) bool { return s.Invoices[i].Number > s.Invoices[j].Number })
}

// NextFreeInvoice is the higher of the stored counter and one past the
// largest invoice on record.
func (s *Store) NextFreeInvoice() int {
	n := s.Settings.NextInvoice
	for _, r := range s.Invoices {
		if r.Number >= n {
			n = r.Number + 1
		}
	}
	if n < 1 {
		n = 1
	}
	return n
}

func LoadStore(path string) (*Store, error) {
	s := &Store{path: path}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.Settings.NextInvoice = 1
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, fmt.Errorf("could not read %s: %v", path, err)
	}
	s.path = path
	if s.Settings.NextInvoice < 1 {
		s.Settings.NextInvoice = 1
	}
	return s, nil
}

// Save writes atomically and keeps the previous version as a .bak file.
func (s *Store) Save() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if _, err := os.Stat(s.path); err == nil {
		_ = copyFile(s.path, strings.TrimSuffix(s.path, ".json")+".bak.json")
	}
	return os.Rename(tmp, s.path)
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

func (s *Store) Upsert(e Entry) {
	if e.ID == 0 {
		var max int64
		for _, x := range s.Entries {
			if x.ID > max {
				max = x.ID
			}
		}
		e.ID = max + 1
		s.Entries = append(s.Entries, e)
		return
	}
	for i := range s.Entries {
		if s.Entries[i].ID == e.ID {
			s.Entries[i] = e
			return
		}
	}
	s.Entries = append(s.Entries, e)
}

func (s *Store) Delete(id int64) {
	out := s.Entries[:0]
	for _, x := range s.Entries {
		if x.ID != id {
			out = append(out, x)
		}
	}
	s.Entries = out
}

func (s *Store) Get(id int64) (Entry, bool) {
	for _, x := range s.Entries {
		if x.ID == id {
			return x, true
		}
	}
	return Entry{}, false
}

// InRange returns entries with from <= date <= to, sorted by date then start.
func (s *Store) InRange(from, to time.Time) []Entry {
	var out []Entry
	for _, e := range s.Entries {
		t := e.Time()
		if !t.Before(from) && !t.After(to) {
			out = append(out, e)
		}
	}
	sortEntries(out)
	return out
}

func sortEntries(es []Entry) {
	sort.SliceStable(es, func(i, j int) bool {
		if es[i].Date != es[j].Date {
			return es[i].Date < es[j].Date
		}
		return es[i].Start < es[j].Start
	})
}

// Locations returns distinct locations, most recently used first.
func (s *Store) Locations() []string {
	es := append([]Entry(nil), s.Entries...)
	sortEntries(es)
	seen := map[string]bool{}
	var out []string
	for i := len(es) - 1; i >= 0; i-- {
		l := strings.TrimSpace(es[i].Location)
		k := strings.ToLower(l)
		if l != "" && !seen[k] {
			seen[k] = true
			out = append(out, l)
		}
	}
	return out
}

// WeekStart returns the Monday of t's week.
func WeekStart(t time.Time) time.Time {
	wd := int(t.Weekday())
	if wd == 0 {
		wd = 7
	}
	return t.AddDate(0, 0, -(wd - 1))
}

// HoursBetween computes hours from HH:MM start to end, wrapping past midnight.
func HoursBetween(start, end string) (float64, error) {
	a, err := time.Parse("15:04", start)
	if err != nil {
		return 0, err
	}
	b, err := time.Parse("15:04", end)
	if err != nil {
		return 0, err
	}
	d := b.Sub(a)
	if d <= 0 {
		d += 24 * time.Hour
	}
	return round2(d.Hours()), nil
}

func round2(f float64) float64 {
	if f < 0 {
		return -round2(-f)
	}
	return float64(int64(f*100+0.5)) / 100
}

// ---------- Month view ----------

type ViewRow struct {
	EntryID int64 // 0 for subtotal rows
	Cols    []string
}

type Totals struct {
	Days  int
	Hours float64
	Km    float64
}

func totalsOf(es []Entry) Totals {
	var t Totals
	days := map[string]bool{}
	for _, e := range es {
		days[e.Date] = true
		t.Hours += e.Hours
		t.Km += e.Km
	}
	t.Days = len(days)
	t.Hours = round2(t.Hours)
	t.Km = round2(t.Km)
	return t
}

// MonthView lists a month's entries grouped by week (Mon-Sun) with a
// subtotal row after each week. Week subtotals cover the whole week, even
// days that fall in the neighbouring month, so they always match a real week.
func (s *Store) MonthView(year int, month time.Month) ([]ViewRow, Totals) {
	first := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1)
	es := s.InRange(first, last)
	var rows []ViewRow
	for i := 0; i < len(es); {
		ws := WeekStart(es[i].Time())
		we := ws.AddDate(0, 0, 6)
		for i < len(es) && !es[i].Time().After(we) {
			e := es[i]
			rows = append(rows, ViewRow{EntryID: e.ID, Cols: []string{
				e.Time().Format("Mon Jan 2"), e.Location, fmtClock(e.Start), fmtClock(e.End),
				fmtNum(e.Hours), fmtNum(e.Km),
			}})
			i++
		}
		wt := totalsOf(s.InRange(ws, we))
		label := fmt.Sprintf("Week %s - %s", ws.Format("Jan 2"), we.Format("Jan 2"))
		rows = append(rows, ViewRow{Cols: []string{
			"", label, fmt.Sprintf("%d day%s", wt.Days, plural(wt.Days)), "", fmtNum(wt.Hours) + " h", fmtNum(wt.Km) + " km",
		}})
	}
	return rows, totalsOf(es)
}

func (s *Store) YearKm(year int) float64 {
	from := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC)
	return totalsOf(s.InRange(from, to)).Km
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func fmtNum(f float64) string {
	s := strconv.FormatFloat(round2(f), 'f', 2, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-0" {
		return "0"
	}
	return s
}

func fmtClock(hhmm string) string {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return hhmm
	}
	return t.Format("3:04 PM")
}

func fmtMoney(f float64) string {
	neg := f < 0
	if neg {
		f = -f
	}
	s := strconv.FormatFloat(round2(f), 'f', 2, 64)
	intPart, dec := s[:len(s)-3], s[len(s)-3:]
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	out := "$" + b.String() + dec
	if neg {
		out = "-" + out
	}
	return out
}

// ParseNum accepts "", "12", "12.5", "1,200.5", "$40".
func ParseNum(s string) (float64, error) {
	s = strings.TrimSpace(strings.NewReplacer(",", "", "$", "", "%", "").Replace(s))
	if s == "" {
		return 0, nil
	}
	return strconv.ParseFloat(s, 64)
}

// ---------- CSV export ----------

func (s *Store) YearCSV(year int) []byte {
	from := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC)
	var b strings.Builder
	b.WriteString("Date,Day,Location,Start,End,Hours,Km\r\n")
	es := s.InRange(from, to)
	for _, e := range es {
		fmt.Fprintf(&b, "%s,%s,%s,%s,%s,%s,%s\r\n", e.Date, e.Time().Format("Mon"), csvQuote(e.Location),
			e.Start, e.End, fmtNum(e.Hours), fmtNum(e.Km))
	}
	t := totalsOf(es)
	fmt.Fprintf(&b, "TOTAL,,%d days,,,%s,%s\r\n", t.Days, fmtNum(t.Hours), fmtNum(t.Km))
	return []byte(b.String())
}

func csvQuote(s string) string {
	if strings.ContainsAny(s, ",\"\r\n") {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

var clockRe = regexp.MustCompile(`^(\d{1,2})(?::?(\d{2}))?\s*([ap])?\.?m?\.?$`)

// ParseClock accepts "8", "830", "8:30", "8:30am", "8:30 PM", "17:15" and
// returns 24-hour "HH:MM".
func ParseClock(s string) (string, bool) {
	m := clockRe.FindStringSubmatch(strings.ToLower(strings.TrimSpace(s)))
	if m == nil {
		return "", false
	}
	h, _ := strconv.Atoi(m[1])
	min := 0
	if m[2] != "" {
		min, _ = strconv.Atoi(m[2])
	}
	switch m[3] {
	case "a":
		if h == 12 {
			h = 0
		}
	case "p":
		if h < 12 {
			h += 12
		}
	}
	if h > 23 || min > 59 || (m[3] != "" && (h > 23)) {
		return "", false
	}
	return fmt.Sprintf("%02d:%02d", h, min), true
}

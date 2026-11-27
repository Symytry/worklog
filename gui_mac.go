//go:build darwin

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const appTitle = "Work Log & Invoices"

// ---------- small date-picker button ----------

type datePicker struct {
	btn      *widget.Button
	date     time.Time
	format   string
	win      fyne.Window
	onChange func(time.Time)
}

func newDatePicker(win fyne.Window, format string, onChange func(time.Time)) *datePicker {
	d := &datePicker{win: win, format: format, onChange: onChange, date: today()}
	d.btn = widget.NewButton("", d.open)
	d.btn.Alignment = widget.ButtonAlignLeading
	d.render()
	return d
}

func (d *datePicker) render() { d.btn.SetText(d.date.Format(d.format) + "  ▾") }

func (d *datePicker) Set(t time.Time) {
	d.date = dateOnly(t)
	d.render()
}

func (d *datePicker) open() {
	var pop *widget.PopUp
	cal := widget.NewCalendar(d.date, func(t time.Time) {
		d.Set(t)
		pop.Hide()
		if d.onChange != nil {
			d.onChange(d.date)
		}
	})
	pop = widget.NewPopUp(cal, d.win.Canvas())
	pos := fyne.CurrentApp().Driver().AbsolutePositionForObject(d.btn)
	pop.ShowAtPosition(pos.Add(fyne.NewPos(0, d.btn.Size().Height)))
}

// ---------- app state ----------

type macUI struct {
	win     fyne.Window
	store   *Store
	dataDir string

	// log a day
	date                     *datePicker
	loc, start, end          *widget.SelectEntry
	hours, km                *widget.Entry
	addBtn, clearBtn, delBtn *widget.Button
	editingID                int64

	// list
	month     time.Time
	monthLbl  *widget.Label
	table     *widget.Table
	rows      []ViewRow
	totalsLbl *widget.Label
	selecting bool

	// invoice
	billTo, rate, tax *widget.Entry
	from              *widget.Entry
	invNo             *widget.SelectEntry
	invEdit, invMake  *widget.Button
	period            *datePicker
	periodLbl         *widget.Label
	editingInvoice    int
	invGuard          bool
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func today() time.Time {
	n := time.Now()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func openPath(p string) {
	if os.Getenv("WORKLOG_NO_OPEN") != "" {
		return
	}
	_ = exec.Command("open", p).Start()
}

func dataDir() string {
	if d := os.Getenv("WORKLOG_DIR"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		exe, _ := os.Executable()
		return filepath.Join(filepath.Dir(exe), "WorkLog")
	}
	return filepath.Join(home, "Documents", "WorkLog")
}

func timeOptions() []string {
	var out []string
	t := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 96; i++ {
		out = append(out, t.Format("3:04 PM"))
		t = t.Add(15 * time.Minute)
	}
	return out
}

func main() {
	a := app.NewWithID("com.symytry.worklog")
	w := a.NewWindow(appTitle)
	u := &macUI{win: w, dataDir: dataDir()}
	st, err := LoadStore(filepath.Join(u.dataDir, "worklog.json"))
	if err != nil {
		w.SetContent(widget.NewLabel(err.Error() + "\n\nThe file was left untouched. Fix or move it, then reopen the app."))
		w.Resize(fyne.NewSize(600, 200))
		w.ShowAndRun()
		return
	}
	u.store = st
	u.month = today()
	w.SetContent(u.build())
	w.Resize(fyne.NewSize(1180, 760))
	w.SetCloseIntercept(func() {
		u.saveSettingsFromUI()
		_ = u.store.Save()
		w.Close()
	})
	u.loadInitialState()
	w.ShowAndRun()
}

func heading(s string) *widget.Label {
	l := widget.NewLabelWithStyle(s, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	l.SizeName = theme.SizeNameSubHeadingText
	return l
}

func hint(s string) *widget.Label {
	l := widget.NewLabel(s)
	l.Importance = widget.LowImportance
	return l
}

func (u *macUI) build() fyne.CanvasObject {
	// ----- log a day -----
	u.date = newDatePicker(u.win, "Mon Jan 2, 2006", nil)
	u.loc = widget.NewSelectEntry(nil)
	u.loc.SetPlaceHolder("Where did you work?")
	u.start = widget.NewSelectEntry(timeOptions())
	u.end = widget.NewSelectEntry(timeOptions())
	u.start.OnChanged = func(string) { u.recalcHours() }
	u.end.OnChanged = func(string) { u.recalcHours() }
	u.hours = widget.NewEntry()
	u.km = widget.NewEntry()
	u.km.SetPlaceHolder("0")
	for _, e := range []*widget.Entry{u.hours, u.km, &u.loc.Entry, &u.start.Entry, &u.end.Entry} {
		e.OnSubmitted = func(string) { u.addOrSave() }
	}
	u.addBtn = widget.NewButton("Add entry", u.addOrSave)
	u.addBtn.Importance = widget.HighImportance
	u.clearBtn = widget.NewButton("Clear", u.clearEntry)
	u.delBtn = widget.NewButton("Delete", u.deleteEntry)

	hoursItem := widget.NewFormItem("Hours worked", u.hours)
	hoursItem.HintText = "Fills in from the times; edit to take off breaks"
	logForm := widget.NewForm(
		widget.NewFormItem("Date", u.date.btn),
		widget.NewFormItem("Location", u.loc),
		widget.NewFormItem("Start time", u.start),
		widget.NewFormItem("End time", u.end),
		hoursItem,
		widget.NewFormItem("Km driven", u.km),
	)
	logButtons := container.NewGridWithColumns(3, u.addBtn, u.clearBtn, u.delBtn)

	// ----- invoice -----
	u.billTo = widget.NewEntry()
	u.billTo.SetPlaceHolder("Who the invoice is for")
	u.period = newDatePicker(u.win, "Mon Jan 2, 2006", func(time.Time) { u.refreshPeriodPreview() })
	u.periodLbl = hint("\n")
	u.rate = widget.NewEntry()
	u.rate.SetPlaceHolder("optional")
	u.tax = widget.NewEntry()
	u.tax.SetPlaceHolder("e.g. 5")
	u.invNo = widget.NewSelectEntry(nil)
	u.invNo.OnChanged = u.onInvNoChanged
	u.invEdit = widget.NewButton("Edit invoice", u.onInvEdit)
	u.invEdit.Hide()
	u.from = widget.NewMultiLineEntry()
	u.from.SetMinRowsVisible(3)
	u.from.SetPlaceHolder("Your name / business / address")
	u.invMake = widget.NewButton("Create invoice PDF", u.createInvoice)
	u.invMake.Importance = widget.HighImportance

	taxItem := widget.NewFormItem("GST payable %", u.tax)
	taxItem.HintText = "Tracked for tax time, never shown on the invoice"
	invForm := widget.NewForm(
		widget.NewFormItem("Bill to", u.billTo),
		widget.NewFormItem("Period start", container.NewVBox(u.period.btn, u.periodLbl)),
		widget.NewFormItem("Rate ($/hr)", u.rate),
		taxItem,
		widget.NewFormItem("Invoice #", container.NewBorder(nil, nil, nil, u.invEdit, u.invNo)),
	)

	left := container.NewVBox(
		heading("Log a work day"), logForm, logButtons,
		widget.NewSeparator(),
		heading("Create an invoice"), invForm,
		widget.NewLabel("Your name / business / address (top of invoice)"), u.from,
		u.invMake,
	)

	// ----- right: month list -----
	u.monthLbl = widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	prev := widget.NewButtonWithIcon("", theme.NavigateBackIcon(), func() { u.month = u.month.AddDate(0, -1, 0); u.refreshList() })
	next := widget.NewButtonWithIcon("", theme.NavigateNextIcon(), func() { u.month = u.month.AddDate(0, 1, 0); u.refreshList() })
	thisMonth := widget.NewButton("Today", func() { u.month = today(); u.refreshList() })
	export := widget.NewButton("Export year to CSV", u.exportCSV)
	folder := widget.NewButton("Open data folder", func() { _ = os.MkdirAll(u.dataDir, 0o755); openPath(u.dataDir) })
	top := container.NewHBox(prev, container.NewGridWrap(fyne.NewSize(170, 36), u.monthLbl), next, thisMonth,
		layout.NewSpacer(), export, folder)

	headers := []string{"Date", "Location", "Start", "End", "Hours", "Km"}
	widths := []float32{120, 250, 95, 95, 80, 90}
	u.table = widget.NewTable(
		func() (int, int) { return len(u.rows), len(headers) },
		func() fyne.CanvasObject {
			l := widget.NewLabel("")
			l.Truncation = fyne.TextTruncateEllipsis
			return l
		},
		func(id widget.TableCellID, o fyne.CanvasObject) {
			l := o.(*widget.Label)
			if id.Row >= len(u.rows) {
				l.SetText("")
				return
			}
			r := u.rows[id.Row]
			l.TextStyle = fyne.TextStyle{Bold: r.EntryID == 0}
			l.Importance = widget.MediumImportance
			if r.EntryID == 0 {
				l.Importance = widget.HighImportance
			}
			l.Alignment = fyne.TextAlignLeading
			if id.Col >= 4 {
				l.Alignment = fyne.TextAlignTrailing
			}
			l.SetText(r.Cols[id.Col])
		})
	u.table.ShowHeaderRow = true
	u.table.CreateHeader = func() fyne.CanvasObject {
		return widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	}
	u.table.UpdateHeader = func(id widget.TableCellID, o fyne.CanvasObject) {
		l := o.(*widget.Label)
		if id.Col >= 0 && id.Col < len(headers) {
			l.SetText(headers[id.Col])
		}
	}
	for i, wdt := range widths {
		u.table.SetColumnWidth(i, wdt)
	}
	u.table.OnSelected = func(id widget.TableCellID) {
		if u.selecting || id.Row < 0 || id.Row >= len(u.rows) {
			return
		}
		if eid := u.rows[id.Row].EntryID; eid != 0 {
			if e, ok := u.store.Get(eid); ok {
				u.loadEntry(e)
			}
		}
	}
	u.totalsLbl = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})

	right := container.NewBorder(container.NewVBox(heading("Entries"), top), u.totalsLbl, nil, nil, u.table)

	split := container.NewHSplit(container.NewVScroll(container.NewPadded(left)), container.NewPadded(right))
	split.SetOffset(0.34)
	return split
}

// ---------- state ----------

func (u *macUI) loadInitialState() {
	st := u.store.Settings
	u.date.Set(today())
	u.billTo.SetText(st.BillTo)
	u.rate.SetText(st.Rate)
	u.tax.SetText(st.Tax)
	u.from.SetText(st.FromDetails)
	u.refreshInvoiceList()
	u.setInvNo(InvoiceNo(u.store.NextFreeInvoice()))
	u.period.Set(u.defaultPeriodStart())
	u.newEntry()
	u.refreshLocations()
	u.refreshList()
	u.updateInvoiceUI()
}

func (u *macUI) newEntry() {
	u.editingID = 0
	u.addBtn.SetText("Add entry")
	u.delBtn.Disable()
	start, end := "08:00", "16:00"
	es := append([]Entry(nil), u.store.Entries...)
	sortEntries(es)
	if len(es) > 0 {
		start, end = es[len(es)-1].Start, es[len(es)-1].End
	}
	u.start.SetText(fmtClock(start))
	u.end.SetText(fmtClock(end))
	u.recalcHours()
	u.km.SetText("")
	u.selecting = true
	u.table.UnselectAll()
	u.selecting = false
}

func (u *macUI) clearEntry() {
	u.newEntry()
	u.date.Set(today())
	u.loc.SetText("")
}

func (u *macUI) recalcHours() {
	a, ok1 := ParseClock(u.start.Text)
	b, ok2 := ParseClock(u.end.Text)
	if !ok1 || !ok2 || u.hours == nil {
		return
	}
	if h, err := HoursBetween(a, b); err == nil {
		u.hours.SetText(fmtNum(h))
	}
}

func (u *macUI) loadEntry(e Entry) {
	u.editingID = e.ID
	u.addBtn.SetText("Save changes")
	u.delBtn.Enable()
	u.date.Set(e.Time())
	u.loc.SetText(e.Location)
	u.start.SetText(fmtClock(e.Start))
	u.end.SetText(fmtClock(e.End))
	u.hours.SetText(fmtNum(e.Hours)) // after times, so a custom value wins
	if e.Km == 0 {
		u.km.SetText("")
	} else {
		u.km.SetText(fmtNum(e.Km))
	}
}

func (u *macUI) refreshLocations() { u.loc.SetOptions(u.store.Locations()) }

func (u *macUI) refreshList() {
	m := u.month
	rows, tot := u.store.MonthView(m.Year(), m.Month())
	u.rows = rows
	u.monthLbl.SetText(m.Format("January 2006"))
	u.selecting = true
	u.table.UnselectAll()
	u.table.Refresh()
	for i, r := range rows {
		if r.EntryID != 0 && r.EntryID == u.editingID {
			u.table.Select(widget.TableCellID{Row: i, Col: 0})
		}
	}
	u.selecting = false

	ytd := u.store.YearKm(m.Year())
	txt := fmt.Sprintf("%s total:   %d day%s  ·  %s hours  ·  %s km\n%d year-to-date driving:   %s km",
		m.Format("January 2006"), tot.Days, plural(tot.Days), fmtNum(tot.Hours), fmtNum(tot.Km), m.Year(), fmtNum(ytd))
	if len(rows) == 0 {
		txt = fmt.Sprintf("No entries in %s yet.\n%d year-to-date driving:   %s km", m.Format("January 2006"), m.Year(), fmtNum(ytd))
	}
	g := u.store.GSTSummary(m.Year())
	txt += fmt.Sprintf("\n%d GST payable (from %d invoice%s):   %s", m.Year(), len(g.Rows), plural(len(g.Rows)), fmtMoney(g.GST))
	u.totalsLbl.SetText(txt)
	u.refreshPeriodPreview()
	u.relayout()
}

func (u *macUI) refreshPeriodPreview() {
	ps := u.period.date
	pe := PeriodEnd(ps)
	t := totalsOf(u.store.InRange(ps, pe))
	u.periodLbl.SetText(fmt.Sprintf("to %s (2 weeks)\nLogged: %d day%s, %s hours",
		pe.Format("Mon Jan 2, 2006"), t.Days, plural(t.Days), fmtNum(t.Hours)))
}

func (u *macUI) saveSettingsFromUI() {
	if u.editingInvoice != 0 {
		return
	}
	st := &u.store.Settings
	st.BillTo = strings.TrimSpace(u.billTo.Text)
	st.Rate = strings.TrimSpace(u.rate.Text)
	st.Tax = strings.TrimSpace(u.tax.Text)
	st.FromDetails = strings.TrimRight(u.from.Text, "\r\n ")
	if n, ok := u.parseInvNo(); ok {
		st.NextInvoice = n
	}
}

func (u *macUI) persist() bool {
	if err := u.store.Save(); err != nil {
		dialog.ShowError(errors.New("Could not save your data:\n"+err.Error()), u.win)
		return false
	}
	return true
}

// relayout re-runs layout for the whole window after text changes that alter
// a widget's size (Fyne doesn't re-lay-out parents on its own).
func (u *macUI) relayout() {
	if c := u.win.Content(); c != nil {
		c.Refresh()
	}
}

func (u *macUI) warn(msg string) { dialog.ShowInformation(appTitle, msg, u.win) }

// ---------- entry actions ----------

func (u *macUI) addOrSave() {
	loc := strings.TrimSpace(u.loc.Text)
	if loc == "" {
		u.warn("Please enter a location.")
		return
	}
	start, ok1 := ParseClock(u.start.Text)
	end, ok2 := ParseClock(u.end.Text)
	if !ok1 || !ok2 {
		u.warn("Start and end times should look like 8:00 AM or 4:30 PM.")
		return
	}
	hours, err := ParseNum(u.hours.Text)
	if err != nil || hours <= 0 || hours > 24 {
		u.warn("Hours worked should be a number between 0 and 24 (e.g. 7.5).")
		return
	}
	km, err := ParseNum(u.km.Text)
	if err != nil || km < 0 {
		u.warn("Km driven should be a number (or left blank).")
		return
	}
	date := u.date.date
	e := Entry{ID: u.editingID, Date: date.Format(dateLayout), Location: loc, Start: start, End: end,
		Hours: round2(hours), Km: round2(km)}
	save := func() {
		u.store.Upsert(e)
		if !u.persist() {
			return
		}
		u.month = date
		u.newEntry()
		u.refreshLocations()
		u.refreshList()
	}
	if u.editingID == 0 {
		for _, x := range u.store.Entries {
			if x.Date == e.Date {
				q := fmt.Sprintf("You already have an entry on %s (%s, %s h). Add another one for the same day?",
					date.Format("Mon Jan 2"), x.Location, fmtNum(x.Hours))
				dialog.ShowConfirm(appTitle, q, func(yes bool) {
					if yes {
						save()
					}
				}, u.win)
				return
			}
		}
	}
	save()
}

func (u *macUI) deleteEntry() {
	e, ok := u.store.Get(u.editingID)
	if !ok {
		return
	}
	q := fmt.Sprintf("Delete the entry for %s at %s?", e.Time().Format("Mon Jan 2, 2006"), e.Location)
	dialog.ShowConfirm(appTitle, q, func(yes bool) {
		if !yes {
			return
		}
		u.store.Delete(e.ID)
		u.persist()
		u.newEntry()
		u.refreshLocations()
		u.refreshList()
	}, u.win)
}

func (u *macUI) exportCSV() {
	y := u.month.Year()
	_ = os.MkdirAll(u.dataDir, 0o755)
	p := filepath.Join(u.dataDir, fmt.Sprintf("WorkLog_%d.csv", y))
	g := filepath.Join(u.dataDir, fmt.Sprintf("GST_%d.csv", y))
	if err := os.WriteFile(p, u.store.YearCSV(y), 0o644); err != nil {
		dialog.ShowError(err, u.win)
		return
	}
	if err := os.WriteFile(g, u.store.GSTCSV(y), 0o644); err != nil {
		dialog.ShowError(err, u.win)
		return
	}
	openPath(p)
	openPath(g)
}

// ---------- invoices ----------

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9 _-]+`)
var leadingDigits = regexp.MustCompile(`^\s*#?\s*(\d+)`)

func (u *macUI) parseInvNo() (int, bool) {
	m := leadingDigits.FindStringSubmatch(u.invNo.Text)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil && n > 0
}

func (u *macUI) setInvNo(s string) {
	u.invGuard = true
	u.invNo.SetText(s)
	u.invGuard = false
}

func (u *macUI) refreshInvoiceList() {
	var opts []string
	for _, r := range u.store.Invoices {
		opts = append(opts, r.Label())
	}
	u.invNo.SetOptions(opts)
}

func (u *macUI) onInvNoChanged(s string) {
	if u.invGuard {
		return
	}
	// Picking a past invoice from the dropdown puts its full label in the box.
	if strings.Contains(s, "(") {
		if n, ok := u.parseInvNo(); ok {
			if _, found := u.store.FindInvoice(n); found {
				u.loadInvoiceForEdit(n)
				return
			}
		}
	}
	u.updateInvoiceUI()
}

func (u *macUI) updateInvoiceUI() {
	n, ok := u.parseInvNo()
	if u.editingInvoice != 0 && (!ok || n != u.editingInvoice) {
		u.editingInvoice = 0
	}
	_, exists := u.store.FindInvoice(n)
	switch {
	case u.editingInvoice != 0:
		u.invEdit.SetText("Cancel edit")
		u.invEdit.Show()
		u.invMake.SetText("Update invoice #" + InvoiceNo(u.editingInvoice))
	case ok && exists:
		u.invEdit.SetText("Edit invoice #" + InvoiceNo(n))
		u.invEdit.Show()
		u.invMake.SetText("Create invoice PDF")
	default:
		u.invEdit.Hide()
		u.invMake.SetText("Create invoice PDF")
	}
	u.relayout()
}

func (u *macUI) onInvEdit() {
	if u.editingInvoice != 0 {
		u.cancelInvoiceEdit()
	} else if n, ok := u.parseInvNo(); ok {
		u.loadInvoiceForEdit(n)
	}
}

func (u *macUI) loadInvoiceForEdit(n int) {
	r, ok := u.store.FindInvoice(n)
	if !ok {
		return
	}
	if u.editingInvoice == 0 {
		u.saveSettingsFromUI()
	}
	u.editingInvoice = n
	u.billTo.SetText(r.BillTo)
	u.rate.SetText(r.Rate)
	u.tax.SetText(r.Tax)
	u.from.SetText(r.FromDetails)
	if t, err := time.Parse(dateLayout, r.PeriodStart); err == nil {
		u.period.Set(t)
	}
	u.setInvNo(InvoiceNo(n))
	u.refreshPeriodPreview()
	u.updateInvoiceUI()
}

func (u *macUI) cancelInvoiceEdit() {
	u.editingInvoice = 0
	st := u.store.Settings
	u.billTo.SetText(st.BillTo)
	u.rate.SetText(st.Rate)
	u.tax.SetText(st.Tax)
	u.from.SetText(st.FromDetails)
	u.setInvNo(InvoiceNo(u.store.NextFreeInvoice()))
	u.period.Set(u.defaultPeriodStart())
	u.refreshPeriodPreview()
	u.updateInvoiceUI()
}

func (u *macUI) defaultPeriodStart() time.Time {
	if t, err := time.Parse(dateLayout, u.store.Settings.LastInvoiceEnd); err == nil {
		return t.AddDate(0, 0, 1)
	}
	return WeekStart(today()).AddDate(0, 0, -14)
}

func (u *macUI) createInvoice() {
	billTo := strings.TrimSpace(u.billTo.Text)
	rateS := strings.TrimSpace(u.rate.Text)
	taxS := strings.TrimSpace(u.tax.Text)
	from := strings.TrimRight(u.from.Text, "\r\n ")
	if billTo == "" {
		u.warn("Enter who the invoice is for in \"Bill to\".")
		return
	}
	rate, err1 := ParseNum(rateS)
	tax, err2 := ParseNum(taxS)
	no, ok := u.parseInvNo()
	if err1 != nil || err2 != nil || !ok || rate < 0 || tax < 0 {
		u.warn("Rate, GST payable % and Invoice # must be numbers (rate and GST can be blank).")
		return
	}
	editing := u.editingInvoice == no
	old, exists := u.store.FindInvoice(no)
	if exists && !editing {
		u.warn("Invoice #" + InvoiceNo(no) + " already exists.\n\nClick \"Edit invoice #" + InvoiceNo(no) +
			"\" to change it, or use a different number.")
		return
	}
	issue := today()
	if editing {
		if t, err := time.Parse(dateLayout, old.IssueDate); err == nil {
			issue = t
		}
	}
	ps := u.period.date
	inv := BuildInvoice(u.store, InvoiceParams{Number: no, IssueDate: issue, PeriodStart: ps,
		BillTo: billTo, FromDetails: from, Rate: rate, TaxPct: tax})
	dir := filepath.Join(u.dataDir, "Invoices")
	name := strings.TrimSpace(unsafeName.ReplaceAllString(strings.Split(billTo, "\n")[0], ""))
	p := filepath.Join(dir, fmt.Sprintf("Invoice %s - %s - %s.pdf", InvoiceNo(no), name, ps.Format("2006-01-02")))

	write := func() {
		_ = os.MkdirAll(dir, 0o755)
		if err := os.WriteFile(p, inv.PDF(), 0o644); err != nil {
			dialog.ShowError(errors.New("Could not save the invoice:\n"+err.Error()), u.win)
			return
		}
		if editing && old.File != "" && old.File != p {
			_ = os.Remove(old.File)
		}
		u.store.UpsertInvoice(InvoiceRecord{Number: no, IssueDate: issue.Format(dateLayout), PeriodStart: ps.Format(dateLayout),
			BillTo: billTo, FromDetails: from, Rate: rateS, Tax: taxS, File: p})
		st := &u.store.Settings
		if !editing {
			st.BillTo, st.Rate, st.Tax, st.FromDetails = billTo, rateS, taxS, from
			if pe := inv.PeriodEnd.Format(dateLayout); pe > st.LastInvoiceEnd {
				st.LastInvoiceEnd = pe
			}
		}
		st.NextInvoice = u.store.NextFreeInvoice()
		u.persist()
		u.refreshInvoiceList()
		if editing {
			u.cancelInvoiceEdit()
		} else {
			u.setInvNo(InvoiceNo(st.NextInvoice))
			u.period.Set(inv.PeriodEnd.AddDate(0, 0, 1))
			u.updateInvoiceUI()
		}
		u.refreshList() // GST total
		openPath(p)
	}
	checkFile := func() {
		if _, err := os.Stat(p); err == nil && !editing {
			dialog.ShowConfirm(appTitle, "A file with this name already exists:\n"+filepath.Base(p)+"\n\nReplace it?",
				func(yes bool) {
					if yes {
						write()
					}
				}, u.win)
			return
		}
		write()
	}
	if len(inv.Entries) == 0 {
		dialog.ShowConfirm(appTitle, "There is no work logged between "+periodText(ps, inv.PeriodEnd)+".\nCreate the invoice anyway?",
			func(yes bool) {
				if yes {
					checkFile()
				}
			}, u.win)
		return
	}
	checkFile()
}

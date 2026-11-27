//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const appTitle = "Work Log & Invoices"

// control IDs
const (
	idAdd   = 1 // IDOK, so Enter adds the entry
	idClear = 100 + iota
	idDelete
	idDate
	idLoc
	idStart
	idEnd
	idHours
	idKm
	idMonth
	idExport
	idFolder
	idList
	idBillTo
	idPeriod
	idRate
	idTax
	idInvNo
	idFrom
	idInvoice
	idInvEdit
)

var (
	pGetFocus     = user32.NewProc("GetFocus")
	pSelectObject = gdi32.NewProc("SelectObject")
)

type ui struct {
	hwnd             uintptr
	dpi              int
	font, bold, head uintptr
	ctl              map[int]uintptr
	labels           []labelSpec
	hints            map[uintptr]bool
	store            *Store
	dataDir          string
	editingID        int64
	rowIDs           []int64
	refreshing       bool
	totalsLbl        uintptr
	periodLbl        uintptr
	editingInvoice   int
	invList          []int
	brush            uintptr
}

type labelSpec struct {
	h           uintptr
	x, y, w, ht int
}

var app ui

func s(v int) int32 { return int32(v * app.dpi / 96) }

func main() {
	runtime.LockOSThread()
	pSetProcessDPIAware.Call()
	enableVisualStyles()
	icc := INITCOMMONCONTROLSEX{DwICC: ICC_LISTVIEW_CLASSES | ICC_DATE_CLASSES | ICC_STANDARD_CLASSES}
	icc.DwSize = uint32(unsafe.Sizeof(icc))
	pInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))

	docs := documentsDir()
	if docs == "" {
		exe, _ := os.Executable()
		docs = filepath.Dir(exe)
	}
	app.dataDir = filepath.Join(docs, "WorkLog")
	st, err := LoadStore(filepath.Join(app.dataDir, "worklog.json"))
	if err != nil {
		msgBox(0, err.Error()+"\n\nThe file was left untouched. Fix or move it, then reopen the app.", appTitle, MB_ICONERROR)
		return
	}
	app.store = st
	app.ctl = map[int]uintptr{}
	app.hints = map[uintptr]bool{}

	hInst, _, _ := pGetModuleHandleW.Call(0)
	hdc, _, _ := pGetDC.Call(0)
	dpi, _, _ := pGetDeviceCaps.Call(hdc, LOGPIXELSY)
	pReleaseDC.Call(0, hdc)
	app.dpi = int(dpi)
	if app.dpi < 96 {
		app.dpi = 96
	}
	app.font = mkFont(9, 400)
	app.bold = mkFont(9, 700)
	app.head = mkFont(11, 700)
	app.brush, _, _ = pGetSysColorBrush.Call(COLOR_WINDOW)

	cursor, _, _ := pLoadCursorW.Call(0, IDC_ARROW)
	icon, _, _ := pLoadIconW.Call(hInst, 1)
	if icon == 0 {
		icon, _, _ = pLoadIconW.Call(0, IDI_APPLICATION)
	}
	wc := WNDCLASSEXW{
		LpfnWndProc:   syscall.NewCallback(wndProc),
		HInstance:     hInst,
		HCursor:       cursor,
		HIcon:         icon,
		HIconSm:       icon,
		HbrBackground: COLOR_WINDOW + 1,
		LpszClassName: u16("SymytryWorkLog"),
	}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := pCreateWindowExW.Call(WS_EX_CONTROLPARENT, uintptr(unsafe.Pointer(wc.LpszClassName)),
		uintptr(unsafe.Pointer(u16(appTitle))), WS_OVERLAPPEDWINDOW|WS_CLIPCHILDREN,
		0x80000000, 0x80000000, uintptr(s(1080)), uintptr(s(700)), 0, 0, hInst, 0)
	app.hwnd = hwnd
	buildControls()
	layout()
	loadInitialState()
	pShowWindow.Call(hwnd, SW_SHOW)
	pUpdateWindow.Call(hwnd)
	pSetFocus.Call(app.ctl[idLoc])

	var m MSG
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if d, _, _ := pIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(&m))); d != 0 {
			continue
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// enableVisualStyles activates a Common Controls v6 manifest at runtime so the
// app gets modern Windows controls without an embedded resource.
func enableVisualStyles() {
	const manifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
<dependency><dependentAssembly><assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/></dependentAssembly></dependency>
</assembly>`
	p := filepath.Join(os.TempDir(), "SymytryWorkLog.manifest")
	if os.WriteFile(p, []byte(manifest), 0o644) != nil {
		return
	}
	ctx := ACTCTXW{LpSource: u16(p)}
	ctx.CbSize = uint32(unsafe.Sizeof(ctx))
	h, _, _ := pCreateActCtxW.Call(uintptr(unsafe.Pointer(&ctx)))
	if h == ^uintptr(0) {
		return
	}
	var cookie uintptr
	pActivateActCtx.Call(h, uintptr(unsafe.Pointer(&cookie)))
}

func mkFont(pt, weight int) uintptr {
	h, _, _ := pCreateFontW.Call(uintptr(-int32(pt*app.dpi/72)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(u16("Segoe UI"))))
	return h
}

func create(class, text string, style, ex uintptr, id int, font uintptr) uintptr {
	h, _, _ := pCreateWindowExW.Call(ex, uintptr(unsafe.Pointer(u16(class))), uintptr(unsafe.Pointer(u16(text))),
		WS_CHILD|WS_VISIBLE|style, 0, 0, 10, 10, app.hwnd, uintptr(id), 0, 0)
	send(h, WM_SETFONT, font, 1)
	if id != 0 {
		app.ctl[id] = h
	}
	return h
}

// label places static text at a fixed spot in the left column.
func label(text string, x, y, w int, font uintptr) uintptr {
	h := create("STATIC", text, SS_LEFTNOWORDWRAP, 0, 0, font)
	app.labels = append(app.labels, labelSpec{h, x, y, w, 20})
	return h
}

// fixed positions (logical px at 96 DPI) for left-column inputs
var fixed = map[int][4]int{}

func place(id, x, y, w, h int) { fixed[id] = [4]int{x, y, w, h} }

func buildControls() {
	const lx, fx, fw = 18, 118, 220
	edit := uintptr(WS_TABSTOP | ES_AUTOHSCROLL)
	row := func(i int) int { return 44 + i*30 }

	label("Log a work day", lx, 14, 300, app.head)
	label("Date", lx, row(0)+3, 95, app.font)
	create("SysDateTimePick32", "", WS_TABSTOP, 0, idDate, app.font)
	place(idDate, fx, row(0), fw, 24)
	send(app.ctl[idDate], DTM_SETFORMATW, 0, uintptr(unsafe.Pointer(u16("ddd MMM d, yyyy"))))

	label("Location", lx, row(1)+3, 95, app.font)
	create("COMBOBOX", "", WS_TABSTOP|CBS_DROPDOWN|CBS_AUTOHSCROLL|WS_VSCROLL, 0, idLoc, app.font)
	place(idLoc, fx, row(1), fw, 240)
	send(app.ctl[idLoc], CB_SETMINVISIBLE, 12, 0)

	label("Start time", lx, row(2)+3, 95, app.font)
	create("SysDateTimePick32", "", WS_TABSTOP|DTS_TIMEFORMAT, 0, idStart, app.font)
	place(idStart, fx, row(2), 120, 24)
	send(app.ctl[idStart], DTM_SETFORMATW, 0, uintptr(unsafe.Pointer(u16("h:mm tt"))))

	label("End time", lx, row(3)+3, 95, app.font)
	create("SysDateTimePick32", "", WS_TABSTOP|DTS_TIMEFORMAT, 0, idEnd, app.font)
	place(idEnd, fx, row(3), 120, 24)
	send(app.ctl[idEnd], DTM_SETFORMATW, 0, uintptr(unsafe.Pointer(u16("h:mm tt"))))

	label("Hours worked", lx, row(4)+3, 95, app.font)
	create("EDIT", "", edit, WS_EX_CLIENTEDGE, idHours, app.font)
	place(idHours, fx, row(4), 80, 24)
	h := label("auto; edit for breaks", fx+88, row(4)+4, 132, app.font)
	app.hints[h] = true

	label("Km driven", lx, row(5)+3, 95, app.font)
	create("EDIT", "", edit, WS_EX_CLIENTEDGE, idKm, app.font)
	place(idKm, fx, row(5), 80, 24)

	create("BUTTON", "Add entry", WS_TABSTOP|BS_DEFPUSHBUTTON, 0, idAdd, app.font)
	place(idAdd, lx, row(6)+6, 120, 30)
	create("BUTTON", "Clear", WS_TABSTOP, 0, idClear, app.font)
	place(idClear, lx+128, row(6)+6, 100, 30)
	create("BUTTON", "Delete", WS_TABSTOP, 0, idDelete, app.font)
	place(idDelete, lx+236, row(6)+6, 102, 30)

	iy := 280
	label("Create an invoice", lx, iy, 300, app.head)
	irow := func(i int) int { return iy + 32 + i*30 }
	label("Bill to", lx, irow(0)+3, 95, app.font)
	create("EDIT", "", edit, WS_EX_CLIENTEDGE, idBillTo, app.font)
	place(idBillTo, fx, irow(0), fw, 24)

	label("Period start", lx, irow(1)+3, 95, app.font)
	create("SysDateTimePick32", "", WS_TABSTOP, 0, idPeriod, app.font)
	place(idPeriod, fx, irow(1), fw, 24)
	send(app.ctl[idPeriod], DTM_SETFORMATW, 0, uintptr(unsafe.Pointer(u16("ddd MMM d, yyyy"))))
	app.periodLbl = create("STATIC", "", SS_LEFT, 0, 0, app.font)
	app.labels = append(app.labels, labelSpec{app.periodLbl, fx, iy + 90, fw + 10, 20})
	app.labels[len(app.labels)-1].ht = 36
	app.hints[app.periodLbl] = true

	label("Rate ($/hr)", lx, (iy+130)+3, 95, app.font)
	create("EDIT", "", edit, WS_EX_CLIENTEDGE, idRate, app.font)
	place(idRate, fx, (iy + 130), 80, 24)
	app.hints[label("optional", fx+88, (iy+130)+4, 120, app.font)] = true

	label("GST payable %", lx, (iy+160)+3, 95, app.font)
	create("EDIT", "", edit, WS_EX_CLIENTEDGE, idTax, app.font)
	place(idTax, fx, (iy + 160), 80, 24)
	app.hints[label("tracked, not billed", fx+88, (iy+160)+4, 132, app.font)] = true

	label("Invoice #", lx, (iy+190)+3, 95, app.font)
	create("COMBOBOX", "", WS_TABSTOP|CBS_DROPDOWN|CBS_AUTOHSCROLL|WS_VSCROLL, 0, idInvNo, app.font)
	place(idInvNo, fx, (iy + 190), 80, 220)
	send(app.ctl[idInvNo], CB_SETDROPPEDWIDTH, uintptr(s(420)), 0)
	create("BUTTON", "Edit invoice", WS_TABSTOP, 0, idInvEdit, app.font)
	place(idInvEdit, fx+88, (iy + 189), 132, 26)

	label("Your name / business / address (top of invoice)", lx, (iy+222)+3, 320, app.font)
	create("EDIT", "", WS_TABSTOP|ES_MULTILINE|ES_WANTRETURN|ES_AUTOVSCROLL|WS_VSCROLL, WS_EX_CLIENTEDGE, idFrom, app.font)
	place(idFrom, lx, (iy+222)+22, 320, 60)

	create("BUTTON", "Create invoice PDF", WS_TABSTOP, 0, idInvoice, app.bold)
	place(idInvoice, lx, (iy+222)+92, 320, 32)

	// Right side
	label("Entries", 360, 14, 120, app.head)
	create("SysDateTimePick32", "", WS_TABSTOP, 0, idMonth, app.font)
	send(app.ctl[idMonth], DTM_SETFORMATW, 0, uintptr(unsafe.Pointer(u16("'Month:' MMMM yyyy"))))
	create("BUTTON", "Export year to CSV", WS_TABSTOP, 0, idExport, app.font)
	create("BUTTON", "Open data folder", WS_TABSTOP, 0, idFolder, app.font)

	lv := create("SysListView32", "", WS_TABSTOP|LVS_REPORT|LVS_SINGLESEL|LVS_SHOWSELALWAYS, WS_EX_CLIENTEDGE, idList, app.font)
	send(lv, LVM_SETEXTENDEDLISTVIEWSTYLE, 0, LVS_EX_FULLROWSELECT|LVS_EX_GRIDLINES|LVS_EX_DOUBLEBUFFER)
	cols := []struct {
		t     string
		w     int
		right bool
	}{{"Date", 110, false}, {"Location", 230, false}, {"Start", 80, false}, {"End", 80, false}, {"Hours", 70, true}, {"Km", 80, true}}
	for i, c := range cols {
		col := LVCOLUMNW{Mask: LVCF_FMT | LVCF_WIDTH | LVCF_TEXT, Cx: s(c.w), PszText: u16(c.t)}
		if c.right {
			col.Fmt = LVCFMT_RIGHT
		}
		send(lv, LVM_INSERTCOLUMNW, uintptr(i), uintptr(unsafe.Pointer(&col)))
	}
	app.totalsLbl = create("STATIC", "", SS_LEFT, 0, 0, app.bold)
}

func layout() {
	var rc RECT
	pGetClientRect.Call(app.hwnd, uintptr(unsafe.Pointer(&rc)))
	W, H := int(rc.Right)*96/app.dpi, int(rc.Bottom)*96/app.dpi
	mv := func(h uintptr, x, y, w, ht int) {
		pMoveWindow.Call(h, uintptr(s(x)), uintptr(s(y)), uintptr(s(w)), uintptr(s(ht)), 1)
	}
	for _, l := range app.labels {
		mv(l.h, l.x, l.y, l.w, l.ht)
	}
	for id, p := range fixed {
		mv(app.ctl[id], p[0], p[1], p[2], p[3])
	}
	rx := 360
	rw := W - rx - 16
	if rw < 300 {
		rw = 300
	}
	mv(app.ctl[idMonth], rx, 46, 220, 24)
	mv(app.ctl[idExport], rx+rw-290, 44, 150, 28)
	mv(app.ctl[idFolder], rx+rw-132, 44, 132, 28)
	listH := H - 84 - 78
	mv(app.ctl[idList], rx, 82, rw, listH)
	mv(app.totalsLbl, rx, 82+listH+8, rw, 66)
	// Location column absorbs extra width
	locW := rw - (110 + 80 + 80 + 70 + 80) - 26
	if locW < 120 {
		locW = 120
	}
	send(app.ctl[idList], LVM_SETCOLUMNWIDTH, 1, uintptr(s(locW)))
}

func wndProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case WM_SIZE:
		if app.ctl != nil && app.ctl[idList] != 0 {
			layout()
		}
		return 0
	case WM_GETMINMAXINFO:
		mmi := (*MINMAXINFO)(unsafe.Pointer(lp))
		mmi.MinTrackSize = POINT{s(860), s(690)}
		return 0
	case WM_CTLCOLORSTATIC:
		c, _, _ := pGetSysColor.Call(COLOR_WINDOW)
		pSetBkColor.Call(wp, c)
		if app.hints[lp] {
			g, _, _ := pGetSysColor.Call(COLOR_GRAYTEXT)
			pSetTextColor.Call(wp, g)
		}
		return app.brush
	case WM_COMMAND:
		id := int(wp & 0xFFFF)
		code := int((wp >> 16) & 0xFFFF)
		switch {
		case id == idInvNo && code == CBN_SELCHANGE:
			onInvoicePicked()
		case id == idInvNo && code == CBN_EDITCHANGE:
			updateInvoiceUI()
		case code == 0: // BN_CLICKED (or Enter)
			onCommand(id)
		}
		return 0
	case wmAfterPick:
		setText(app.ctl[idInvNo], InvoiceNo(int(wp)))
		updateInvoiceUI()
		return 0
	case WM_NOTIFY:
		return onNotify(lp)
	case WM_CLOSE:
		saveSettingsFromUI()
		_ = app.store.Save()
	case WM_DESTROY:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

// ---------- date/time helpers ----------

func getDTP(id int) time.Time {
	var st SYSTEMTIME
	send(app.ctl[id], DTM_GETSYSTEMTIME, 0, uintptr(unsafe.Pointer(&st)))
	return time.Date(int(st.Year), time.Month(st.Month), int(st.Day), int(st.Hour), int(st.Minute), 0, 0, time.UTC)
}

func setDTP(id int, t time.Time) {
	st := SYSTEMTIME{Year: uint16(t.Year()), Month: uint16(t.Month()), Day: uint16(t.Day()),
		DayOfWeek: uint16(t.Weekday()), Hour: uint16(t.Hour()), Minute: uint16(t.Minute())}
	send(app.ctl[id], DTM_SETSYSTEMTIME, GDT_VALID, uintptr(unsafe.Pointer(&st)))
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func today() time.Time {
	n := time.Now()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func setClock(id int, hhmm string) {
	t, err := time.Parse("15:04", hhmm)
	if err != nil {
		return
	}
	d := today()
	setDTP(id, time.Date(d.Year(), d.Month(), d.Day(), t.Hour(), t.Minute(), 0, 0, time.UTC))
}

func clockOf(id int) string { return getDTP(id).Format("15:04") }

// ---------- state ----------

func loadInitialState() {
	st := app.store.Settings
	setDTP(idDate, today())
	setDTP(idMonth, today())
	setText(app.ctl[idBillTo], st.BillTo)
	setText(app.ctl[idRate], st.Rate)
	setText(app.ctl[idTax], st.Tax)
	setText(app.ctl[idFrom], strings.ReplaceAll(strings.ReplaceAll(st.FromDetails, "\r\n", "\n"), "\n", "\r\n"))
	refreshInvoiceList()
	setText(app.ctl[idInvNo], InvoiceNo(app.store.NextFreeInvoice()))
	ps := WeekStart(today()).AddDate(0, 0, -14)
	if t, err := time.Parse(dateLayout, st.LastInvoiceEnd); err == nil {
		ps = t.AddDate(0, 0, 1)
	}
	setDTP(idPeriod, ps)
	newEntry()
	refreshLocations()
	refreshList()
	updateInvoiceUI()
}

func newEntry() {
	app.editingID = 0
	setText(app.ctl[idAdd], "Add entry")
	pEnableWindow.Call(app.ctl[idDelete], 0)
	start, end := "08:00", "16:00"
	es := append([]Entry(nil), app.store.Entries...)
	sortEntries(es)
	if len(es) > 0 {
		start, end = es[len(es)-1].Start, es[len(es)-1].End
	}
	setClock(idStart, start)
	setClock(idEnd, end)
	recalcHours()
	setText(app.ctl[idKm], "")
	deselectList()
}

func recalcHours() {
	h, err := HoursBetween(clockOf(idStart), clockOf(idEnd))
	if err == nil {
		setText(app.ctl[idHours], fmtNum(h))
	}
}

func loadEntry(e Entry) {
	app.editingID = e.ID
	setText(app.ctl[idAdd], "Save changes")
	pEnableWindow.Call(app.ctl[idDelete], 1)
	setDTP(idDate, e.Time())
	setText(app.ctl[idLoc], e.Location)
	setClock(idStart, e.Start)
	setClock(idEnd, e.End)
	setText(app.ctl[idHours], fmtNum(e.Hours))
	if e.Km == 0 {
		setText(app.ctl[idKm], "")
	} else {
		setText(app.ctl[idKm], fmtNum(e.Km))
	}
}

func refreshLocations() {
	cb := app.ctl[idLoc]
	cur := getText(cb)
	send(cb, CB_RESETCONTENT, 0, 0)
	for _, l := range app.store.Locations() {
		send(cb, CB_ADDSTRING, 0, uintptr(unsafe.Pointer(u16(l))))
	}
	setText(cb, cur)
}

func refreshList() {
	app.refreshing = true
	defer func() { app.refreshing = false }()
	lv := app.ctl[idList]
	send(lv, LVM_DELETEALLITEMS, 0, 0)
	m := getDTP(idMonth)
	rows, tot := app.store.MonthView(m.Year(), m.Month())
	app.rowIDs = app.rowIDs[:0]
	for i, r := range rows {
		it := LVITEMW{Mask: LVIF_TEXT, IItem: int32(i), PszText: u16(r.Cols[0])}
		send(lv, LVM_INSERTITEMW, 0, uintptr(unsafe.Pointer(&it)))
		for c := 1; c < len(r.Cols); c++ {
			sub := LVITEMW{ISubItem: int32(c), PszText: u16(r.Cols[c])}
			send(lv, LVM_SETITEMTEXTW, uintptr(i), uintptr(unsafe.Pointer(&sub)))
		}
		app.rowIDs = append(app.rowIDs, r.EntryID)
	}
	ytd := app.store.YearKm(m.Year())
	txt := fmt.Sprintf("%s total:   %d day%s   ·   %s hours   ·   %s km\r\n%d year-to-date driving:   %s km",
		m.Format("January 2006"), tot.Days, plural(tot.Days), fmtNum(tot.Hours), fmtNum(tot.Km), m.Year(), fmtNum(ytd))
	if len(rows) == 0 {
		txt = fmt.Sprintf("No entries in %s yet.\r\n%d year-to-date driving:   %s km", m.Format("January 2006"), m.Year(), fmtNum(ytd))
	}
	g := app.store.GSTSummary(m.Year())
	txt += fmt.Sprintf("\r\n%d GST payable (from %d invoice%s):   %s", m.Year(), len(g.Rows), plural(len(g.Rows)), fmtMoney(g.GST))
	setText(app.totalsLbl, txt)
	refreshPeriodPreview()
	// reselect the entry being edited
	for i, id := range app.rowIDs {
		if id != 0 && id == app.editingID {
			selectRow(i)
		}
	}
}

func selectRow(i int) {
	it := LVITEMW{StateMask: LVIS_SELECTED | LVIS_FOCUSED, State: LVIS_SELECTED | LVIS_FOCUSED}
	send(app.ctl[idList], LVM_SETITEMSTATE, uintptr(i), uintptr(unsafe.Pointer(&it)))
	send(app.ctl[idList], LVM_ENSUREVISIBLE, uintptr(i), 0)
}

func deselectList() {
	app.refreshing = true
	it := LVITEMW{StateMask: LVIS_SELECTED}
	send(app.ctl[idList], LVM_SETITEMSTATE, ^uintptr(0), uintptr(unsafe.Pointer(&it)))
	app.refreshing = false
}

func refreshPeriodPreview() {
	ps := dateOnly(getDTP(idPeriod))
	pe := PeriodEnd(ps)
	t := totalsOf(app.store.InRange(ps, pe))
	setText(app.periodLbl, fmt.Sprintf("to %s (2 weeks)\r\nLogged: %d day%s, %s hours", pe.Format("Mon Jan 2, 2006"),
		t.Days, plural(t.Days), fmtNum(t.Hours)))
}

// saveSettingsFromUI remembers the "new invoice" draft fields. While an old
// invoice is being edited the fields hold that invoice, so nothing is saved.
func saveSettingsFromUI() {
	if app.editingInvoice != 0 {
		return
	}
	st := &app.store.Settings
	st.BillTo = strings.TrimSpace(getText(app.ctl[idBillTo]))
	st.Rate = strings.TrimSpace(getText(app.ctl[idRate]))
	st.Tax = strings.TrimSpace(getText(app.ctl[idTax]))
	st.FromDetails = strings.TrimRight(getText(app.ctl[idFrom]), "\r\n ")
	if n, ok := parseInvNo(); ok {
		st.NextInvoice = n
	}
}

// ---------- events ----------

func isInvoiceControl(h uintptr) bool {
	for _, id := range []int{idBillTo, idPeriod, idRate, idTax, idInvNo, idFrom, idInvoice, idInvEdit} {
		if app.ctl[id] == h {
			return true
		}
	}
	return false
}

func onCommand(id int) {
	switch id {
	case idAdd:
		if f, _, _ := pGetFocus.Call(); isInvoiceControl(f) {
			return // Enter pressed while filling in invoice fields
		}
		addOrSave()
	case idClear:
		newEntry()
		setDTP(idDate, today())
		setText(app.ctl[idLoc], "")
		pSetFocus.Call(app.ctl[idDate])
	case idInvEdit:
		if app.editingInvoice != 0 {
			cancelInvoiceEdit()
		} else if n, ok := parseInvNo(); ok {
			loadInvoiceForEdit(n)
		}
	case idDelete:
		e, ok := app.store.Get(app.editingID)
		if !ok {
			return
		}
		q := fmt.Sprintf("Delete the entry for %s at %s?", e.Time().Format("Mon Jan 2, 2006"), e.Location)
		if msgBox(app.hwnd, q, appTitle, MB_YESNO|MB_ICONQUESTION) != IDYES {
			return
		}
		app.store.Delete(e.ID)
		persist()
		newEntry()
		refreshLocations()
		refreshList()
	case idExport:
		exportCSV()
	case idFolder:
		_ = os.MkdirAll(app.dataDir, 0o755)
		shellOpen(app.dataDir)
	case idInvoice:
		createInvoice()
	}
}

func onNotify(lp uintptr) uintptr {
	hdr := (*NMHDR)(unsafe.Pointer(lp))
	switch {
	case hdr.Code == DTN_DATETIMECHANGE:
		switch int(hdr.IdFrom) {
		case idStart, idEnd:
			recalcHours()
		case idMonth:
			refreshList()
		case idPeriod:
			refreshPeriodPreview()
		}
	case hdr.Code == LVN_ITEMCHANGED && int(hdr.IdFrom) == idList && !app.refreshing:
		nm := (*NMLISTVIEW)(unsafe.Pointer(lp))
		if nm.UChanged&LVIF_STATE != 0 && nm.UNewState&LVIS_SELECTED != 0 && nm.UOldState&LVIS_SELECTED == 0 {
			i := int(nm.IItem)
			if i >= 0 && i < len(app.rowIDs) && app.rowIDs[i] != 0 {
				if e, ok := app.store.Get(app.rowIDs[i]); ok {
					loadEntry(e)
				}
			}
		}
	case hdr.Code == NM_CUSTOMDRAW && int(hdr.IdFrom) == idList:
		cd := (*NMLVCUSTOMDRAW)(unsafe.Pointer(lp))
		switch cd.Nmcd.DwDrawStage {
		case CDDS_PREPAINT:
			return CDRF_NOTIFYITEMDRAW
		case CDDS_ITEMPREPAINT:
			i := int(cd.Nmcd.DwItemSpec)
			if i >= 0 && i < len(app.rowIDs) && app.rowIDs[i] == 0 {
				cd.ClrTextBk = 0x00F3EDE8 // light blue-grey (BGR)
				cd.ClrText = 0x00503C2A
				pSelectObject.Call(cd.Nmcd.Hdc, app.bold)
				return CDRF_NEWFONT
			}
			return 0
		}
	}
	return 0
}

const (
	NM_CUSTOMDRAW       = -12
	CDDS_PREPAINT       = 0x1
	CDDS_ITEMPREPAINT   = 0x10001
	CDRF_NEWFONT        = 0x2
	CDRF_NOTIFYITEMDRAW = 0x20
)

type NMCUSTOMDRAW struct {
	Hdr         NMHDR
	DwDrawStage uint32
	Hdc         uintptr
	Rc          RECT
	DwItemSpec  uintptr
	UItemState  uint32
	LItemlParam uintptr
}

type NMLVCUSTOMDRAW struct {
	Nmcd      NMCUSTOMDRAW
	ClrText   uint32
	ClrTextBk uint32
	ISubItem  int32
}

func persist() bool {
	if err := app.store.Save(); err != nil {
		msgBox(app.hwnd, "Could not save your data:\n"+err.Error(), appTitle, MB_ICONERROR)
		return false
	}
	return true
}

func addOrSave() {
	loc := strings.TrimSpace(getText(app.ctl[idLoc]))
	if loc == "" {
		msgBox(app.hwnd, "Please enter a location.", appTitle, MB_ICONWARNING)
		pSetFocus.Call(app.ctl[idLoc])
		return
	}
	hours, err := ParseNum(getText(app.ctl[idHours]))
	if err != nil || hours <= 0 || hours > 24 {
		msgBox(app.hwnd, "Hours worked should be a number between 0 and 24 (e.g. 7.5).", appTitle, MB_ICONWARNING)
		pSetFocus.Call(app.ctl[idHours])
		return
	}
	km, err := ParseNum(getText(app.ctl[idKm]))
	if err != nil || km < 0 {
		msgBox(app.hwnd, "Km driven should be a number (or left blank).", appTitle, MB_ICONWARNING)
		pSetFocus.Call(app.ctl[idKm])
		return
	}
	date := dateOnly(getDTP(idDate))
	e := Entry{ID: app.editingID, Date: date.Format(dateLayout), Location: loc,
		Start: clockOf(idStart), End: clockOf(idEnd), Hours: round2(hours), Km: round2(km)}

	if app.editingID == 0 {
		for _, x := range app.store.Entries {
			if x.Date == e.Date {
				q := fmt.Sprintf("You already have an entry on %s (%s, %s h). Add another one for the same day?",
					date.Format("Mon Jan 2"), x.Location, fmtNum(x.Hours))
				if msgBox(app.hwnd, q, appTitle, MB_YESNO|MB_ICONQUESTION) != IDYES {
					return
				}
				break
			}
		}
	}
	app.store.Upsert(e)
	if !persist() {
		return
	}
	setDTP(idMonth, date)
	newEntry()
	refreshLocations()
	refreshList()
	pSetFocus.Call(app.ctl[idDate])
}

func exportCSV() {
	y := getDTP(idMonth).Year()
	_ = os.MkdirAll(app.dataDir, 0o755)
	p := filepath.Join(app.dataDir, fmt.Sprintf("WorkLog_%d.csv", y))
	g := filepath.Join(app.dataDir, fmt.Sprintf("GST_%d.csv", y))
	for _, f := range []struct {
		path string
		data []byte
	}{{p, app.store.YearCSV(y)}, {g, app.store.GSTCSV(y)}} {
		if err := os.WriteFile(f.path, f.data, 0o644); err != nil {
			msgBox(app.hwnd, "Could not write "+filepath.Base(f.path)+" (is it open in Excel?):\n"+err.Error(), appTitle, MB_ICONERROR)
			return
		}
	}
	shellOpen(p)
	shellOpen(g)
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9 _-]+`)
var leadingDigits = regexp.MustCompile(`^\s*#?\s*(\d+)`)

const (
	CBN_SELCHANGE      = 1
	CBN_EDITCHANGE     = 5
	CB_GETCURSEL       = 0x0147
	CB_SETDROPPEDWIDTH = 0x0160
	SW_HIDE            = 0
	wmAfterPick        = 0x8001 // WM_APP + 1
)

var pPostMessageW = user32.NewProc("PostMessageW")

func parseInvNo() (int, bool) {
	m := leadingDigits.FindStringSubmatch(getText(app.ctl[idInvNo]))
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil && n > 0
}

func refreshInvoiceList() {
	cb := app.ctl[idInvNo]
	cur := getText(cb)
	send(cb, CB_RESETCONTENT, 0, 0)
	app.invList = app.invList[:0]
	for _, r := range app.store.Invoices {
		send(cb, CB_ADDSTRING, 0, uintptr(unsafe.Pointer(u16(r.Label()))))
		app.invList = append(app.invList, r.Number)
	}
	setText(cb, cur)
}

// updateInvoiceUI shows the Edit button when the typed number matches a saved
// invoice, and labels the create button for the current mode.
func updateInvoiceUI() {
	n, ok := parseInvNo()
	if app.editingInvoice != 0 && (!ok || n != app.editingInvoice) {
		app.editingInvoice = 0 // typed a different number: back to making a new one
	}
	edit, create := app.ctl[idInvEdit], app.ctl[idInvoice]
	switch {
	case app.editingInvoice != 0:
		setText(edit, "Cancel edit")
		pShowWindow.Call(edit, SW_SHOW)
		setText(create, "Update invoice #"+InvoiceNo(app.editingInvoice))
	case ok && func() bool { _, f := app.store.FindInvoice(n); return f }():
		setText(edit, "Edit invoice #"+InvoiceNo(n))
		pShowWindow.Call(edit, SW_SHOW)
		setText(create, "Create invoice PDF")
	default:
		pShowWindow.Call(edit, SW_HIDE)
		setText(create, "Create invoice PDF")
	}
}

func onInvoicePicked() {
	i, _, _ := pSendMessageW.Call(app.ctl[idInvNo], CB_GETCURSEL, 0, 0)
	if int(int32(i)) < 0 || int(i) >= len(app.invList) {
		return
	}
	n := app.invList[i]
	loadInvoiceForEdit(n)
	// The combo overwrites its text with the list item after this message,
	// so set the plain number afterwards.
	pPostMessageW.Call(app.hwnd, wmAfterPick, uintptr(n), 0)
}

func loadInvoiceForEdit(n int) {
	r, ok := app.store.FindInvoice(n)
	if !ok {
		return
	}
	if app.editingInvoice == 0 {
		saveSettingsFromUI() // keep the new-invoice draft so Cancel can restore it
	}
	app.editingInvoice = n
	setText(app.ctl[idBillTo], r.BillTo)
	setText(app.ctl[idRate], r.Rate)
	setText(app.ctl[idTax], r.Tax)
	setText(app.ctl[idFrom], crlf(r.FromDetails))
	if t, err := time.Parse(dateLayout, r.PeriodStart); err == nil {
		setDTP(idPeriod, t)
	}
	setText(app.ctl[idInvNo], InvoiceNo(n))
	refreshPeriodPreview()
	updateInvoiceUI()
}

func cancelInvoiceEdit() {
	app.editingInvoice = 0
	st := app.store.Settings
	setText(app.ctl[idBillTo], st.BillTo)
	setText(app.ctl[idRate], st.Rate)
	setText(app.ctl[idTax], st.Tax)
	setText(app.ctl[idFrom], crlf(st.FromDetails))
	setText(app.ctl[idInvNo], InvoiceNo(app.store.NextFreeInvoice()))
	setDTP(idPeriod, defaultPeriodStart())
	refreshPeriodPreview()
	updateInvoiceUI()
}

func crlf(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}

func defaultPeriodStart() time.Time {
	if t, err := time.Parse(dateLayout, app.store.Settings.LastInvoiceEnd); err == nil {
		return t.AddDate(0, 0, 1)
	}
	return WeekStart(today()).AddDate(0, 0, -14)
}

func createInvoice() {
	billTo := strings.TrimSpace(getText(app.ctl[idBillTo]))
	rateS := strings.TrimSpace(getText(app.ctl[idRate]))
	taxS := strings.TrimSpace(getText(app.ctl[idTax]))
	from := strings.TrimRight(getText(app.ctl[idFrom]), "\r\n ")
	if billTo == "" {
		msgBox(app.hwnd, "Enter who the invoice is for in \"Bill to\".", appTitle, MB_ICONWARNING)
		pSetFocus.Call(app.ctl[idBillTo])
		return
	}
	rate, err1 := ParseNum(rateS)
	tax, err2 := ParseNum(taxS)
	no, ok := parseInvNo()
	if err1 != nil || err2 != nil || !ok || rate < 0 || tax < 0 {
		msgBox(app.hwnd, "Rate, GST payable % and Invoice # must be numbers (rate and GST can be blank).", appTitle, MB_ICONWARNING)
		return
	}
	editing := app.editingInvoice == no
	old, exists := app.store.FindInvoice(no)
	if exists && !editing {
		msgBox(app.hwnd, "Invoice #"+InvoiceNo(no)+" already exists.\n\nClick \"Edit invoice #"+InvoiceNo(no)+
			"\" to change it, or use a different number.", appTitle, MB_ICONWARNING)
		return
	}
	issue := today()
	if editing {
		if t, err := time.Parse(dateLayout, old.IssueDate); err == nil {
			issue = t // an edited invoice keeps its original date
		}
	}
	ps := dateOnly(getDTP(idPeriod))
	inv := BuildInvoice(app.store, InvoiceParams{Number: no, IssueDate: issue, PeriodStart: ps,
		BillTo: billTo, FromDetails: from, Rate: rate, TaxPct: tax, TaxLabel: "GST"})
	if len(inv.Entries) == 0 {
		if msgBox(app.hwnd, "There is no work logged between "+periodText(ps, inv.PeriodEnd)+".\nCreate the invoice anyway?",
			appTitle, MB_YESNO|MB_ICONQUESTION) != IDYES {
			return
		}
	}
	dir := filepath.Join(app.dataDir, "Invoices")
	_ = os.MkdirAll(dir, 0o755)
	name := strings.TrimSpace(unsafeName.ReplaceAllString(strings.Split(billTo, "\n")[0], ""))
	p := filepath.Join(dir, fmt.Sprintf("Invoice %s - %s - %s.pdf", InvoiceNo(no), name, ps.Format("2006-01-02")))
	if _, err := os.Stat(p); err == nil && !editing {
		if msgBox(app.hwnd, "A file with this name already exists:\n"+filepath.Base(p)+"\n\nReplace it?",
			appTitle, MB_YESNO|MB_ICONQUESTION) != IDYES {
			return
		}
	}
	if err := os.WriteFile(p, inv.PDF(), 0o644); err != nil {
		msgBox(app.hwnd, "Could not save the invoice (is it open in another program?):\n"+err.Error(), appTitle, MB_ICONERROR)
		return
	}
	if editing && old.File != "" && !strings.EqualFold(old.File, p) {
		_ = os.Remove(old.File) // name or period changed: drop the outdated PDF
	}
	app.store.UpsertInvoice(InvoiceRecord{Number: no, IssueDate: issue.Format(dateLayout), PeriodStart: ps.Format(dateLayout),
		BillTo: billTo, FromDetails: from, Rate: rateS, Tax: taxS, File: p})

	st := &app.store.Settings
	if !editing {
		st.BillTo, st.Rate, st.Tax, st.FromDetails = billTo, rateS, taxS, from
		if pe := inv.PeriodEnd.Format(dateLayout); pe > st.LastInvoiceEnd {
			st.LastInvoiceEnd = pe
		}
	}
	st.NextInvoice = app.store.NextFreeInvoice()
	persist()
	refreshInvoiceList()
	if editing {
		cancelInvoiceEdit() // back to a fresh new invoice
	} else {
		setText(app.ctl[idInvNo], InvoiceNo(st.NextInvoice))
		setDTP(idPeriod, inv.PeriodEnd.AddDate(0, 0, 1))
		refreshPeriodPreview()
		updateInvoiceUI()
	}
	shellOpen(p)
}

package main

import (
	"fmt"
	"strings"
	"time"
)

type InvoiceParams struct {
	Number      int
	IssueDate   time.Time
	PeriodStart time.Time // inclusive; period is 14 days
	BillTo      string
	FromDetails string // multi-line
	Rate        float64
	TaxPct      float64
	TaxLabel    string
}

type Invoice struct {
	InvoiceParams
	PeriodEnd time.Time
	Entries   []Entry
	Locations []string
	Days      []string
	Totals    Totals
	Subtotal  float64
	Tax       float64
	Total     float64
}

func PeriodEnd(start time.Time) time.Time { return start.AddDate(0, 0, 13) }

func BuildInvoice(s *Store, p InvoiceParams) Invoice {
	inv := Invoice{InvoiceParams: p, PeriodEnd: PeriodEnd(p.PeriodStart)}
	inv.Entries = s.InRange(p.PeriodStart, inv.PeriodEnd)
	inv.Totals = totalsOf(inv.Entries)
	seen := map[string]bool{}
	seenDay := map[string]bool{}
	for _, e := range inv.Entries {
		k := strings.ToLower(strings.TrimSpace(e.Location))
		if !seen[k] {
			seen[k] = true
			inv.Locations = append(inv.Locations, strings.TrimSpace(e.Location))
		}
		if !seenDay[e.Date] {
			seenDay[e.Date] = true
			inv.Days = append(inv.Days, e.Time().Format("Mon Jan 2"))
		}
	}
	inv.Subtotal = round2(inv.Totals.Hours * p.Rate)
	// GST is NOT billed: it is the share of this pay the user sets aside to
	// remit. It never appears on the invoice; see gst.go.
	inv.Tax = round2(inv.Subtotal * p.TaxPct / 100)
	inv.Total = inv.Subtotal
	return inv
}

func periodText(a, b time.Time) string {
	if a.Year() == b.Year() {
		return a.Format("Jan 2") + " - " + b.Format("Jan 2, 2006")
	}
	return a.Format("Jan 2, 2006") + " - " + b.Format("Jan 2, 2006")
}

func (inv Invoice) PDF() []byte {
	d := &pdfDoc{}
	const L, R = 54.0, 558.0
	hasRate := inv.Rate > 0

	header := func(p *pdfPage) float64 {
		p.Gray(0)
		p.Text(L, 72, 26, true, "INVOICE")
		// From block (left)
		y := 100.0
		for i, line := range strings.Split(strings.ReplaceAll(inv.FromDetails, "\r", ""), "\n") {
			if strings.TrimSpace(line) == "" && i > 0 {
				continue
			}
			p.Text(L, y, 10, i == 0, line)
			y += 14
		}
		// Invoice meta (right)
		meta := [][2]string{
			{"Invoice #", InvoiceNo(inv.Number)},
			{"Date", inv.IssueDate.Format("Jan 2, 2006")},
			{"Period", periodText(inv.PeriodStart, inv.PeriodEnd)},
		}
		my := 60.0
		for _, m := range meta {
			p.Gray(0.4)
			p.TextRight(R-150, my, 9, false, m[0])
			p.Gray(0)
			p.TextRight(R, my, 10, true, m[1])
			my += 16
		}
		if y < my {
			y = my
		}
		y += 18
		p.Gray(0.4)
		p.Text(L, y, 9, true, "BILL TO")
		p.Gray(0)
		y += 15
		for _, line := range strings.Split(strings.ReplaceAll(inv.BillTo, "\r", ""), "\n") {
			p.Text(L, y, 11, false, line)
			y += 14
		}
		return y + 14
	}

	// Columns
	type col struct {
		title string
		x     float64 // left edge, or right edge when right==true
		right bool
	}
	cols := []col{{"Date", L + 6, false}, {"Location", L + 100, false}, {"Start", L + 292, false}, {"End", L + 352, false}, {"Hours", R - 80, true}}
	if hasRate {
		cols = append(cols, col{"Amount", R - 6, true})
	} else {
		cols[4].x = R - 6
	}
	tableHead := func(p *pdfPage, y float64) float64 {
		p.Gray(0.92)
		p.FillRect(L, y, R-L, 20)
		p.Gray(0)
		for _, c := range cols {
			if c.right {
				p.TextRight(c.x, y+14, 9, true, c.title)
			} else {
				p.Text(c.x, y+14, 9, true, c.title)
			}
		}
		return y + 20
	}

	p := d.NewPage()
	y := tableHead(p, header(p))
	for i, e := range inv.Entries {
		if y > pageH-200 && i < len(inv.Entries) {
			p = d.NewPage()
			y = tableHead(p, 60)
		}
		vals := []string{e.Time().Format("Mon Jan 2"), fitText(e.Location, 10, false, 186), fmtClock(e.Start), fmtClock(e.End), fmtNum(e.Hours)}
		if hasRate {
			vals = append(vals, fmtMoney(e.Hours*inv.Rate))
		}
		p.Gray(0)
		for ci, c := range cols {
			if c.right {
				p.TextRight(c.x, y+14, 10, false, vals[ci])
			} else {
				p.Text(c.x, y+14, 10, false, vals[ci])
			}
		}
		y += 20
		p.Gray(0.85)
		p.Line(L, y, R, y, 0.5)
	}
	if len(inv.Entries) == 0 {
		p.Gray(0.4)
		p.Text(L+6, y+16, 10, false, "No work logged in this period.")
		y += 22
	}

	// Summary
	y += 24
	if y > pageH-170 {
		p = d.NewPage()
		y = 60
	}
	p.Gray(0)
	sumY := y
	p.Text(L, y, 9, true, "LOCATIONS WORKED")
	y += 14
	locs := strings.Join(inv.Locations, ", ")
	if locs == "" {
		locs = "-"
	}
	for _, line := range wrapText(locs, 10, false, 270) {
		p.Text(L, y, 10, false, line)
		y += 13
	}
	y += 8
	p.Text(L, y, 9, true, fmt.Sprintf("DAYS WORKED (%d)", len(inv.Days)))
	y += 14
	days := strings.Join(inv.Days, ", ")
	if days == "" {
		days = "-"
	}
	for _, line := range wrapText(days, 10, false, 270) {
		p.Text(L, y, 10, false, line)
		y += 13
	}

	// Totals box (right)
	ty := sumY
	row := func(label, val string, bold bool) {
		p.Gray(0)
		p.TextRight(R-110, ty, 10, bold, label)
		p.TextRight(R-6, ty, 10, bold, val)
		ty += 17
	}
	row("Total hours", fmtNum(inv.Totals.Hours), !hasRate)
	if hasRate {
		row("Rate", fmtMoney(inv.Rate)+" / hr", false)
		p.Gray(0)
		p.Line(R-220, ty-8, R, ty-8, 1)
		ty += 4
		p.TextRight(R-110, ty, 12, true, "TOTAL DUE")
		p.TextRight(R-6, ty, 12, true, fmtMoney(inv.Total))
	}

	p.Gray(0.5)
	p.Text(L, pageH-40, 8, false, "Thank you!")
	return d.Bytes()
}

func wrapText(s string, size float64, bold bool, maxW float64) []string {
	var lines []string
	cur := ""
	for _, w := range strings.Fields(s) {
		try := w
		if cur != "" {
			try = cur + " " + w
		}
		if textWidth(try, size, bold) > maxW && cur != "" {
			lines = append(lines, cur)
			cur = w
		} else {
			cur = try
		}
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

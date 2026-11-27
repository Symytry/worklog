package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// GST tracking. GST is never put on an invoice. For each invoice (pay
// period) the app works out GST payable = gross pay x GST % and keeps a
// running total for the year, so it can be set aside and remitted at tax time.
// Figures are recalculated from the current log, so editing an entry or an
// invoice keeps the GST record in step.

type GSTRow struct {
	Number      int
	InvoiceDate time.Time
	PeriodStart time.Time
	PeriodEnd   time.Time
	BillTo      string
	Days        int
	Hours       float64
	Rate        float64
	Gross       float64
	Pct         float64
	GST         float64
	Net         float64
}

type GSTYear struct {
	Year                   int
	Rows                   []GSTRow
	Hours, Gross, GST, Net float64
}

// GSTSummary covers invoices dated in the given year (the invoice date
// decides the year, which is when the income is billed).
func (s *Store) GSTSummary(year int) GSTYear {
	out := GSTYear{Year: year}
	for _, r := range s.Invoices {
		issue, err := time.Parse(dateLayout, r.IssueDate)
		ps, err2 := time.Parse(dateLayout, r.PeriodStart)
		if err != nil || err2 != nil || issue.Year() != year {
			continue
		}
		rate, _ := ParseNum(r.Rate)
		pct, _ := ParseNum(r.Tax)
		inv := BuildInvoice(s, InvoiceParams{Number: r.Number, IssueDate: issue, PeriodStart: ps, Rate: rate, TaxPct: pct})
		row := GSTRow{Number: r.Number, InvoiceDate: issue, PeriodStart: ps, PeriodEnd: inv.PeriodEnd,
			BillTo: strings.TrimSpace(strings.Split(strings.ReplaceAll(r.BillTo, "\r", ""), "\n")[0]),
			Days:   inv.Totals.Days, Hours: inv.Totals.Hours, Rate: rate, Gross: inv.Subtotal, Pct: pct,
			GST: inv.Tax, Net: round2(inv.Subtotal - inv.Tax)}
		out.Rows = append(out.Rows, row)
		out.Hours += row.Hours
		out.Gross += row.Gross
		out.GST += row.GST
		out.Net += row.Net
	}
	sort.Slice(out.Rows, func(i, j int) bool {
		if !out.Rows[i].PeriodStart.Equal(out.Rows[j].PeriodStart) {
			return out.Rows[i].PeriodStart.Before(out.Rows[j].PeriodStart)
		}
		return out.Rows[i].Number < out.Rows[j].Number
	})
	out.Hours, out.Gross, out.GST, out.Net = round2(out.Hours), round2(out.Gross), round2(out.GST), round2(out.Net)
	return out
}

func money(f float64) string { return fmt.Sprintf("%.2f", round2(f)) }

func (s *Store) GSTCSV(year int) []byte {
	g := s.GSTSummary(year)
	var b strings.Builder
	b.WriteString("Invoice #,Invoice date,Pay period start,Pay period end,Bill to,Days,Hours,Rate,Gross pay,GST %,GST payable,Pay after GST\r\n")
	for _, r := range g.Rows {
		fmt.Fprintf(&b, "%s,%s,%s,%s,%s,%d,%s,%s,%s,%s,%s,%s\r\n",
			InvoiceNo(r.Number), r.InvoiceDate.Format(dateLayout), r.PeriodStart.Format(dateLayout), r.PeriodEnd.Format(dateLayout),
			csvQuote(r.BillTo), r.Days, fmtNum(r.Hours), money(r.Rate), money(r.Gross), fmtNum(r.Pct), money(r.GST), money(r.Net))
	}
	fmt.Fprintf(&b, "TOTAL %d,,,,%d invoice%s,,%s,,%s,,%s,%s\r\n", year, len(g.Rows), plural(len(g.Rows)),
		fmtNum(g.Hours), money(g.Gross), money(g.GST), money(g.Net))
	return []byte(b.String())
}

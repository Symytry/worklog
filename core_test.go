package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func d(s string) time.Time { t, _ := time.Parse(dateLayout, s); return t }

func sample(t *testing.T) *Store {
	s, err := LoadStore(filepath.Join(t.TempDir(), "w.json"))
	if err != nil {
		t.Fatal(err)
	}
	add := func(date, loc, a, b string, km float64) {
		h, _ := HoursBetween(a, b)
		s.Upsert(Entry{Date: date, Location: loc, Start: a, End: b, Hours: h, Km: km})
	}
	add("2026-10-30", "Abbotsford Clinic", "08:00", "16:30", 42) // Fri, week spans Oct/Nov
	add("2026-11-02", "Abbotsford Clinic", "08:00", "16:30", 42)
	add("2026-11-03", "Chilliwack Office", "09:00", "17:00", 61.5)
	add("2026-11-05", "Abbotsford Clinic", "08:00", "12:00", 42)
	add("2026-11-10", "Mission Site (North)", "22:00", "06:00", 30)
	add("2026-11-16", "Chilliwack Office", "09:00", "17:15", 61.5)
	return s
}

func TestCore(t *testing.T) {
	s := sample(t)
	if h, _ := HoursBetween("22:00", "06:00"); h != 8 {
		t.Fatalf("overnight %v", h)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	s2, err := LoadStore(s.path)
	if err != nil || len(s2.Entries) != 6 {
		t.Fatalf("reload %v %d", err, len(s2.Entries))
	}
	rows, tot := s.MonthView(2026, time.November)
	for _, r := range rows {
		t.Log(r.EntryID, r.Cols)
	}
	if tot.Days != 5 || tot.Hours != 36.75 || tot.Km != 237 {
		t.Fatalf("month totals %+v", tot)
	}
	if fmtMoney(1234567.5) != "$1,234,567.50" || fmtMoney(5) != "$5.00" {
		t.Fatal(fmtMoney(1234567.5))
	}
	inv := BuildInvoice(s, InvoiceParams{Number: 7, IssueDate: d("2026-11-15"), PeriodStart: d("2026-11-02"),
		BillTo: "Fraser Valley Health\nAccounts Payable", FromDetails: "Symytry\n123 Example Rd\nAbbotsford, BC",
		Rate: 45, TaxPct: 5, TaxLabel: "GST"})
	if len(inv.Entries) != 4 || inv.Totals.Hours != 28.5 || len(inv.Locations) != 3 || inv.Total != round2(28.5*45) || inv.Tax != round2(28.5*45*0.05) {
		t.Fatalf("invoice %+v", inv)
	}
	os.WriteFile("/home/claude/worklog/sample_invoice.pdf", inv.PDF(), 0o644)
	inv2 := BuildInvoice(s, InvoiceParams{Number: 8, IssueDate: d("2026-11-15"), PeriodStart: d("2026-11-02"), BillTo: "Jane Smith", FromDetails: "Symytry"})
	os.WriteFile("/home/claude/worklog/sample_invoice_norate.pdf", inv2.PDF(), 0o644)
	t.Log(string(s.YearCSV(2026)))
}

func TestInvoiceHistory(t *testing.T) {
	s := sample(t)
	if InvoiceNo(7) != "007" || InvoiceNo(1234) != "1234" {
		t.Fatal(InvoiceNo(7))
	}
	s.UpsertInvoice(InvoiceRecord{Number: 1, PeriodStart: "2026-11-02", BillTo: "Fraser Valley Health\nAP"})
	s.UpsertInvoice(InvoiceRecord{Number: 2, PeriodStart: "2026-11-16", BillTo: "Jane"})
	s.UpsertInvoice(InvoiceRecord{Number: 1, PeriodStart: "2026-11-02", BillTo: "Edited"})
	if len(s.Invoices) != 2 || s.Invoices[0].Number != 2 || s.Invoices[1].BillTo != "Edited" {
		t.Fatalf("%+v", s.Invoices)
	}
	if s.NextFreeInvoice() != 3 {
		t.Fatal(s.NextFreeInvoice())
	}
	t.Log(s.Invoices[0].Label())
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	s2, _ := LoadStore(s.path)
	if r, ok := s2.FindInvoice(1); !ok || r.BillTo != "Edited" {
		t.Fatal("reload")
	}
}

func TestGST(t *testing.T) {
	s := sample(t)
	s.Upsert(Entry{Date: "2026-12-01", Location: "Test", Start: "09:00", End: "17:00", Hours: 8})
	s.UpsertInvoice(InvoiceRecord{Number: 5, IssueDate: "2026-12-14", PeriodStart: "2026-12-01", BillTo: "Example Co", Rate: "25", Tax: "5"})
	s.UpsertInvoice(InvoiceRecord{Number: 4, IssueDate: "2026-11-16", PeriodStart: "2026-11-02", BillTo: "A, B", Rate: "45", Tax: "5"})
	s.UpsertInvoice(InvoiceRecord{Number: 1, IssueDate: "2025-12-01", PeriodStart: "2025-11-01", BillTo: "Old", Rate: "45", Tax: "5"})
	g := s.GSTSummary(2026)
	if len(g.Rows) != 2 || g.Rows[1].GST != 10 || g.Rows[1].Gross != 200 || g.Rows[1].Net != 190 {
		t.Fatalf("%+v", g.Rows)
	}
	if g.GST != round2(10+28.5*45*0.05) {
		t.Fatal(g.GST)
	}
	t.Log("\n" + string(s.GSTCSV(2026)))
	os.WriteFile("/home/claude/worklog/sample_invoice.pdf", BuildInvoice(s, InvoiceParams{Number: 5, IssueDate: d("2026-12-14"), PeriodStart: d("2026-12-01"), BillTo: "Example Co", FromDetails: "Symytry", Rate: 25, TaxPct: 5}).PDF(), 0o644)
}

func TestParseClock(t *testing.T) {
	for in, want := range map[string]string{"8": "08:00", "8:30am": "08:30", "8:30 PM": "20:30", "12:00 AM": "00:00", "12:15 pm": "12:15", "17:15": "17:15", "830": "08:30", "9:05 p.m.": "21:05"} {
		if got, ok := ParseClock(in); !ok || got != want {
			t.Errorf("%q -> %q %v", in, got, ok)
		}
	}
	for _, bad := range []string{"", "25:00", "8:75", "abc"} {
		if _, ok := ParseClock(bad); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}

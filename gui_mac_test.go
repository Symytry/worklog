//go:build darwin

package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

// TestMacUI builds the real Mac window with Fyne's software renderer (CI Macs
// have no GPU), clicks through the main flows and saves screenshots.
func TestMacUI(t *testing.T) {
	os.Setenv("WORKLOG_NO_OPEN", "1")
	dir := t.TempDir()
	b, err := os.ReadFile("testdata/worklog.json")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "worklog.json"), b, 0o644)

	a := test.NewApp()
	defer a.Quit()
	w := test.NewWindow(nil)
	u := &macUI{win: w, dataDir: dir}
	u.store, err = LoadStore(filepath.Join(dir, "worklog.json"))
	if err != nil {
		t.Fatal(err)
	}
	u.month = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	w.SetContent(u.build())
	w.Resize(fyne.NewSize(1180, 760))
	u.loadInitialState()
	u.month = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	u.refreshList()

	shot := func(name string) {
		out := os.Getenv("PREVIEW_DIR")
		if out == "" {
			return
		}
		f, err := os.Create(filepath.Join(out, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		png.Encode(f, w.Canvas().Capture())
	}
	shot("1-start.png")

	if len(u.rows) == 0 {
		t.Fatal("no rows shown for November")
	}
	if u.invNo.Text != "002" {
		t.Fatalf("next invoice = %q", u.invNo.Text)
	}

	// Add an entry
	u.date.Set(time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC))
	u.loc.SetText("Test Location")
	u.start.SetText("9:00 AM")
	u.end.SetText("5:30 PM")
	if u.hours.Text != "8.5" {
		t.Fatalf("hours auto = %q", u.hours.Text)
	}
	u.km.SetText("12")
	test.Tap(u.addBtn)
	if len(u.store.Entries) != 7 {
		t.Fatalf("entries after add = %d", len(u.store.Entries))
	}

	// Select it, edit, save
	for i, r := range u.rows {
		if r.EntryID == 7 {
			u.table.Select(widgetCell(i))
		}
	}
	if u.editingID != 7 || u.addBtn.Text != "Save changes" {
		t.Fatalf("select did not load entry: %d %q", u.editingID, u.addBtn.Text)
	}
	u.hours.SetText("8")
	test.Tap(u.addBtn)
	if e, _ := u.store.Get(7); e.Hours != 8 {
		t.Fatalf("edit not saved: %+v", e)
	}

	// Clear
	u.loc.SetText("x")
	test.Tap(u.clearBtn)
	if u.loc.Text != "" || u.editingID != 0 {
		t.Fatal("clear failed")
	}

	// Create invoice 002 for Nov 16-29
	u.period.Set(time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC))
	test.Tap(u.invMake)
	if _, ok := u.store.FindInvoice(2); !ok {
		t.Fatal("invoice 2 not recorded")
	}
	if u.invNo.Text != "003" {
		t.Fatalf("next invoice after create = %q", u.invNo.Text)
	}
	pdfs, _ := filepath.Glob(filepath.Join(dir, "Invoices", "*.pdf"))
	if len(pdfs) != 1 {
		t.Fatalf("pdfs = %v", pdfs)
	}

	// Typing an existing number shows Edit; editing loads it
	u.invNo.SetText("001")
	if !u.invEdit.Visible() {
		t.Fatal("edit button hidden for existing invoice")
	}
	test.Tap(u.invEdit)
	if u.editingInvoice != 1 || u.invMake.Text != "Update invoice #001" {
		t.Fatalf("edit mode: %d %q", u.editingInvoice, u.invMake.Text)
	}
	shot("2-editing-invoice.png")
	test.Tap(u.invEdit) // cancel
	if u.editingInvoice != 0 || u.invNo.Text != "003" {
		t.Fatalf("cancel: %d %q", u.editingInvoice, u.invNo.Text)
	}

	// GST total line shows both invoices
	if g := u.store.GSTSummary(2026); len(g.Rows) != 2 || g.GST <= 0 {
		t.Fatalf("gst %+v", g)
	}
	shot("3-after.png")
}

func widgetCell(row int) widget.TableCellID { return widget.TableCellID{Row: row, Col: 0} }

# Work Log & Invoices

Log work days (date, location, start/end, hours, km), see weekly and monthly
totals, create 2-week invoice PDFs, and track GST payable per invoice.

* Windows: `WorkLog-windows.zip` → `WorkLog.exe`
* Mac (Apple Silicon and Intel): `WorkLog-mac.zip` → `Work Log.app`

Download both from the **Releases → Latest build** page.

Data lives in `Documents/WorkLog/` (`worklog.json`, `Invoices/`, CSV exports).
The file format is the same on both systems, so `worklog.json` can be moved
between a PC and a Mac.

Shared logic: `data.go`, `invoice.go`, `gst.go`, `pdf.go`.
Windows UI: `gui_windows.go` (native Win32, no dependencies).
Mac UI: `gui_mac.go` (Fyne).

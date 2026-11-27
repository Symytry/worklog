package main

import (
	"bytes"
	"fmt"
	"strings"
)

// A tiny PDF writer: Letter pages, Helvetica / Helvetica-Bold, text, lines and
// filled rectangles. Coordinates are points from the TOP-left corner.

const pageW, pageH = 612.0, 792.0

type pdfPage struct{ buf bytes.Buffer }

type pdfDoc struct{ pages []*pdfPage }

func (d *pdfDoc) NewPage() *pdfPage {
	p := &pdfPage{}
	d.pages = append(d.pages, p)
	return p
}

func winAnsi(s string) []byte {
	repl := map[rune]byte{'–': '-', '—': '-', '‘': '\'', '’': '\'', '“': '"', '”': '"', '…': '.', '€': 0x80}
	var out []byte
	for _, r := range s {
		switch {
		case r < 256 && r >= 32:
			out = append(out, byte(r))
		case repl[r] != 0:
			out = append(out, repl[r])
		case r == '\t':
			out = append(out, ' ')
		default:
			out = append(out, '?')
		}
	}
	return out
}

func textWidth(s string, size float64, bold bool) float64 {
	w := &helvWidths
	if bold {
		w = &helvBoldWidths
	}
	total := 0
	for _, c := range winAnsi(s) {
		total += w[c]
	}
	return float64(total) * size / 1000
}

// fitText truncates s with "..." so it fits in maxW.
func fitText(s string, size float64, bold bool, maxW float64) string {
	if textWidth(s, size, bold) <= maxW {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && textWidth(string(r)+"...", size, bold) > maxW {
		r = r[:len(r)-1]
	}
	return string(r) + "..."
}

func pdfEscape(b []byte) string {
	var sb strings.Builder
	for _, c := range b {
		switch c {
		case '(', ')', '\\':
			sb.WriteByte('\\')
			sb.WriteByte(c)
		default:
			if c >= 128 {
				fmt.Fprintf(&sb, "\\%03o", c)
			} else {
				sb.WriteByte(c)
			}
		}
	}
	return sb.String()
}

func (p *pdfPage) Text(x, y, size float64, bold bool, s string) {
	font := "F1"
	if bold {
		font = "F2"
	}
	fmt.Fprintf(&p.buf, "BT /%s %.2f Tf %.2f %.2f Td (%s) Tj ET\n", font, size, x, pageH-y, pdfEscape(winAnsi(s)))
}

func (p *pdfPage) TextRight(xRight, y, size float64, bold bool, s string) {
	p.Text(xRight-textWidth(s, size, bold), y, size, bold, s)
}

func (p *pdfPage) Gray(g float64) { fmt.Fprintf(&p.buf, "%.3f g %.3f G\n", g, g) }

func (p *pdfPage) Line(x1, y1, x2, y2, width float64) {
	fmt.Fprintf(&p.buf, "%.2f w %.2f %.2f m %.2f %.2f l S\n", width, x1, pageH-y1, x2, pageH-y2)
}

func (p *pdfPage) FillRect(x, y, w, h float64) {
	fmt.Fprintf(&p.buf, "%.2f %.2f %.2f %.2f re f\n", x, pageH-y-h, w, h)
}

func (d *pdfDoc) Bytes() []byte {
	var out bytes.Buffer
	var offsets []int
	obj := func(body string) {
		offsets = append(offsets, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	out.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	n := len(d.pages)
	// 1 catalog, 2 pages, 3 F1, 4 F2, then page i = 5+2i, content = 6+2i
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	var kids []string
	for i := 0; i < n; i++ {
		kids = append(kids, fmt.Sprintf("%d 0 R", 5+2*i))
	}
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), n))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	for i, p := range d.pages {
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> /Contents %d 0 R >>",
			pageW, pageH, 6+2*i))
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", p.buf.Len(), p.buf.String()))
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return out.Bytes()
}

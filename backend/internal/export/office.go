// Package export writes minimal, standards-conformant Office Open XML and
// MS Project (MSPDI) files with the standard library only.
package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"regexp"
	"strings"
	"time"
)

func esc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func zipFiles(files [][2]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		w, _ := zw.Create(f[0])
		_, _ = w.Write([]byte(f[1]))
	}
	_ = zw.Close()
	return buf.Bytes()
}

// ---------- Excel ----------

func colName(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

// XLSX writes a single-sheet workbook. Header row is bold; numbers stay numeric.
// Formula is a spreadsheet formula written without the leading "=", such as
// "SUM(B2:B9)". Excel calculates it when the file is opened.
type Formula string

func XLSX(sheet string, header []string, rows [][]any) []byte {
	var sd strings.Builder
	writeRow := func(r int, cells []any, style int) {
		fmt.Fprintf(&sd, `<row r="%d">`, r)
		for c, v := range cells {
			ref := fmt.Sprintf("%s%d", colName(c), r)
			switch x := v.(type) {
			case int:
				fmt.Fprintf(&sd, `<c r="%s" s="%d"><v>%d</v></c>`, ref, style, x)
			case float64:
				fmt.Fprintf(&sd, `<c r="%s" s="%d"><v>%g</v></c>`, ref, style, x)
			case Formula:
				fmt.Fprintf(&sd, `<c r="%s" s="%d"><f>%s</f></c>`, ref, style, esc(string(x)))
			case nil:
				fmt.Fprintf(&sd, `<c r="%s" s="%d"/>`, ref, style)
			default:
				fmt.Fprintf(&sd, `<c r="%s" t="inlineStr" s="%d"><is><t xml:space="preserve">%s</t></is></c>`, ref, style, esc(fmt.Sprint(x)))
			}
		}
		sd.WriteString(`</row>`)
	}
	hdr := make([]any, len(header))
	for i, h := range header {
		hdr[i] = h
	}
	writeRow(1, hdr, 1)
	for i, r := range rows {
		writeRow(i+2, r, 0)
	}
	var cols strings.Builder
	for i := range header {
		fmt.Fprintf(&cols, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, i+1, i+1, 22)
	}
	sheetXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><cols>` + cols.String() + `</cols><sheetData>` + sd.String() + `</sheetData></worksheet>`
	return zipFiles([][2]string{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/></Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="` + esc(sheet) + `" sheetId="1" r:id="rId1"/></sheets><calcPr fullCalcOnLoad="1"/></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`},
		{"xl/styles.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border/></borders><cellStyleXfs count="1"><xf/></cellStyleXfs><cellXfs count="2"><xf fontId="0"/><xf fontId="1" applyFont="1"/></cellXfs></styleSheet>`},
		{"xl/worksheets/sheet1.xml", sheetXML},
	})
}

// ---------- Word ----------

type Para struct {
	Text    string // supports **bold** and [n] superscript footnote markers
	Heading int    // 0 body, 1 title, 2 section
	Bullet  bool
}

var runSplit = regexp.MustCompile(`(\*\*.+?\*\*|\[\d+\])`)

func runs(text string, size int, bold bool) string {
	var sb strings.Builder
	idx := runSplit.FindAllStringIndex(text, -1)
	pos := 0
	emit := func(t string, b, sup bool) {
		if t == "" {
			return
		}
		sb.WriteString(`<w:r><w:rPr>`)
		if b || bold {
			sb.WriteString(`<w:b/>`)
		}
		if sup {
			sb.WriteString(`<w:vertAlign w:val="superscript"/><w:color w:val="0E7C86"/>`)
		}
		fmt.Fprintf(&sb, `<w:sz w:val="%d"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r>`, size, esc(t))
	}
	for _, ix := range idx {
		emit(text[pos:ix[0]], false, false)
		tok := text[ix[0]:ix[1]]
		if strings.HasPrefix(tok, "**") {
			emit(strings.Trim(tok, "*"), true, false)
		} else {
			emit(tok, false, true)
		}
		pos = ix[1]
	}
	emit(text[pos:], false, false)
	return sb.String()
}

// DOCX writes a Word document from paragraphs.
func DOCX(paras []Para) []byte {
	var body strings.Builder
	for _, p := range paras {
		size, bold, spacing := 22, false, `<w:spacing w:after="120"/>`
		switch p.Heading {
		case 1:
			size, bold, spacing = 40, false, `<w:spacing w:after="200"/>`
		case 2:
			size, bold, spacing = 26, true, `<w:spacing w:before="280" w:after="100"/>`
		}
		text := strings.ReplaceAll(strings.ReplaceAll(p.Text, "_", ""), "\n", " ")
		ind := ""
		if p.Bullet {
			ind = `<w:ind w:left="360" w:hanging="240"/>`
			text = "• " + text
		}
		fmt.Fprintf(&body, `<w:p><w:pPr>%s%s</w:pPr>%s</w:p>`, spacing, ind, runs(text, size, bold))
	}
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body.String() +
		`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:right="1300" w:bottom="1440" w:left="1300" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr></w:body></w:document>`
	return zipFiles([][2]string{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`},
		{"word/document.xml", doc},
	})
}

// ---------- MS Project (MSPDI XML) ----------

type PTask struct {
	Name      string
	StartWeek int
	Weeks     int
	Outline   int
	Milestone bool
	Notes     string
}

func MSPDI(title string, start time.Time, tasks []PTask) []byte {
	var sb strings.Builder
	fmt.Fprintf(&sb, `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Project xmlns="http://schemas.microsoft.com/project"><Name>%s</Name><Title>%s</Title><StartDate>%s</StartDate><Tasks>`,
		esc(title), esc(title), start.Format("2006-01-02T08:00:00"))
	for i, t := range tasks {
		s := start.AddDate(0, 0, 7*t.StartWeek)
		f := s.AddDate(0, 0, 7*t.Weeks)
		hours := t.Weeks * 40
		ms := 0
		if t.Milestone {
			ms, hours, f = 1, 0, s
		}
		fmt.Fprintf(&sb, `<Task><UID>%d</UID><ID>%d</ID><Name>%s</Name><OutlineLevel>%d</OutlineLevel><Start>%s</Start><Finish>%s</Finish><Duration>PT%dH0M0S</Duration><Milestone>%d</Milestone><Notes>%s</Notes></Task>`,
			i+1, i+1, esc(t.Name), t.Outline, s.Format("2006-01-02T08:00:00"), f.Format("2006-01-02T17:00:00"), hours, ms, esc(t.Notes))
	}
	sb.WriteString(`</Tasks></Project>`)
	return []byte(sb.String())
}

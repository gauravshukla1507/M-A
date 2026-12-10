package ingest

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// File is one extracted, text-normalised evidence item.
type File struct {
	Name   string // display name (archive members keep their path)
	Text   string
	Note   string // conversion note, e.g. "converted from AWS Config JSON"
	Status string // "" ok | failed
	Reason string
}

const maxArchiveMembers = 200

// Extract turns an uploaded file into text evidence. Office files are unzipped
// and their XML read; PDFs get best-effort text extraction (no OCR in the MVP);
// ZIP archives are expanded member by member with paths preserved (FR-06).
func Extract(name string, b []byte) []File {
	ext := strings.ToLower(path.Ext(name))
	switch ext {
	case ".zip":
		return extractZip(name, b)
	case ".docx":
		t, err := docxText(b)
		return []File{fileOr(name, t, err, "converted from Word")}
	case ".pptx":
		t, err := pptxText(b)
		return []File{fileOr(name, t, err, "converted from PowerPoint (one page anchor per slide)")}
	case ".xlsx":
		t, err := xlsxCSV(b)
		f := fileOr(name, t, err, "converted from Excel (first worksheet)")
		f.Name = strings.TrimSuffix(name, path.Ext(name)) + ".xlsx.csv"
		return []File{f}
	case ".pdf":
		t := pdfText(b)
		if strings.TrimSpace(pageMarker.ReplaceAllString(t, "")) == "" {
			return []File{{Name: name, Status: "failed", Reason: "no extractable text — scanned PDFs need OCR, which is not available in the MVP"}}
		}
		return []File{{Name: name, Text: t, Note: "text extracted from PDF (one page anchor per content stream)"}}
	case ".png", ".jpg", ".jpeg", ".gif", ".tif", ".tiff", ".bmp", ".webp":
		return []File{{Name: name, Status: "failed", Reason: "image received — OCR is not available in the MVP, so it cannot be cited yet"}}
	case ".doc", ".xls", ".ppt":
		return []File{{Name: name, Status: "failed", Reason: "legacy binary Office format — save as .docx/.xlsx/.pptx"}}
	}
	if bytes.IndexByte(b[:min(len(b), 4096)], 0) >= 0 {
		return []File{{Name: name, Status: "failed", Reason: "unsupported binary format"}}
	}
	text := string(b)
	if csvText, note, ok := NormalizeCloud(text); ok {
		return []File{{Name: name + ".csv", Text: csvText, Note: note}}
	}
	return []File{{Name: name, Text: text}}
}

func fileOr(name, text string, err error, note string) File {
	if err != nil {
		return File{Name: name, Status: "failed", Reason: err.Error()}
	}
	if strings.TrimSpace(text) == "" {
		return File{Name: name, Status: "failed", Reason: "no text found in document"}
	}
	return File{Name: name, Text: text, Note: note}
}

func extractZip(name string, b []byte) []File {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return []File{{Name: name, Status: "failed", Reason: "unreadable ZIP archive"}}
	}
	var out []File
	for i, f := range zr.File {
		if f.FileInfo().IsDir() || strings.HasPrefix(path.Base(f.Name), ".") || strings.Contains(f.Name, "__MACOSX") {
			continue
		}
		if i >= maxArchiveMembers {
			out = append(out, File{Name: name, Status: "failed", Reason: fmt.Sprintf("archive truncated at %d members", maxArchiveMembers)})
			break
		}
		if f.UncompressedSize64 > 50<<20 {
			out = append(out, File{Name: name + "/" + f.Name, Status: "failed", Reason: "member larger than 50 MB"})
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		mb, _ := io.ReadAll(io.LimitReader(rc, 50<<20))
		rc.Close()
		for _, x := range Extract(f.Name, mb) {
			x.Name = name + "/" + x.Name
			out = append(out, x)
		}
	}
	return out
}

func zipMember(zr *zip.Reader, name string) ([]byte, error) {
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(io.LimitReader(rc, 100<<20))
		}
	}
	return nil, fmt.Errorf("%s not found", name)
}

// xmlText walks an OOXML part, emitting text for textTag and a newline at each paraTag end.
func xmlText(b []byte, textTag, paraTag string) string {
	dec := xml.NewDecoder(bytes.NewReader(b))
	var sb strings.Builder
	in := false
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == textTag {
				in = true
			}
			if t.Name.Local == "tab" {
				sb.WriteString("\t")
			}
		case xml.EndElement:
			if t.Name.Local == textTag {
				in = false
			}
			if t.Name.Local == paraTag {
				sb.WriteString("\n")
			}
		case xml.CharData:
			if in {
				sb.Write(t)
			}
		}
	}
	return sb.String()
}

func docxText(b []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", fmt.Errorf("unreadable .docx")
	}
	x, err := zipMember(zr, "word/document.xml")
	if err != nil {
		return "", fmt.Errorf("not a Word document")
	}
	return xmlText(x, "t", "p"), nil
}

var slideNum = regexp.MustCompile(`ppt/slides/slide(\d+)\.xml$`)

func pptxText(b []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", fmt.Errorf("unreadable .pptx")
	}
	type slide struct {
		n    int
		name string
	}
	var slides []slide
	for _, f := range zr.File {
		if m := slideNum.FindStringSubmatch(f.Name); m != nil {
			n, _ := strconv.Atoi(m[1])
			slides = append(slides, slide{n, f.Name})
		}
	}
	sort.Slice(slides, func(i, j int) bool { return slides[i].n < slides[j].n })
	var sb strings.Builder
	for _, s := range slides {
		x, _ := zipMember(zr, s.name)
		fmt.Fprintf(&sb, "[p.%d] %s\n", s.n, xmlText(x, "t", "p"))
	}
	return sb.String(), nil
}

func xlsxCSV(b []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", fmt.Errorf("unreadable .xlsx")
	}
	var shared []string
	if ss, err := zipMember(zr, "xl/sharedStrings.xml"); err == nil {
		var sst struct {
			SI []struct {
				T string `xml:"t"`
				R []struct {
					T string `xml:"t"`
				} `xml:"r"`
			} `xml:"si"`
		}
		_ = xml.Unmarshal(ss, &sst)
		for _, si := range sst.SI {
			t := si.T
			for _, r := range si.R {
				t += r.T
			}
			shared = append(shared, t)
		}
	}
	sheet, err := zipMember(zr, "xl/worksheets/sheet1.xml")
	if err != nil {
		return "", fmt.Errorf("no worksheet found")
	}
	var ws struct {
		Rows []struct {
			C []struct {
				R  string `xml:"r,attr"`
				T  string `xml:"t,attr"`
				V  string `xml:"v"`
				IS struct {
					T string `xml:"t"`
				} `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal(sheet, &ws); err != nil {
		return "", fmt.Errorf("unreadable worksheet")
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	for _, row := range ws.Rows {
		var rec []string
		for _, c := range row.C {
			col := colIndex(c.R)
			for len(rec) < col {
				rec = append(rec, "")
			}
			v := c.V
			switch c.T {
			case "s":
				if i, err := strconv.Atoi(c.V); err == nil && i < len(shared) {
					v = shared[i]
				}
			case "inlineStr":
				v = c.IS.T
			}
			rec = append(rec, v)
		}
		_ = w.Write(rec)
	}
	w.Flush()
	return buf.String(), nil
}

func colIndex(ref string) int {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		n = n*26 + int(r-'A'+1)
	}
	if n == 0 {
		return 0
	}
	return n - 1
}

// ---------- PDF (best effort, no OCR) ----------

var (
	pdfStream = regexp.MustCompile(`(?s)<<(.*?)>>\s*stream\r?\n`)
	pdfTj     = regexp.MustCompile(`(?s)\((.*?[^\\])\)\s*Tj|\[(.*?)\]\s*TJ`)
	pdfStr    = regexp.MustCompile(`(?s)\((.*?[^\\])\)`)
)

func pdfText(b []byte) string {
	var pages []string
	for _, loc := range pdfStream.FindAllSubmatchIndex(b, -1) {
		dict := string(b[loc[2]:loc[3]])
		start := loc[1]
		end := bytes.Index(b[start:], []byte("endstream"))
		if end < 0 {
			continue
		}
		data := b[start : start+end]
		if strings.Contains(dict, "/FlateDecode") {
			r, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				continue
			}
			data, _ = io.ReadAll(io.LimitReader(r, 20<<20))
			r.Close()
		} else if strings.Contains(dict, "/Filter") {
			continue // images and other encodings
		}
		if !bytes.Contains(data, []byte("BT")) {
			continue
		}
		var sb strings.Builder
		for _, m := range pdfTj.FindAllSubmatch(data, -1) {
			if m[1] != nil {
				sb.WriteString(pdfUnescape(string(m[1])))
			} else {
				for _, s := range pdfStr.FindAllSubmatch(m[2], -1) {
					sb.WriteString(pdfUnescape(string(s[1])))
				}
			}
			sb.WriteString(" ")
		}
		if t := strings.TrimSpace(sb.String()); t != "" {
			pages = append(pages, t)
		}
	}
	var out strings.Builder
	for i, p := range pages {
		fmt.Fprintf(&out, "[p.%d] %s\n", i+1, p)
	}
	return out.String()
}

func pdfUnescape(s string) string {
	r := strings.NewReplacer(`\(`, "(", `\)`, ")", `\\`, `\`, `\n`, "\n", `\r`, "", `\t`, " ")
	return r.Replace(s)
}

// ---------- native cloud inventories → normalised CSV (FR-09) ----------

const cloudHeader = "resource_id,type,region,system,public,encrypted,logging,pii,monthly_cost_usd"

type cloudRow struct{ id, typ, region, system, public, encrypted, logging, pii, cost string }

func writeCloud(rows []cloudRow) string {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write(strings.Split(cloudHeader, ","))
	for _, r := range rows {
		_ = w.Write([]string{r.id, r.typ, r.region, r.system, r.public, r.encrypted, r.logging, r.pii, r.cost})
	}
	w.Flush()
	return buf.String()
}

func str(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}

func tagMap(v any) map[string]string {
	out := map[string]string{}
	switch t := v.(type) {
	case map[string]any:
		for k, x := range t {
			out[strings.ToLower(k)] = str(x)
		}
	case []any: // AWS style [{key,value}]
		for _, it := range t {
			if m, ok := it.(map[string]any); ok {
				out[strings.ToLower(str(m["key"])+str(m["Key"]))] = str(m["value"]) + str(m["Value"])
			}
		}
	}
	return out
}

func boolish(v any, def string) string {
	switch s := strings.ToLower(str(v)); s {
	case "true", "false":
		return s
	case "enabled":
		return "true"
	case "disabled":
		return "false"
	}
	return def
}

// NormalizeCloud converts AWS Config, Azure Resource Graph or Terraform state JSON
// into the normalised inventory CSV the agents consume.
func NormalizeCloud(text string) (string, string, bool) {
	t := strings.TrimSpace(text)
	if !strings.HasPrefix(t, "{") && !strings.HasPrefix(t, "[") {
		return "", "", false
	}
	var doc any
	if json.Unmarshal([]byte(t), &doc) != nil {
		return "", "", false
	}
	obj, _ := doc.(map[string]any)
	var rows []cloudRow
	// AWS Config
	if items, ok := obj["configurationItems"].([]any); ok {
		for _, it := range items {
			m, _ := it.(map[string]any)
			cfg, _ := m["configuration"].(map[string]any)
			tags := tagMap(m["tags"])
			rows = append(rows, cloudRow{id: str(m["resourceId"]), typ: str(m["resourceType"]), region: str(m["awsRegion"]), system: tags["system"],
				public: boolish(cfg["publiclyAccessible"], "false"), encrypted: boolish(cfg["storageEncrypted"], "true"), logging: boolish(cfg["loggingEnabled"], "true"),
				pii: boolish(tags["pii"], "false"), cost: tags["monthly_cost_usd"]})
		}
		return writeCloud(rows), "converted from AWS Config JSON", len(rows) > 0
	}
	// Azure Resource Graph: {"data":[...]} or [...]
	var az []any
	if d, ok := obj["data"].([]any); ok {
		az = d
	} else if a, ok := doc.([]any); ok {
		az = a
	}
	if len(az) > 0 {
		if m0, _ := az[0].(map[string]any); m0 != nil && m0["location"] != nil {
			for _, it := range az {
				m, _ := it.(map[string]any)
				props, _ := m["properties"].(map[string]any)
				tags := tagMap(m["tags"])
				pub := "false"
				if strings.EqualFold(str(props["publicNetworkAccess"]), "Enabled") || str(props["allowBlobPublicAccess"]) == "true" {
					pub = "true"
				}
				rows = append(rows, cloudRow{id: path.Base(str(m["id"])), typ: str(m["type"]), region: str(m["location"]), system: tags["system"], public: pub,
					encrypted: boolish(props["encryptionEnabled"], "true"), logging: boolish(props["diagnosticsEnabled"], "true"), pii: boolish(tags["pii"], "false"), cost: tags["monthly_cost_usd"]})
			}
			return writeCloud(rows), "converted from Azure Resource Graph JSON", true
		}
	}
	// Terraform state
	if res, ok := obj["resources"].([]any); ok && obj["terraform_version"] != nil {
		for _, it := range res {
			m, _ := it.(map[string]any)
			insts, _ := m["instances"].([]any)
			for _, in := range insts {
				im, _ := in.(map[string]any)
				a, _ := im["attributes"].(map[string]any)
				tags := tagMap(a["tags"])
				region := str(a["region"])
				if region == "" {
					if az := str(a["availability_zone"]); len(az) > 1 {
						region = az[:len(az)-1]
					}
				}
				if region == "" {
					region = str(a["location"])
				}
				rows = append(rows, cloudRow{id: str(a["id"]), typ: str(m["type"]), region: region, system: tags["system"],
					public: boolish(a["publicly_accessible"], "false"), encrypted: boolish(a["storage_encrypted"], "true"), logging: "true", pii: boolish(tags["pii"], "false"), cost: tags["monthly_cost_usd"]})
			}
		}
		return writeCloud(rows), "converted from Terraform state", len(rows) > 0
	}
	return "", "", false
}

// ---------- SCA / SAST scanner exports (FR-08) ----------

type ScanRow struct {
	Tool, Type, ID, Severity, Component, License, System, Title, Anchor string
}

// ParseScan reads common scanner CSV exports (columns are matched loosely).
func ParseScan(content string) []ScanRow {
	var out []ScanRow
	for i, m := range CSVMaps(content) {
		pick := func(keys ...string) string {
			for _, k := range keys {
				if v := m[k]; v != "" {
					return v
				}
			}
			return ""
		}
		r := ScanRow{Tool: pick("tool", "scanner"), Type: strings.ToLower(pick("type", "category")), ID: pick("cve", "id", "rule", "rule_id", "vulnerability"),
			Severity: strings.ToLower(pick("severity", "risk")), Component: pick("component", "package", "library", "file"), License: pick("license", "licence"),
			System: pick("system", "application", "project"), Title: pick("title", "message", "description"), Anchor: fmt.Sprintf("row %d", i+2)}
		if r.Type == "" {
			if strings.HasPrefix(strings.ToUpper(r.ID), "CVE") || r.License != "" {
				r.Type = "sca"
			} else {
				r.Type = "sast"
			}
		}
		out = append(out, r)
	}
	return out
}

package ingest

import (
	"math/big"
	"regexp"
	"strings"
)

// Personal-data redaction on ingest. It removes identifiers a deal team does
// not need for technology diligence: email addresses, phone numbers, national
// ID numbers (US SSN, UK National Insurance), bank account numbers (IBAN, with
// the mod-97 check), payment card numbers (with the Luhn check) and dates of
// birth. It does not find names or free-text descriptions of people, so it
// lowers exposure; it is not an anonymiser.

var (
	reEmail = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	rePhone = regexp.MustCompile(`(?:\+\d{1,3}[\s.-]?)(?:\(?\d{1,4}\)?[\s.-]?){2,5}\d{2,4}|\(\d{3}\)\s?\d{3}[\s.-]\d{4}|\b\d{3}[.-]\d{3}[.-]\d{4}\b`)
	reSSN   = regexp.MustCompile(`\b\d{3}-\d{2}-\d{4}\b`)
	reNINO  = regexp.MustCompile(`\b[A-CEGHJ-PR-TW-Z][A-CEGHJ-NPR-TW-Z]\s?\d{2}\s?\d{2}\s?\d{2}\s?[A-D]\b`)
	reIBAN  = regexp.MustCompile(`\b[A-Z]{2}\d{2}(?:\s?[A-Z0-9]{4}){2,7}(?:\s?[A-Z0-9]{1,4})?\b`)
	reCard  = regexp.MustCompile(`\b(?:\d{4}[ -]){3}\d{4}\b|\b\d{4}[ -]\d{6}[ -]\d{5}\b|\b\d{15,16}\b`)
	reDOB   = regexp.MustCompile(`(?i)\b(date of birth|d\.o\.b\.?|dob|born(?: on)?)(\s*[:\-]?\s*)(\d{1,4}[/.-]\d{1,2}[/.-]\d{1,4}|\d{1,2}\s+[A-Za-z]{3,9}\s+\d{4}|[A-Za-z]{3,9}\s+\d{1,2},?\s+\d{4})`)
)

// machineKinds are structured system outputs; only email addresses are
// redacted there, because their numbers are IDs, versions and counts.
var machineKinds = map[string]bool{"sbom": true, "repo_metadata": true, "cloud_inventory": true, "ci_config": true, "iac": true, "scan": true, "cmdb": true}

// RedactPII returns the text with personal data replaced by [REDACTED:TYPE]
// markers, and how many of each type it removed.
func RedactPII(kind, text string) (string, map[string]int) {
	counts := map[string]int{}
	sub := func(re *regexp.Regexp, typ string, valid func(string) bool) {
		text = re.ReplaceAllStringFunc(text, func(m string) string {
			if valid != nil && !valid(m) {
				return m
			}
			counts[typ]++
			return "[REDACTED:" + typ + "]"
		})
	}
	sub(reEmail, "EMAIL", nil)
	if !machineKinds[kind] {
		text = reDOB.ReplaceAllStringFunc(text, func(m string) string {
			p := reDOB.FindStringSubmatch(m)
			counts["DATE_OF_BIRTH"]++
			return p[1] + p[2] + "[REDACTED:DATE_OF_BIRTH]"
		})
		sub(reIBAN, "IBAN", ibanValid)
		sub(reCard, "CARD", luhnValid)
		sub(reSSN, "NATIONAL_ID", nil)
		sub(reNINO, "NATIONAL_ID", nil)
		sub(rePhone, "PHONE", func(m string) bool { return digits(m) >= 9 })
	}
	if len(counts) == 0 {
		return text, nil
	}
	return text, counts
}

func digits(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

func luhnValid(s string) bool {
	var ds []int
	for _, r := range s {
		if r >= '0' && r <= '9' {
			ds = append(ds, int(r-'0'))
		}
	}
	if len(ds) < 13 || len(ds) > 19 {
		return false
	}
	sum := 0
	for i := len(ds) - 1; i >= 0; i-- {
		d := ds[i]
		if (len(ds)-1-i)%2 == 1 {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return sum%10 == 0
}

func ibanValid(s string) bool {
	s = strings.ReplaceAll(s, " ", "")
	if len(s) < 15 || len(s) > 34 {
		return false
	}
	re := s[4:] + s[:4]
	var b strings.Builder
	for _, r := range re {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteString(big.NewInt(int64(r - 'A' + 10)).String())
		default:
			return false
		}
	}
	n, ok := new(big.Int).SetString(b.String(), 10)
	return ok && new(big.Int).Mod(n, big.NewInt(97)).Int64() == 1
}

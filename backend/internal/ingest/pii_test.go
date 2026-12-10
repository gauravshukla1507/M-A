package ingest

import (
	"strings"
	"testing"
)

func TestRedactPII(t *testing.T) {
	in := `Contact jane.doe@target.example or +44 20 7946 0958. SSN 123-45-6789, NI AB 12 34 56 C.
Card 4111 1111 1111 1111 (valid) and 4111 1111 1111 1112 (not a card). IBAN GB82 WEST 1234 5698 7654 32.
Date of birth: 14/03/1981. Release 2024-03-14 shipped 3 services.`
	out, n := RedactPII("contract", in)
	for _, leak := range []string{"jane.doe@", "7946", "123-45-6789", "AB 12 34 56 C", "4111 1111 1111 1111", "GB82", "14/03/1981"} {
		if strings.Contains(out, leak) {
			t.Errorf("%q survived redaction:\n%s", leak, out)
		}
	}
	for _, keep := range []string{"4111 1111 1111 1112", "2024-03-14", "3 services", "Date of birth: [REDACTED:DATE_OF_BIRTH]"} {
		if !strings.Contains(out, keep) {
			t.Errorf("%q should be kept:\n%s", keep, out)
		}
	}
	if n["EMAIL"] != 1 || n["CARD"] != 1 || n["IBAN"] != 1 || n["NATIONAL_ID"] != 2 || n["PHONE"] != 1 || n["DATE_OF_BIRTH"] != 1 {
		t.Errorf("counts = %v", n)
	}
	// machine output keeps its numbers; only emails go
	sb := `{"components":[{"name":"x","version":"4111111111111111","author":"dev@vendor.example"}]}`
	out, n = RedactPII("sbom", sb)
	if !strings.Contains(out, "4111111111111111") || strings.Contains(out, "dev@vendor") || len(n) != 1 {
		t.Errorf("sbom: %s %v", out, n)
	}
}

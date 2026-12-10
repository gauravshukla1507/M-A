package objstore

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Vectors from the AWS documentation, "Signature Calculations for the
// Authorization Header" (S3), with the example credentials published there.
func TestSigV4MatchesAWSExamples(t *testing.T) {
	s := &S3{Endpoint: "https://s3.amazonaws.com", Region: "us-east-1", Bucket: "examplebucket",
		AccessKey: "AKIAIOSFODNN7EXAMPLE", SecretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"}
	at := time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name string
		q    url.Values
		want string
	}{
		{"GET Bucket Lifecycle", url.Values{"lifecycle": {""}}, "fea454ca298b7da1c68078a5d1bdbfbbe0d65c699e0f91ac7a200a0136783543"},
		{"GET Bucket (List Objects)", url.Values{"max-keys": {"2"}, "prefix": {"J"}}, "34b48302e7b5fa45bde8084f4b7868a86f0a534bc59db6670ed5711ef69dc6f7"},
	} {
		u, _ := s.url("", c.q)
		req, _ := http.NewRequest(http.MethodGet, u.String(), nil)
		s.sign(req, u, nil, at)
		got := req.Header.Get("Authorization")
		if !strings.HasSuffix(got, "Signature="+c.want) {
			t.Errorf("%s: %s", c.name, got)
		}
	}
}

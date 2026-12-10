package objstore

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"
)

func exercise(t *testing.T, s Store) {
	t.Helper()
	ctx := context.Background()
	if err := s.Put(ctx, "backups/a b+c.snap", []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(ctx, "backups/b.snap", []byte("two")); err != nil {
		t.Fatal(err)
	}
	_ = s.Put(ctx, "other/x", []byte("3"))
	b, err := s.Get(ctx, "backups/a b+c.snap")
	if err != nil || string(b) != "one" {
		t.Fatalf("get: %q %v", b, err)
	}
	list, err := s.List(ctx, "backups/")
	if err != nil || len(list) != 2 || list[0].Size != 3 {
		t.Fatalf("list: %+v %v", list, err)
	}
	if err := s.Delete(ctx, "backups/b.snap"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, "backups/b.snap"); err != ErrNotFound {
		t.Fatalf("deleted object: %v", err)
	}
	if err := s.Put(ctx, "../escape", []byte("x")); err == nil {
		t.Fatal("key with .. accepted")
	}
}

func TestDir(t *testing.T) {
	d, _ := NewDir(t.TempDir())
	exercise(t, d)
}

// TestS3 runs against a real S3-compatible service when one is configured, e.g.
//
//	docker run -d -p 9000:9000 -e MINIO_ROOT_USER=accreta -e MINIO_ROOT_PASSWORD=accreta-secret minio/minio server /data
//	ACCRETA_TEST_S3_ENDPOINT=http://localhost:9000 ACCRETA_TEST_S3_KEY=accreta ACCRETA_TEST_S3_SECRET=accreta-secret go test ./internal/objstore
func TestS3(t *testing.T) {
	ep := os.Getenv("ACCRETA_TEST_S3_ENDPOINT")
	if ep == "" {
		t.Skip("set ACCRETA_TEST_S3_ENDPOINT to run against MinIO or S3")
	}
	s := &S3{Endpoint: ep, Region: "us-east-1", Bucket: "accreta-test-" + time.Now().Format("150405"), AccessKey: os.Getenv("ACCRETA_TEST_S3_KEY"),
		SecretKey: os.Getenv("ACCRETA_TEST_S3_SECRET"), PathStyle: true, HTTP: &http.Client{Timeout: 30 * time.Second}}
	resp, err := s.do(context.Background(), http.MethodPut, "", nil, nil) // create the bucket
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		t.Fatalf("create bucket: %s", resp.Status)
	}
	exercise(t, s)
	bad := *s
	bad.SecretKey = "wrong"
	if err := bad.Put(context.Background(), "backups/x", []byte("x")); err == nil {
		t.Fatal("wrong secret accepted: signing is not being checked")
	}
}

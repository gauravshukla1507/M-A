package pgstore

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

// Runs when ACCRETA_TEST_DATABASE_URL points at a disposable PostgreSQL, e.g.
//
//	docker run -d -p 55432:5432 -e POSTGRES_PASSWORD=accreta postgres:16
//	ACCRETA_TEST_DATABASE_URL=postgres://postgres:accreta@localhost:55432/postgres?sslmode=disable go test ./internal/pgstore
func TestSnapshotsAndKeysInPostgres(t *testing.T) {
	dsn := os.Getenv("ACCRETA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set ACCRETA_TEST_DATABASE_URL to run against PostgreSQL")
	}
	t.Setenv("ACCRETA_MASTER_KEY", "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f")
	ctx := context.Background()
	db, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, _ = db.pool.Exec(ctx, `DELETE FROM accreta_blob WHERE name IN ('t-snapshot','t-keys')`)
	snap, keys := db.Blob("t-snapshot"), db.Blob("t-keys")

	s := store.NewWithBackends(snap, keys)
	s.Write(func(st *store.State) {
		st.Deals["orion"] = &store.DealData{Deal: &domain.Deal{ID: "orion", Codename: "ORION"}, Evidence: []*domain.Evidence{{ID: "EV-1"}}}
		st.Order = append(st.Order, "orion")
		st.Raw["EV-1"] = "confidential architecture text"
	})
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	var raw []byte
	if err := db.pool.QueryRow(ctx, `SELECT body FROM accreta_blob WHERE name = 't-snapshot'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 || containsBytes(raw, "confidential architecture") {
		t.Fatal("the database holds deal text in the clear")
	}
	_ = s.Flush()
	if seq, _, _, err := snap.Info(ctx); err != nil || seq != 2 {
		t.Fatalf("seq %d %v", seq, err)
	}

	s2 := store.NewWithBackends(snap, keys)
	if ok, err := s2.LoadChecked(); !ok || err != nil {
		t.Fatalf("load from postgres: %v %v", ok, err)
	}
	s2.Read(func(st *store.State) {
		if st.Raw["EV-1"] != "confidential architecture text" {
			t.Fatal("state not restored from postgres")
		}
	})
	// keys can sit elsewhere: a snapshot without its key store opens nothing
	s3 := store.NewWithBackends(snap, store.FileBackend{Path: filepath.Join(t.TempDir(), "empty.keys")})
	if _, err := s3.LoadChecked(); err != nil {
		t.Fatal(err)
	}
	if got := s3.ShreddedOnLoad(); len(got) != 1 {
		t.Fatalf("without its keys the deal must not open: %v", got)
	}
}

func containsBytes(b []byte, s string) bool {
	return len(s) > 0 && len(b) >= len(s) && string(b) != "" && (func() bool {
		for i := 0; i+len(s) <= len(b); i++ {
			if string(b[i:i+len(s)]) == s {
				return true
			}
		}
		return false
	})()
}

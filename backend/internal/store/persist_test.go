package store

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/zensar/accreta/internal/domain"
)

const testKey = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

func addDeal(s *Store, id, secret string) {
	s.Write(func(st *State) {
		st.Deals[id] = &DealData{Deal: &domain.Deal{ID: id, Codename: id}, Evidence: []*domain.Evidence{{ID: "EV-" + id}}}
		st.Order = append(st.Order, id)
		st.Raw["EV-"+id] = secret
	})
}

func TestKeysLiveApartAndShreddingReachesBackups(t *testing.T) {
	t.Setenv("ACCRETA_MASTER_KEY", testKey)
	p := filepath.Join(t.TempDir(), "state.json")
	s := New(p)
	addDeal(s, "orion", "orion secret text")
	addDeal(s, "lumen", "lumen secret text")
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	backup, _ := s.Snapshot()
	if bytes.Contains(backup, []byte("wrappedDek")) || bytes.Contains(backup, []byte("secret text")) {
		t.Fatal("snapshot carries wrapped keys or plain text")
	}

	// a second process with the same master key reads the file and its key store
	s2 := New(p)
	if ok, err := s2.LoadChecked(); !ok || err != nil {
		t.Fatalf("reload: %v %v", ok, err)
	}
	s2.Read(func(st *State) {
		if st.Raw["EV-orion"] != "orion secret text" {
			t.Fatal("deal data not restored")
		}
	})

	// rotation keeps old versions: a backup taken before it still restores
	s2.RotateDEKs()
	if err := s2.Restore(backup); err != nil || len(s2.ShreddedOnLoad()) != 0 {
		t.Fatalf("restore after rotation: %v %v", err, s2.ShreddedOnLoad())
	}

	// crypto-shred ORION: the earlier backup no longer yields it
	s2.Write(func(st *State) { delete(st.Deals, "orion"); delete(st.Raw, "EV-orion") })
	s2.DestroyKey("orion")
	if err := s2.Flush(); err != nil {
		t.Fatal(err)
	}
	s3 := New(p)
	if _, err := s3.LoadChecked(); err != nil {
		t.Fatal(err)
	}
	if err := s3.Restore(backup); err != nil {
		t.Fatal(err)
	}
	if got := s3.ShreddedOnLoad(); len(got) != 1 || got[0] != "orion" {
		t.Fatalf("shredded on restore = %v", got)
	}
	s3.Read(func(st *State) {
		if st.Deals["orion"] != nil || st.Raw["EV-orion"] != "" || st.Raw["EV-lumen"] != "lumen secret text" {
			t.Fatal("restore should keep LUMEN and leave ORION out")
		}
		for _, id := range st.Order {
			if id == "orion" {
				t.Fatal("shredded deal still in the deal order")
			}
		}
	})
}

func TestMemoryStoreSnapshotsCarryTheirKeys(t *testing.T) {
	t.Setenv("ACCRETA_MASTER_KEY", testKey)
	s := New("")
	addDeal(s, "atlas", "atlas text")
	b, _ := s.Snapshot()
	if !bytes.Contains(b, []byte("wrappedDek")) {
		t.Fatal("without a key store the snapshot must carry its wrapped key")
	}
	s2 := New("")
	if err := s2.Restore(b); err != nil {
		t.Fatal(err)
	}
}

func TestLegacySnapshotWithEmbeddedKeysMigrates(t *testing.T) {
	t.Setenv("ACCRETA_MASTER_KEY", testKey)
	mem := New("")
	addDeal(mem, "orion", "legacy text")
	legacy, _ := mem.Snapshot() // embedded wrapped key, as older builds wrote
	p := filepath.Join(t.TempDir(), "state.json")
	if err := (FileBackend{Path: p}).Save(nil, legacy); err != nil { //nolint:staticcheck
		t.Fatal(err)
	}
	s := New(p)
	if ok, err := s.LoadChecked(); !ok || err != nil {
		t.Fatalf("legacy load: %v %v", ok, err)
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	s2 := New(p)
	if ok, err := s2.LoadChecked(); !ok || err != nil {
		t.Fatalf("migrated load: %v %v", ok, err)
	}
	s2.Read(func(st *State) {
		if st.Raw["EV-orion"] != "legacy text" {
			t.Fatal("migration lost data")
		}
	})
}

package ops

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/objstore"
	"github.com/zensar/accreta/internal/store"
)

func TestBackupPruneRestoreAndRotation(t *testing.T) {
	t.Setenv("ACCRETA_MASTER_KEY", "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f")
	ctx := context.Background()
	dir := t.TempDir()
	s := store.New(filepath.Join(dir, "state.json"))
	s.Write(func(st *store.State) {
		st.Deals["orion"] = &store.DealData{Deal: &domain.Deal{ID: "orion", Codename: "ORION"}}
		st.Order = append(st.Order, "orion")
	})
	bk, _ := objstore.NewDir(filepath.Join(dir, "backups"))
	o := &Ops{S: s, Backup: bk, Cfg: Config{BackupRetention: 30 * 24 * time.Hour, RotateEvery: 24 * time.Hour}}

	// an expired backup from 40 days ago is pruned by the next backup
	old := backupPrefix + "accreta-" + time.Now().UTC().AddDate(0, 0, -40).Format("20060102T150405.000Z") + ".snap"
	_ = bk.Put(ctx, old, []byte("x"))
	first, err := o.BackupNow(ctx, "test")
	if err != nil {
		t.Fatal(err)
	}
	list, _ := o.Backups(ctx)
	if len(list) != 1 || list[0].Key != first.Key {
		t.Fatalf("backups after prune: %v", list)
	}

	// change state, then restore the backup
	s.Write(func(st *store.State) { st.Deals["orion"].Deal.Codename = "CHANGED" })
	safety, err := o.Restore(ctx, first.Key, "Sam")
	if err != nil {
		t.Fatal(err)
	}
	s.Read(func(st *store.State) {
		if st.Deals["orion"].Deal.Codename != "ORION" {
			t.Fatal("restore did not bring back the backed-up state")
		}
		last := st.Audit[len(st.Audit)-1]
		if last.Action != "backup.restored" || !strings.Contains(last.Detail, safety) {
			t.Fatalf("restore not audited: %+v", last)
		}
	})
	if _, err := o.Restore(ctx, "../state.json", "Sam"); err == nil {
		t.Fatal("restore accepted a key outside the backup prefix")
	}

	// rotation: nothing is due on fresh keys
	if n := o.RotateIfDue("test"); n != 0 {
		t.Fatalf("rotated fresh keys: %d", n)
	}
	o.Cfg.RotateEvery = time.Nanosecond
	before := s.KeyInfo().Keys["orion"].Fingerprint
	if n := o.RotateIfDue("test"); n != 1 || s.KeyInfo().Keys["orion"].Fingerprint == before {
		t.Fatalf("due rotation did not happen: %d", n)
	}
	// the backup taken before rotation still restores
	if _, err := o.Restore(ctx, first.Key, "Sam"); err != nil {
		t.Fatalf("restore after rotation: %v", err)
	}
}

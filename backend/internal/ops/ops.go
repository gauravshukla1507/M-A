// Package ops runs the platform's housekeeping: scheduled backups of sealed
// snapshots to object storage, retention of those backups, restore, and
// scheduled rotation of per-deal data keys.
package ops

import (
	"context"
	"fmt"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zensar/accreta/internal/objstore"
	"github.com/zensar/accreta/internal/store"
)

const backupPrefix = "backups/"

// Config comes from the environment; zero values switch a job off.
type Config struct {
	BackupEvery     time.Duration // ACCRETA_BACKUP_INTERVAL, e.g. 6h
	BackupRetention time.Duration // ACCRETA_BACKUP_RETENTION_DAYS (default 30)
	RotateEvery     time.Duration // ACCRETA_KEY_ROTATION_DAYS
}

func ConfigFromEnv() Config {
	c := Config{BackupRetention: 30 * 24 * time.Hour}
	if d, err := time.ParseDuration(os.Getenv("ACCRETA_BACKUP_INTERVAL")); err == nil && d >= time.Minute {
		c.BackupEvery = d
	}
	if n, err := strconv.Atoi(os.Getenv("ACCRETA_BACKUP_RETENTION_DAYS")); err == nil && n >= 1 {
		c.BackupRetention = time.Duration(n) * 24 * time.Hour
	}
	if n, err := strconv.Atoi(os.Getenv("ACCRETA_KEY_ROTATION_DAYS")); err == nil && n >= 1 {
		c.RotateEvery = time.Duration(n) * 24 * time.Hour
	}
	return c
}

// BackupStoreFromEnv picks S3 when S3_BUCKET is set, else ACCRETA_BACKUP_DIR, else none.
func BackupStoreFromEnv() (objstore.Store, error) {
	if s := objstore.S3FromEnv(); s != nil {
		return s, nil
	}
	if dir := strings.TrimSpace(os.Getenv("ACCRETA_BACKUP_DIR")); dir != "" {
		return objstore.NewDir(dir)
	}
	return nil, nil
}

type Ops struct {
	S      *store.Store
	Backup objstore.Store // nil: backups off
	Cfg    Config
	mu     sync.Mutex
	last   Status
}

type Status struct {
	BackupTarget    string     `json:"backupTarget"`
	BackupEvery     string     `json:"backupEvery"`
	RetentionDays   int        `json:"retentionDays"`
	LastBackup      string     `json:"lastBackup,omitempty"`
	LastBackupAt    *time.Time `json:"lastBackupAt,omitempty"`
	LastError       string     `json:"lastError,omitempty"`
	RotateEveryDays int        `json:"rotateEveryDays"`
	LastRotation    *time.Time `json:"lastRotation,omitempty"`
	Persistence     string     `json:"persistence"`
}

func (o *Ops) Status() Status {
	o.mu.Lock()
	st := o.last
	o.mu.Unlock()
	st.Persistence = o.S.BackendName()
	st.RetentionDays = int(o.Cfg.BackupRetention / (24 * time.Hour))
	st.RotateEveryDays = int(o.Cfg.RotateEvery / (24 * time.Hour))
	if o.Backup != nil {
		st.BackupTarget = o.Backup.Name()
	}
	if o.Cfg.BackupEvery > 0 {
		st.BackupEvery = o.Cfg.BackupEvery.String()
	}
	return st
}

// Run starts the schedulers; it returns when ctx ends.
func (o *Ops) Run(ctx context.Context) {
	if o.Backup != nil && o.Cfg.BackupEvery > 0 {
		go o.every(ctx, o.Cfg.BackupEvery, func() {
			if _, err := o.BackupNow(ctx, "system (schedule)"); err != nil {
				log.Printf("backup: %v", err)
			}
		})
	}
	if o.Cfg.RotateEvery > 0 {
		go o.every(ctx, time.Hour, func() { o.RotateIfDue("system (schedule)") })
	}
	<-ctx.Done()
}

func (o *Ops) every(ctx context.Context, d time.Duration, fn func()) {
	t := time.NewTicker(d)
	defer t.Stop()
	fn()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			fn()
		}
	}
}

// BackupNow writes the sealed snapshot to the backup store and prunes
// backups older than the retention period.
func (o *Ops) BackupNow(ctx context.Context, by string) (*objstore.Object, error) {
	if o.Backup == nil {
		return nil, fmt.Errorf("backups are off: set ACCRETA_BACKUP_DIR or S3_BUCKET")
	}
	b, err := o.S.Snapshot()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	key := backupPrefix + "accreta-" + now.Format("20060102T150405.000Z") + ".snap"
	err = o.Backup.Put(ctx, key, b)
	o.mu.Lock()
	if err != nil {
		o.last.LastError = now.Format(time.RFC3339) + ": " + err.Error()
	} else {
		o.last.LastBackup, o.last.LastBackupAt, o.last.LastError = key, &now, ""
	}
	o.mu.Unlock()
	if err != nil {
		return nil, err
	}
	pruned := o.prune(ctx, now)
	o.S.Write(func(st *store.State) {
		o.S.AuditLocked(st, by, "system", "backup.created", "", key, fmt.Sprintf("%d bytes to %s; %d expired backups deleted", len(b), o.Backup.Name(), pruned))
	})
	return &objstore.Object{Key: key, Size: int64(len(b)), Modified: now}, nil
}

func (o *Ops) prune(ctx context.Context, now time.Time) int {
	list, err := o.Backup.List(ctx, backupPrefix)
	if err != nil {
		return 0
	}
	n := 0
	for _, x := range list {
		if t, ok := backupTime(x.Key); ok && now.Sub(t) > o.Cfg.BackupRetention {
			if o.Backup.Delete(ctx, x.Key) == nil {
				n++
			}
		}
	}
	return n
}

func backupTime(key string) (time.Time, bool) {
	s := strings.TrimSuffix(strings.TrimPrefix(key, backupPrefix+"accreta-"), ".snap")
	t, err := time.Parse("20060102T150405.000Z", s)
	return t, err == nil
}

// Backups lists backups, newest first.
func (o *Ops) Backups(ctx context.Context) ([]objstore.Object, error) {
	if o.Backup == nil {
		return []objstore.Object{}, nil
	}
	list, err := o.Backup.List(ctx, backupPrefix)
	if err != nil {
		return nil, err
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Key > list[j].Key })
	if list == nil {
		list = []objstore.Object{}
	}
	return list, nil
}

// Restore replaces the live state with a backup. A safety backup of the
// current state is taken first, so a restore can itself be undone.
func (o *Ops) Restore(ctx context.Context, key, by string) (string, error) {
	if o.Backup == nil {
		return "", fmt.Errorf("backups are off")
	}
	if !strings.HasPrefix(key, backupPrefix) {
		return "", fmt.Errorf("not a backup key: %s", key)
	}
	b, err := o.Backup.Get(ctx, key)
	if err != nil {
		return "", err
	}
	safety, err := o.BackupNow(ctx, by+" (before restore)")
	if err != nil {
		return "", fmt.Errorf("could not take a safety backup first, nothing restored: %w", err)
	}
	if err := o.S.Restore(b); err != nil {
		return "", fmt.Errorf("backup cannot be opened with this server's master key: %w", err)
	}
	o.S.Write(func(st *store.State) {
		o.S.AuditLocked(st, by, "user", "backup.restored", "", key, "state replaced from "+key+"; the state before the restore is in "+safety.Key)
	})
	if err := o.S.Flush(); err != nil {
		log.Printf("restore: saving restored state: %v", err)
	}
	return safety.Key, nil
}

// RotateIfDue issues new data keys when the oldest is past the rotation age.
func (o *Ops) RotateIfDue(by string) int {
	if o.Cfg.RotateEvery <= 0 {
		return 0
	}
	ki := o.S.KeyInfo()
	due := false
	for _, k := range ki.Keys {
		if time.Since(k.RotatedAt) >= o.Cfg.RotateEvery {
			due = true
		}
	}
	if !due {
		return 0
	}
	n := o.S.RotateDEKs()
	now := time.Now().UTC()
	o.mu.Lock()
	o.last.LastRotation = &now
	o.mu.Unlock()
	o.S.Write(func(st *store.State) {
		o.S.AuditLocked(st, by, "system", "keys.rotated", "", "", fmt.Sprintf("%d deal keys rotated on schedule (every %d days)", n, int(o.Cfg.RotateEvery/(24*time.Hour))))
	})
	return n
}

// Command server runs the Accreta API.
//
// Environment:
//
//	PORT                 listen port (default 8080)
//	DATA_FILE            optional JSON snapshot path for persistence across restarts (keys go to DATA_FILE.keys)
//	DATABASE_URL         PostgreSQL URL: snapshots (and keys, unless ACCRETA_KEYS_DATABASE_URL is set) go there instead of DATA_FILE
//	ACCRETA_KEYS_DATABASE_URL  optional separate PostgreSQL for wrapped deal keys
//	ACCRETA_BACKUP_DIR or S3_BUCKET (+ S3_REGION, S3_ENDPOINT, S3_ACCESS_KEY_ID, S3_SECRET_ACCESS_KEY, S3_PATH_STYLE)
//	                     where backups of sealed snapshots go; ACCRETA_BACKUP_INTERVAL (e.g. 6h), ACCRETA_BACKUP_RETENTION_DAYS (30)
//	ACCRETA_KEY_ROTATION_DAYS  rotate per-deal data keys on this schedule
//	AGENT_STEP_DELAY_MS  pacing between agent steps so the UI shows live progress (default 700)
//	CORS_ORIGINS         comma-separated allowed origins (default *)
//	ANTHROPIC_API_KEY    optional: route mandate parsing and Deal Q&A to a hosted model
//	ACCRETA_MODEL        optional model override (default claude-sonnet-5-5)
//	ACCRETA_MASTER_KEY   32-byte hex/base64 master key: per-deal envelope encryption of snapshots
//	AUTH_MODE            demo (persona switcher, local evaluation only) | local (email + password) | oidc
//	ACCRETA_SEED_PASSWORD  AUTH_MODE=local: initial password for users that have none (otherwise random, printed once)
//	ACCRETA_ENV          production refuses demo identity mode and requires ACCRETA_REGION
//	ACCRETA_REGION       region this server stores data in (eu, us, uk, ...); deals pinned elsewhere refuse new evidence
//	ACCRETA_MODEL_REGION region the hosted model processes requests in; pinned deals use the model only if it matches
//	ACCRETA_ALLOW_EPHEMERAL_KEYS  true allows DATA_FILE without a master key (throwaway demos)
//	OIDC_ISSUER, OIDC_CLIENT_ID, OIDC_CLIENT_SECRET, OIDC_REDIRECT_URL, OIDC_REQUIRE_MFA, OIDC_AUTO_PROVISION_ROLE
//	SESSION_SECRET       ≥32 bytes for signing session cookies
//	SCIM_TOKEN           bearer token for /scim/v2/Users provisioning
//	NOTIFY_WEBHOOK_URL   Teams/Slack-compatible incoming webhook for gates and SLA reminders
//	PUBLIC_APP_URL       link added to notifications
//	VDR_SYNC_ROOT        VDR export drop folder (one sub-folder per deal ID); VDR_SYNC_INTERVAL (default 60s)
//	GITHUB_API_URL       GitHub API base (default https://api.github.com; set for GitHub Enterprise)
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/api"
	"github.com/zensar/accreta/internal/auth"
	"github.com/zensar/accreta/internal/connectors"
	"github.com/zensar/accreta/internal/llm"
	"github.com/zensar/accreta/internal/ops"
	"github.com/zensar/accreta/internal/pgstore"
	"github.com/zensar/accreta/internal/seed"
	"github.com/zensar/accreta/internal/store"
)

func main() {
	port := env("PORT", "8080")
	delayMS, _ := strconv.Atoi(env("AGENT_STEP_DELAY_MS", "700"))

	st, where := openStore()
	model := llm.New()
	eng := agents.New(st, model, time.Duration(delayMS)*time.Millisecond)

	production := strings.EqualFold(os.Getenv("ACCRETA_ENV"), "production")
	if where != "" && st.EphemeralKeys() && os.Getenv("ACCRETA_ALLOW_EPHEMERAL_KEYS") != "true" {
		log.Fatal("Persistence is configured but ACCRETA_MASTER_KEY is not: the snapshot could never be decrypted after a restart. " +
			"Set a 32-byte ACCRETA_MASTER_KEY (or ACCRETA_ALLOW_EPHEMERAL_KEYS=true for throwaway demos).")
	}
	loaded, lerr := st.LoadChecked()
	if lerr != nil {
		log.Fatalf("cannot open the snapshot in %s (%v). Refusing to start rather than overwrite it with demo data — check ACCRETA_MASTER_KEY.", where, lerr)
	}
	if loaded {
		log.Printf("restored state from %s", where)
		if gone := st.ShreddedOnLoad(); len(gone) > 0 {
			log.Printf("left out %d crypto-shredded deal(s): %v", len(gone), gone)
		}
	} else {
		seed.Load(st, eng)
		log.Printf("seeded demo tenant (ORION, LUMEN, ATLAS)")
	}
	if model != nil {
		log.Printf("model gateway: %s", model.Name())
	} else {
		log.Printf("model gateway: heuristic mode (set ANTHROPIC_API_KEY to enable hosted models)")
	}

	authCfg := auth.FromEnv()
	if production && authCfg.Mode != "oidc" {
		log.Fatal("ACCRETA_ENV=production requires AUTH_MODE=oidc: demo mode lets any caller act as any user via a header.")
	}
	if production && where == "" {
		log.Fatal("ACCRETA_ENV=production requires persistence: set DATABASE_URL (or DATA_FILE) and ACCRETA_MASTER_KEY.")
	}
	if production && agents.ServerRegion() == "" {
		log.Fatal("ACCRETA_ENV=production requires ACCRETA_REGION: declare where this server stores data so region-pinned deals can be enforced.")
	}
	srvAuthNote := ""
	if authCfg.Mode == "local" {
		srvAuthNote = " (email + password sign-in)"
	}
	if authCfg.Mode == "demo" {
		log.Printf("WARNING: demo identity mode — callers choose who they are with X-User-Id. Local evaluation only.")
	}
	conn := connectors.New(eng)
	backups, berr := ops.BackupStoreFromEnv()
	if berr != nil {
		log.Fatalf("backup store: %v", berr)
	}
	op := &ops.Ops{S: st, Backup: backups, Cfg: ops.ConfigFromEnv()}
	opsCtx, stopOps := context.WithCancel(context.Background())
	defer stopOps()
	go op.Run(opsCtx)
	if backups != nil {
		log.Printf("backups: %s every %s, kept %d days", backups.Name(), orOff(op.Cfg.BackupEvery), op.Status().RetentionDays)
	}
	srv := &api.Server{S: st, E: eng, Origins: splitCSV(env("CORS_ORIGINS", "*")), Auth: authCfg, Conn: conn, Ops: op}
	srv.EnsureLocalPasswords()
	go agents.NewNotifier(eng).Run(15 * time.Second)
	go conn.Run()
	log.Printf("auth mode: %s%s · keys: %s", authCfg.Mode, srvAuthNote, st.KeyInfo().Mode)
	if conn.VDRRoot != "" {
		log.Printf("VDR folder sync: %s every %s", conn.VDRRoot, conn.PollPeriod)
	}
	httpSrv := &http.Server{Addr: ":" + port, Handler: srv.Routes(), ReadHeaderTimeout: 10 * time.Second}

	go func() {
		log.Printf("Accreta API listening on :%s", port)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	if err := st.Flush(); err != nil {
		log.Printf("final save failed: %v", err)
	}
}

// openStore picks the persistence backend: PostgreSQL, a file, or memory.
func openStore() (*store.Store, string) {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		db, err := pgstore.Open(ctx, dsn)
		if err != nil {
			log.Fatalf("DATABASE_URL: %v", err)
		}
		keys := db.Blob("keys")
		if kdsn := os.Getenv("ACCRETA_KEYS_DATABASE_URL"); kdsn != "" {
			kdb, err := pgstore.Open(ctx, kdsn)
			if err != nil {
				log.Fatalf("ACCRETA_KEYS_DATABASE_URL: %v", err)
			}
			keys = kdb.Blob("keys")
		}
		snap := db.Blob("snapshot")
		log.Printf("persistence: %s; keys: %s", snap.Name(), keys.Name())
		return store.NewWithBackends(snap, keys), snap.Name()
	}
	if p := os.Getenv("DATA_FILE"); p != "" {
		return store.New(p), "file " + p
	}
	return store.New(""), ""
}

func orOff(d time.Duration) string {
	if d <= 0 {
		return "(manual only)"
	}
	return d.String()
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

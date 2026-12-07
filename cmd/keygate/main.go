package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"github.com/yuler/keygate/internal/api"
	"github.com/yuler/keygate/internal/config"
	"github.com/yuler/keygate/internal/db"
	"github.com/yuler/keygate/internal/proxy"
	"github.com/yuler/keygate/internal/quota"
	"github.com/yuler/keygate/internal/store"
	"github.com/yuler/keygate/internal/usage"
)

//go:embed all:webdist
var webDist embed.FS

func main() {
	cfg := config.Load()
	if cfg.AdminToken == "" {
		log.Println("warning: KEYGATE_ADMIN_TOKEN is empty; admin API will refuse requests")
	}

	sqlDB, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer sqlDB.Close()

	st := store.New(sqlDB, cfg.SecretKey)
	qc := &quota.Checker{Store: st}
	pricer := usage.Pricer{PromptPerM: cfg.PricePromptPerM, CompletionPerM: cfg.PriceCompletionPerM}
	px := proxy.New(st, qc, pricer)

	var webFS fs.FS
	if sub, err := fs.Sub(webDist, "webdist"); err == nil {
		if entries, err := fs.ReadDir(sub, "."); err == nil && len(entries) > 0 {
			// Ignore placeholder only
			if !(len(entries) == 1 && entries[0].Name() == ".keep") {
				webFS = sub
			}
		}
	}

	handler := api.NewRouter(api.Options{
		Admin:      &api.AdminAPI{Store: st, AdminToken: cfg.AdminToken},
		Proxy:      px,
		WebFS:      webFS,
		EnableCORS: true,
	})

	log.Printf("keygate listening on %s (db=%s)", cfg.Addr, cfg.DBPath)
	if err := http.ListenAndServe(cfg.Addr, handler); err != nil {
		log.Println(err)
		os.Exit(1)
	}
}

package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"roblox-control-tower/backend/internal/agentrunner"
	"roblox-control-tower/backend/internal/analytics"
	"roblox-control-tower/backend/internal/api"
	"roblox-control-tower/backend/internal/db"
	"roblox-control-tower/backend/internal/envloader"
	"roblox-control-tower/backend/internal/models"
	"roblox-control-tower/backend/internal/scanner"
	"roblox-control-tower/backend/internal/social"
	"roblox-control-tower/backend/internal/watcher"
)

func main() {
	if loaded := envloader.LoadDotEnv(".env", "../.env"); loaded != "" {
		log.Printf("[env] loaded variables from %s", loaded)
	}

	baseDir := detectRepoBaseDir()
	homeDir, _ := os.UserHomeDir()
	defaultRoot := envOrDefault("CONTROL_TOWER_ROOT", homeDir)
	defaultPort := envOrDefault("CONTROL_TOWER_PORT", "8090")
	defaultDB := envOrDefault("CONTROL_TOWER_DB", filepath.Join(baseDir, "data", "control_tower.db"))
	defaultStatic := envOrDefault("CONTROL_TOWER_STATIC", filepath.Join(baseDir, "frontend", "dist"))
	defaultCore := envOrDefault("CONTROL_TOWER_HARNESS_CORE", filepath.Join(baseDir, "harness-core"))
	defaultCI := envOrDefault("CONTROL_TOWER_CI_TEMPLATES", filepath.Join(baseDir, "ci-templates"))

	rootDir := flag.String("root", defaultRoot, "Root directory containing Roblox game repositories")
	port := flag.String("port", defaultPort, "HTTP/WebSocket listen port")
	dbPath := flag.String("db", defaultDB, "SQLite database file path")
	staticDir := flag.String("static", defaultStatic, "Optional frontend static bundle directory")
	coreDir := flag.String("harness-core", defaultCore, "Path to harness-core template directory")
	ciDir := flag.String("ci-templates", defaultCI, "Path to ci-templates directory")
	flag.Parse()

	absRoot, err := filepath.Abs(*rootDir)
	if err != nil {
		log.Fatalf("invalid root directory: %v", err)
	}
	absDB, err := filepath.Abs(*dbPath)
	if err != nil {
		log.Fatalf("invalid db path: %v", err)
	}
	absCore, err := filepath.Abs(*coreDir)
	if err != nil {
		log.Fatalf("invalid harness-core directory: %v", err)
	}
	absCI, err := filepath.Abs(*ciDir)
	if err != nil {
		log.Fatalf("invalid ci-templates directory: %v", err)
	}
	resolvedStatic := *staticDir
	if resolvedStatic != "" {
		if absStatic, err := filepath.Abs(resolvedStatic); err == nil {
			resolvedStatic = absStatic
		}
	}

	if info, err := os.Stat(filepath.Join(absCore, ".agents")); err != nil || !info.IsDir() {
		log.Printf("[WARN] harness-core inválido o incompleto en %s (falta .agents/)", absCore)
	}
	log.Printf("[config] root=%s | core=%s | db=%s", absRoot, absCore, absDB)

	store, err := db.Open(absDB)
	if err != nil {
		log.Fatalf("failed to open sqlite db: %v", err)
	}
	defer store.Close()

	var scanMu sync.Mutex
	var w *watcher.Watcher
	var srv *api.Server

	scanAll := func() ([]models.ProjectSummary, error) {
		scanMu.Lock()
		defer scanMu.Unlock()

		dirs, err := scanner.DiscoverProjects(absRoot)
		if err != nil {
			return nil, err
		}

		activeIDs := make([]string, 0, len(dirs))
		targets := make([]watcher.ProjectWatchTarget, 0, len(dirs))

		for _, dir := range dirs {
			proj, st, err := scanner.ScanProject(dir)
			if err != nil {
				log.Printf("[scan] error scanning %s: %v", dir, err)
				continue
			}
			if err := store.UpsertProject(proj); err != nil {
				log.Printf("[db] upsert project %s: %v", proj.ID, err)
				continue
			}
			if err := store.UpsertProjectState(st); err != nil {
				log.Printf("[db] upsert state %s: %v", proj.ID, err)
				continue
			}
			activeIDs = append(activeIDs, proj.ID)
			targets = append(targets, watcher.ProjectWatchTarget{ID: proj.ID, Path: proj.LocalPath})
		}

		if len(activeIDs) > 0 {
			_ = store.PruneMissingProjects(activeIDs)
		}
		if w != nil {
			w.SyncTargets(targets)
		}
		return store.ListProjectSummaries()
	}

	w, err = watcher.New(300*time.Millisecond, func(projectID string) {
		summary, err := store.GetProjectSummary(projectID)
		if err != nil || summary == nil {
			_, _ = scanAll()
			if srv != nil {
				srv.Broadcast("scan_completed", "")
			}
			return
		}
		proj, st, err := scanner.ScanProject(summary.LocalPath)
		if err != nil {
			log.Printf("[watcher] rescan %s: %v", projectID, err)
			return
		}
		_ = store.UpsertProject(proj)
		_ = store.UpsertProjectState(st)
		if srv != nil {
			srv.Broadcast("project_updated", projectID)
		}
	})
	if err != nil {
		log.Fatalf("failed to create watcher: %v", err)
	}

	srv = api.NewServer(store, absRoot, resolvedStatic, absCore, absCI, scanAll)

	var socialSvc *social.Service
	dataDir := filepath.Dir(absDB)
	cipher, err := social.NewTokenCipher(os.Getenv("SOCIAL_TOKEN_SECRET"), filepath.Join(dataDir, ".social_key"))
	if err != nil {
		log.Printf("[social] token cipher warning: %v", err)
	} else {
		ytRedirectURI := envOrDefault("YOUTUBE_REDIRECT_URI", "http://localhost:"+*port+"/api/social/oauth/youtube/callback")
		ytClient := social.NewYouTubeClient(os.Getenv("YOUTUBE_CLIENT_ID"), os.Getenv("YOUTUBE_CLIENT_SECRET"), ytRedirectURI)
		ttRedirectURI := envOrDefault("TIKTOK_REDIRECT_URI", "http://localhost:"+*port+"/api/social/oauth/tiktok/callback")
		ttClient := social.NewTikTokClient(os.Getenv("TIKTOK_CLIENT_KEY"), os.Getenv("TIKTOK_CLIENT_SECRET"), ttRedirectURI, os.Getenv("TIKTOK_SCOPES"))
		socialSvc, err = social.NewService(store, cipher, ytClient, ttClient, filepath.Join(dataDir, "social_media"), absRoot)
		if err != nil {
			log.Printf("[social] service init warning: %v", err)
		} else {
			srv.SetSocialService(socialSvc)
			log.Printf("[social] ready (youtube=%v | tiktok=%v | media_dir=%s)", ytClient.IsConfigured(), ttClient.IsConfigured(), filepath.Join(dataDir, "social_media"))
		}
	}

	initialProjects, err := scanAll()
	if err != nil {
		log.Printf("[scan] initial scan warning: %v", err)
	} else {
		log.Printf("[scan] discovered %d project(s) under %s", len(initialProjects), absRoot)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv.SetAppContext(ctx)
	runner := agentrunner.New(store, os.Getenv("AGY_BIN"), func(pid string) {
		srv.Broadcast("agent_updated", pid)
	})
	srv.SetAgentRunner(runner)

	go w.Run(ctx)
	go analytics.StartBackgroundWorker(ctx, store, 6*time.Hour, func() {
		srv.Broadcast("analytics_updated", "")
	})
	if socialSvc != nil {
		go socialSvc.StartSchedulerWorker(ctx, 30*time.Second, func(pid string) {
			srv.Broadcast("social_updated", pid)
		})
	}

	httpServer := &http.Server{
		Addr:              ":" + *port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()

	log.Printf("Roblox Control Tower listening on http://localhost:%s", *port)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("http server error: %v", err)
	}
}

func detectRepoBaseDir() string {
	if info, err := os.Stat("./harness-core"); err == nil && info.IsDir() {
		return "."
	}
	if info, err := os.Stat("../harness-core"); err == nil && info.IsDir() {
		return ".."
	}
	return "."
}

func envOrDefault(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

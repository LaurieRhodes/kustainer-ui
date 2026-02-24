package main

import (
	"encoding/json"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/filesystem"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/template/html/v2"

	"kustainer-ui/internal/api"
	"kustainer-ui/internal/config"
	"kustainer-ui/internal/connections"
	"kustainer-ui/internal/detections"
	"kustainer-ui/internal/harvester"
	"kustainer-ui/internal/history"
	"kustainer-ui/internal/kusto"
	"kustainer-ui/internal/queries"
	"kustainer-ui/internal/reports"
	"kustainer-ui/internal/snippets"
	"kustainer-ui/web"
)

// Version is set at build time via -ldflags.
var Version = "dev"

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	cfg.Version = Version

	// Initialize Kusto client
	kustoClient := kusto.NewClient(cfg.KustoURL)

	// Initialize connections manager
	connMgr, err := connections.NewManager(cfg.DataDir)
	if err != nil {
		log.Printf("Warning: could not initialize connection manager: %v", err)
		// Non-fatal — local Kustainer still works without ADX connections
	}

	// Initialize query history store
	histStore, err := history.NewStore(cfg.DataDir, 500)
	if err != nil {
		log.Printf("Warning: could not initialize history store: %v", err)
	}

	// Initialize saved queries store
	queryStore, err := queries.NewStore(cfg.DataDir)
	if err != nil {
		log.Printf("Warning: could not initialize query store: %v", err)
	}

	// Initialize detections store
	detStore, err := detections.NewStore(cfg.DataDir)
	if err != nil {
		log.Printf("Warning: could not initialize detections store: %v", err)
	}

	// Initialize snippets store
	snipStore, err := snippets.NewStore(cfg.DataDir)
	if err != nil {
		log.Printf("Warning: could not initialize snippets store: %v", err)
	}

	// Initialize reports store
	rptStore, err := reports.NewStore(cfg.DataDir)
	if err != nil {
		log.Printf("Warning: could not initialize reports store: %v", err)
	}

	// Initialize harvester store and engine
	harvStore, err := harvester.NewStore(cfg.DataDir)
	if err != nil {
		log.Printf("Warning: could not initialize harvester store: %v", err)
	}
	pluginStore, err := harvester.NewPluginStore(cfg.DataDir)
	if err != nil {
		log.Printf("Warning: could not initialize plugin store: %v", err)
	}
	harvEngine := harvester.NewEngine(harvStore, pluginStore, connMgr, kustoClient)

	// Initialize template engine and static file serving.
	// Development: read from disk (live reload). Production: embedded in binary.
	var engine *html.Engine
	devMode := cfg.Env == "development"

	if devMode {
		engine = html.New("./web/templates", ".html")
		engine.Reload(true)
		log.Println("Development mode: serving templates and static files from disk")
	} else {
		templateFS, _ := fs.Sub(web.Assets, "templates")
		engine = html.NewFileSystem(http.FS(templateFS), ".html")
	}

	// Add template functions
	engine.AddFunc("json", func(v interface{}) template.JS {
		b, err := json.Marshal(v)
		if err != nil {
			return template.JS("{}")
		}
		return template.JS(b)
	})

	// Create Fiber app
	app := fiber.New(fiber.Config{
		Views:       engine,
		BodyLimit:   100 * 1024 * 1024, // 100 MB upload limit
		ReadTimeout: 60 * time.Second,  // Increase timeout for large uploads
	})

	// Middleware
	app.Use(logger.New())

	// Static files
	if devMode {
		app.Static("/static", "./web/static")
	} else {
		staticFS, _ := fs.Sub(web.Assets, "static")
		app.Use("/static", filesystem.New(filesystem.Config{
			Root: http.FS(staticFS),
		}))
	}

	// Setup routes
	api.SetupRoutes(app, kustoClient, cfg, connMgr, histStore, queryStore, detStore, snipStore, harvEngine, rptStore)

	// Start server
	log.Printf("Server starting on port %s", cfg.Port)
	log.Printf("Kustainer URL: %s", cfg.KustoURL)
	log.Printf("Kustainer UI %s", Version)
	log.Printf("Data directory: %s", cfg.DataDir)
	log.Fatal(app.Listen(":" + cfg.Port))
}

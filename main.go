package main

import (
	"log"
	"net/http"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"

	"yolo-inventory/config"
	"yolo-inventory/internal/album"
	"yolo-inventory/internal/camera"
	"yolo-inventory/internal/database"
	"yolo-inventory/internal/detection"
	"yolo-inventory/internal/neon"
	"yolo-inventory/internal/storage"
	"yolo-inventory/internal/training"
)

func main() {
	cfg := config.Load()

	store, err := storage.New(cfg.DataDir)
	if err != nil {
		log.Fatalf("storage: %v", err)
	}

	dbPath := filepath.Join(cfg.DataDir, "inventory.db")
	db, err := database.Open(dbPath)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer db.Close()

	detector, err := detection.New(cfg)
	if err != nil {
		log.Fatalf("detector: %v", err)
	}
	defer detector.Close()

	neonClient, err := neon.New(cfg.NeonURL)
	if err != nil {
		log.Printf("neon: %v (lanjut mode lokal)", err)
	}
	if neonClient != nil {
		log.Printf("neon: terhubung")
	} else {
		log.Printf("neon: URL tidak ditemukan, mode lokal")
	}
	if neonClient != nil {
		defer neonClient.Close()
	}

	cam := camera.New(cfg, store, db, detector, neonClient)
	alb := album.New(store, db)
	tr := training.New(store, db)

	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	// Pages and static assets.
	r.Static("/web", cfg.WebDir)
	// PWA: manifest dan service worker di root agar scope mencakup semua halaman.
	r.StaticFile("/manifest.json", filepath.Join(cfg.WebDir, "manifest.json"))
	r.StaticFile("/sw.js", filepath.Join(cfg.WebDir, "sw.js"))
	r.StaticFile("/camera", filepath.Join(cfg.WebDir, "camera.html"))
	r.StaticFile("/album", filepath.Join(cfg.WebDir, "album.html"))
	r.StaticFile("/label", filepath.Join(cfg.WebDir, "label.html"))
	r.GET("/", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/camera")
	})

	api := r.Group("/api")
	{
		api.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{
				"status": "ok",
				"model":  cfg.ModelPath,
				"time":   time.Now().UTC().Format(time.RFC3339),
			})
		})
		api.POST("/images", cam.Upload)
		api.POST("/detect", cam.Detect)
		api.GET("/images", alb.List)
		api.GET("/images/:id", alb.Detail)
		api.GET("/images/:id/objects", alb.Objects)
		api.GET("/images/:id/file", alb.ImageFile)
		api.DELETE("/images/:id", alb.Delete)
		api.GET("/classes", alb.Classes)
		api.PUT("/images/:id/labels", alb.SaveLabels)
		api.GET("/training", tr.Data)
		api.GET("/training/download", tr.Download)
		api.GET("/dataset", tr.Dataset)
		api.GET("/objects/:id/image", alb.ObjectImage)
	}

	addr := ":" + cfg.Port
	log.Printf("yolo-inventory listening on http://localhost%s (camera: /camera, album: /album)", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("server: %v", err)
	}
}

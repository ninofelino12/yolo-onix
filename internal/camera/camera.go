package camera

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"yolo-inventory/config"
	"yolo-inventory/internal/database"
	"yolo-inventory/internal/detection"
	"yolo-inventory/internal/neon"
	"yolo-inventory/internal/storage"
)

// Camera handles image upload, detection and local storage.
type Camera struct {
	Store    *storage.Store
	DB       *database.DB
	Detector *detection.Detector
	Neon     *neon.Client
	MaxBytes int64
}

// New creates a camera handler.
func New(cfg config.Config, store *storage.Store, db *database.DB, det *detection.Detector, neonClient *neon.Client) *Camera {
	maxBytes := cfg.MaxUploadMB * 1024 * 1024
	if maxBytes <= 0 {
		maxBytes = 20 * 1024 * 1024
	}
	return &Camera{Store: store, DB: db, Detector: det, Neon: neonClient, MaxBytes: maxBytes}
}

type uploadResponse struct {
	Image      *database.Image       `json:"image"`
	Detections []database.Detection  `json:"detections"`
}

// Upload handles POST /api/images: it saves the original, runs YOLO, crops each
// object and stores the metadata in SQLite.
func (h *Camera) Upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.MaxBytes+1024*1024)

	fileHeader, err := c.FormFile("image")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "form field 'image' is required"})
		return
	}
	if fileHeader.Size > h.MaxBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": fmt.Sprintf("image is too large (max %d MB)", h.MaxBytes/(1024*1024))})
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot open uploaded image"})
		return
	}
	defer f.Close()

	var buf bytes.Buffer
	if _, err := buf.ReadFrom(f); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot read uploaded image"})
		return
	}
	data := buf.Bytes()

	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported or invalid image"})
		return
	}
	ext := extFor(format, fileHeader.Filename)

	filename, relPath, err := h.Store.SaveOriginal(data, ext)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	bounds := img.Bounds()
	tag := c.PostForm("tag")
	if tag == "" {
		tag = "photo"
	}
	row := &database.Image{
		Filename:     filename,
		OriginalPath: relPath,
		Width:        bounds.Dx(),
		Height:       bounds.Dy(),
		Tag:          tag,
	}
	if err := h.DB.CreateImage(row); err != nil {
		h.Store.Remove(relPath)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	boxes, detErr := h.Detector.Detect(img)
	if detErr != nil {
		// Keep the image even when inference fails, so the user can retry later.
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": fmt.Sprintf("image saved as id %d, but detection failed: %v", row.ID, detErr),
		})
		return
	}

	dets := make([]database.Detection, 0, len(boxes))
	for i, b := range boxes {
		crop := CropImage(img, image.Rect(b.XMin, b.YMin, b.XMax, b.YMax))
		cropPath, err := h.Store.SaveCrop(crop, row.ID, i+1, b.Label)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		det := database.Detection{
			ImageID:    row.ID,
			ClassID:    b.ClassID,
			Label:      b.Label,
			Confidence: float64(b.Confidence),
			XMin:       b.XMin,
			YMin:       b.YMin,
			XMax:       b.XMax,
			YMax:       b.YMax,
			CropPath:   cropPath,
		}
		if err := h.DB.AddDetection(&det); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		det.CropURL = fmt.Sprintf("/api/objects/%d/image", det.ID)
		dets = append(dets, det)
	}

	if err := h.Store.SaveDetectionsJSON(row.ID, gin.H{
		"image_id":   row.ID,
		"filename":   row.Filename,
		"width":      row.Width,
		"height":     row.Height,
		"created_at": row.CreatedAt,
		"detections": dets,
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	row.ObjectCount = len(dets)
	row.ImageURL = fmt.Sprintf("/api/images/%d/file", row.ID)

	// Kirim metadata + foto asli ke Neon jika URL tersedia di .env.
	if h.Neon != nil {
		takenAt := time.Now().UTC()
		if v := c.PostForm("taken_at"); v != "" {
			if t, err := time.Parse(time.RFC3339, v); err == nil {
				takenAt = t
			}
		}
		if err := h.Neon.InsertPhoto(c.Request.Context(), c.PostForm("user_id"), takenAt, c.PostForm("gps"), c.PostForm("mode"), tag, data); err != nil {
			log.Printf("neon insert failed: %v", err)
		}
	}

	c.JSON(http.StatusCreated, uploadResponse{Image: row, Detections: dets})
}

type detectBox struct {
	Label      string  `json:"label"`
	Confidence float64 `json:"confidence"`
	XMin       int     `json:"x_min"`
	YMin       int     `json:"y_min"`
	XMax       int     `json:"x_max"`
	YMax       int     `json:"y_max"`
}

// Detect handles POST /api/detect: it runs YOLO on an image from the live
// camera preview and returns boxes only. Nothing is saved to disk or SQLite.
func (h *Camera) Detect(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.MaxBytes+1024*1024)

	fileHeader, err := c.FormFile("image")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "form field 'image' is required"})
		return
	}
	if fileHeader.Size > h.MaxBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "image is too large"})
		return
	}

	f, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot open uploaded image"})
		return
	}
	defer f.Close()

	var buf bytes.Buffer
	if _, err := buf.ReadFrom(f); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot read uploaded image"})
		return
	}

	img, _, err := image.Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported or invalid image"})
		return
	}

	boxes, err := h.Detector.Detect(img)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	dets := make([]detectBox, 0, len(boxes))
	for _, b := range boxes {
		dets = append(dets, detectBox{
			Label:      b.Label,
			Confidence: float64(b.Confidence),
			XMin:       b.XMin,
			YMin:       b.YMin,
			XMax:       b.XMax,
			YMax:       b.YMax,
		})
	}

	bounds := img.Bounds()
	c.JSON(http.StatusOK, gin.H{
		"width":      bounds.Dx(),
		"height":     bounds.Dy(),
		"detections": dets,
	})
}

func extFor(format, filename string) string {
	switch strings.ToLower(format) {
	case "jpeg":
		return ".jpg"
	case "png":
		return ".png"
	case "gif":
		return ".gif"
	}
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif":
		return ext
	}
	return ".img"
}

// CropImage copies the rectangle out of img.
func CropImage(img image.Image, r image.Rectangle) image.Image {
	r = r.Intersect(img.Bounds())
	if r.Empty() {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	dst := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	src := image.Image(img)
	if sub, ok := src.(interface {
		SubImage(r image.Rectangle) image.Image
	}); ok {
		src = sub.SubImage(r)
	}
	draw.Draw(dst, dst.Bounds(), src, r.Min, draw.Src)
	return dst
}

// ErrNotFound is returned when a stored file is missing.
var ErrNotFound = errors.New("file not found")

// ServeFile sends a local file or returns false when it is missing.
func ServeFile(c *gin.Context, path string) bool {
	if _, err := os.Stat(path); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "file not found"})
		return false
	}
	c.File(path)
	return true
}

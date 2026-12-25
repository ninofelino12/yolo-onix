package album

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"strconv"

	"github.com/gin-gonic/gin"

	"yolo-inventory/internal/camera"
	"yolo-inventory/internal/database"
	"yolo-inventory/internal/detection"
	"yolo-inventory/internal/storage"
)

// Album handles listing, detail and removal of saved images.
type Album struct {
	Store *storage.Store
	DB    *database.DB
}

func New(store *storage.Store, db *database.DB) *Album {
	return &Album{Store: store, DB: db}
}

// List handles GET /api/images.
func (h *Album) List(c *gin.Context) {
	images, err := h.DB.ListImages()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	for i := range images {
		images[i].ImageURL = fmt.Sprintf("/api/images/%d/file", images[i].ID)
	}
	c.JSON(http.StatusOK, gin.H{"images": images})
}

// Detail handles GET /api/images/:id.
func (h *Album) Detail(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	img, err := h.DB.GetImage(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "image not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	dets, err := h.detectionsFor(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	img.ImageURL = fmt.Sprintf("/api/images/%d/file", img.ID)
	c.JSON(http.StatusOK, gin.H{"image": img, "detections": dets})
}

// Objects handles GET /api/images/:id/objects.
func (h *Album) Objects(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if _, err := h.DB.GetImage(id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "image not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	dets, err := h.detectionsFor(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"objects": dets})
}

// Delete handles DELETE /api/images/:id: it removes DB rows and local files.
func (h *Album) Delete(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	img, err := h.DB.GetImage(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "image not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	dets, err := h.DB.ListDetections(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if err := h.DB.DeleteImage(id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "image not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	paths := []string{img.OriginalPath, fmt.Sprintf("detections/%d.json", id)}
	for _, d := range dets {
		paths = append(paths, d.CropPath)
	}
	h.Store.Remove(paths...)

	c.JSON(http.StatusOK, gin.H{"deleted": id})
}

// ImageFile handles GET /api/images/:id/file (the original image).
func (h *Album) ImageFile(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	img, err := h.DB.GetImage(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "image not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	camera.ServeFile(c, h.Store.Abs(img.OriginalPath))
}

// ObjectImage handles GET /api/objects/:id/image (one crop).
func (h *Album) ObjectImage(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	det, err := h.DB.GetDetection(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "object not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	camera.ServeFile(c, h.Store.Abs(det.CropPath))
}

func (h *Album) detectionsFor(imageID int64) ([]database.Detection, error) {
	dets, err := h.DB.ListDetections(imageID)
	if err != nil {
		return nil, err
	}
	for i := range dets {
		dets[i].CropURL = fmt.Sprintf("/api/objects/%d/image", dets[i].ID)
	}
	return dets, nil
}

// Classes handles GET /api/classes: returns the 80 COCO class names.
func (h *Album) Classes(c *gin.Context) {
	labels := detection.Labels()
	out := make([]gin.H, 0, 80)
	for i := 0; i < 80; i++ {
		out = append(out, gin.H{"id": i, "name": labels[i]})
	}
	c.JSON(http.StatusOK, gin.H{"classes": out})
}

// SaveLabels handles PUT /api/images/:id/labels: replaces all detections of an
// image with the manually provided boxes (YOLO labeling).
type labelBox struct {
	ClassID int `json:"class_id"`
	Label   string `json:"label"`
	XMin    int     `json:"x_min"`
	YMin    int     `json:"y_min"`
	XMax    int     `json:"x_max"`
	YMax    int     `json:"y_max"`
}

type labelRequest struct {
	Labels []labelBox `json:"labels"`
}

func (h *Album) SaveLabels(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	imgRow, err := h.DB.GetImage(id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "image not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	var req labelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid body: " + err.Error()})
		return
	}

	data, err := os.ReadFile(h.Store.Abs(imgRow.OriginalPath))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "cannot read image"})
		return
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid image"})
		return
	}
	bounds := img.Bounds()
	w, hh := bounds.Dx(), bounds.Dy()
	if w <= 0 || hh <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "empty image"})
		return
	}

	oldDets, _ := h.DB.ListDetections(id)
	oldPaths := []string{fmt.Sprintf("detections/%d.json", id)}
	for _, d := range oldDets {
		oldPaths = append(oldPaths, d.CropPath)
	}

	if err := h.DB.DeleteDetections(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	labels := detection.Labels()
	newDets := make([]database.Detection, 0, len(req.Labels))
	for i, lb := range req.Labels {
		cid := lb.ClassID
		if cid < 0 || cid >= 80 {
			cid = 0
		}
		label := lb.Label
		if label == "" {
			label = labels[cid]
		}
		// clamp
		xmin := lb.XMin
		ymin := lb.YMin
		xmax := lb.XMax
		ymax := lb.YMax
		if xmin < 0 {
			xmin = 0
		}
		if ymin < 0 {
			ymin = 0
		}
		if xmax > w {
			xmax = w
		}
		if ymax > hh {
			ymax = hh
		}
		if xmax <= xmin || ymax <= ymin {
			continue
		}
		crop := camera.CropImage(img, image.Rect(xmin, ymin, xmax, ymax))
		cropPath, err := h.Store.SaveCrop(crop, id, i+1, label)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		det := database.Detection{
			ImageID:    id,
			ClassID:    cid,
			Label:      label,
			Confidence: 1.0,
			XMin:       xmin,
			YMin:       ymin,
			XMax:       xmax,
			YMax:       ymax,
			CropPath:   cropPath,
		}
		if err := h.DB.AddDetection(&det); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		det.CropURL = fmt.Sprintf("/api/objects/%d/image", det.ID)
		newDets = append(newDets, det)
	}

	h.Store.Remove(oldPaths...)
	if err := h.Store.SaveDetectionsJSON(id, gin.H{
		"image_id":   id,
		"filename":   imgRow.Filename,
		"width":      w,
		"height":     hh,
		"created_at": imgRow.CreatedAt,
		"detections": newDets,
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	imgRow.ObjectCount = len(newDets)
	imgRow.ImageURL = fmt.Sprintf("/api/images/%d/file", imgRow.ID)
	c.JSON(http.StatusOK, gin.H{"image": imgRow, "detections": newDets})
}

func parseID(c *gin.Context, param string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(param), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return 0, false
	}
	return id, true
}

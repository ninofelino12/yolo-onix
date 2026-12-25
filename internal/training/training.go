package training

import (
	"archive/zip"
	"bytes"
	"fmt"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"

	"yolo-inventory/internal/database"
	"yolo-inventory/internal/storage"
)

// cocoLabels mirrors detection package labels (80 COCO classes).
var cocoLabels = [80]string{
	"person", "bicycle", "car", "motorcycle", "airplane", "bus", "train", "truck", "boat", "traffic light",
	"fire hydrant", "stop sign", "parking meter", "bench", "bird", "cat", "dog", "horse", "sheep", "cow",
	"elephant", "bear", "zebra", "giraffe", "backpack", "umbrella", "handbag", "tie", "suitcase", "frisbee",
	"skis", "snowboard", "sports ball", "kite", "baseball bat", "baseball glove", "skateboard", "surfboard", "tennis racket", "bottle",
	"wine glass", "cup", "fork", "knife", "spoon", "bowl", "banana", "apple", "sandwich", "orange",
	"broccoli", "carrot", "hot dog", "pizza", "donut", "cake", "chair", "couch", "potted plant", "bed",
	"dining table", "toilet", "tv", "laptop", "mouse", "remote", "keyboard", "cell phone", "microwave", "oven",
	"toaster", "sink", "refrigerator", "book", "clock", "vase", "scissors", "teddy bear", "hair drier", "toothbrush",
}

// Training exports stored detections in a format ready for YOLO training.
type Training struct {
	Store *storage.Store
	DB    *database.DB
}

func New(store *storage.Store, db *database.DB) *Training {
	return &Training{Store: store, DB: db}
}

// trainingDetection is one box in training-friendly form.
type trainingDetection struct {
	ID          int64   `json:"id"`
	ImageID     int64   `json:"image_id"`
	ClassID     int     `json:"class_id"`
	Label       string  `json:"label"`
	Confidence  float64 `json:"confidence"`
	XMin        int     `json:"x_min"`
	YMin        int     `json:"y_min"`
	XMax        int     `json:"x_max"`
	YMax        int     `json:"y_max"`
	XCenter     float64 `json:"x_center"`
	YCenter     float64 `json:"y_center"`
	Width       float64 `json:"width"`
	Height      float64 `json:"height"`
	YOLOLine    string  `json:"yolo_line"`
	AreaPx      int     `json:"area_px"`
	AreaRatio   float64 `json:"area_ratio"`
	AspectRatio float64 `json:"aspect_ratio"`
	CropURL     string  `json:"crop_url,omitempty"`
}

// trainingImage is one image with its boxes.
type trainingImage struct {
	ID          int64              `json:"id"`
	Filename    string             `json:"filename"`
	Width       int                `json:"width"`
	Height      int                `json:"height"`
	Tag         string             `json:"tag"`
	CreatedAt   string             `json:"created_at"`
	ObjectCount int                `json:"object_count"`
	ImageURL    string             `json:"image_url"`
	Detections  []trainingDetection `json:"detections"`
}

type classInfo struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// datasetAnnotation is one box in the Dataset API format.
type datasetAnnotation struct {
	ClassID int       `json:"class_id"`
	Label   string    `json:"label"`
	Box2D   [4]float64 `json:"box_2d"`
}

// datasetImage is one image entry in the Dataset API format.
type datasetImage struct {
	ImageID     int64              `json:"image_id"`
	ImageURL    string             `json:"image_url"`
	Width       int                `json:"width"`
	Height      int                `json:"height"`
	Annotations []datasetAnnotation `json:"annotations"`
}

// Dataset handles GET /api/dataset: returns images + annotations in a format
// ready to be consumed by Python training scripts (YOLO/PyTorch).
func (h *Training) Dataset(c *gin.Context) {
	images, err := h.DB.ListImages()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	classes := make([]string, 0, 80)
	for i := 0; i < 80; i++ {
		classes = append(classes, cocoLabels[i])
	}

	data := make([]datasetImage, 0, len(images))
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if p := c.GetHeader("X-Forwarded-Proto"); p != "" {
		scheme = p
	}
	for _, img := range images {
		dets, err := h.DB.ListDetections(img.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		anns := make([]datasetAnnotation, 0, len(dets))
		for _, d := range dets {
			label := d.Label
			if label == "" && d.ClassID >= 0 && d.ClassID < 80 {
				label = cocoLabels[d.ClassID]
			}
			anns = append(anns, datasetAnnotation{
				ClassID: d.ClassID,
				Label:   label,
				Box2D:   [4]float64{float64(d.XMin), float64(d.YMin), float64(d.XMax), float64(d.YMax)},
			})
		}
		data = append(data, datasetImage{
			ImageID:     img.ID,
			ImageURL:    fmt.Sprintf("%s://%s/api/images/%d/file", scheme, c.Request.Host, img.ID),
			Width:       img.Width,
			Height:      img.Height,
			Annotations: anns,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"dataset_name": "yolo_inventory",
		"classes":       classes,
		"data":          data,
	})
}

// Data handles GET /api/training: returns all images + detections with
// normalized YOLO boxes and ready-to-use label lines.
func (h *Training) Data(c *gin.Context) {
	images, err := h.DB.ListImages()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	out := make([]trainingImage, 0, len(images))
	totalBoxes := 0
	for _, img := range images {
		dets, err := h.DB.ListDetections(img.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		tds := make([]trainingDetection, 0, len(dets))
		for _, d := range dets {
			td := normalize(d, img.Width, img.Height)
			tds = append(tds, td)
			totalBoxes++
		}
		out = append(out, trainingImage{
			ID:          img.ID,
			Filename:    img.Filename,
			Width:       img.Width,
			Height:      img.Height,
			Tag:         img.Tag,
			CreatedAt:   img.CreatedAt,
			ObjectCount: img.ObjectCount,
			ImageURL:    fmt.Sprintf("/api/images/%d/file", img.ID),
			Detections:  tds,
		})
	}

	classes := make([]classInfo, 0, 80)
	for i := 0; i < 80; i++ {
		classes = append(classes, classInfo{ID: i, Name: cocoLabels[i]})
	}

	c.JSON(http.StatusOK, gin.H{
		"format":        "yolo",
		"num_classes":   80,
		"classes":       classes,
		"image_count":   len(out),
		"box_count":     totalBoxes,
		"images":        out,
		"notes":         "Boxes are in YOLO format: class_id x_center y_center width height (all normalized 0-1). Use yolo_line field directly as a label file line.",
	})
}

// Download handles GET /api/training/download: returns a zip containing
// images/, labels/, classes.txt and data.yaml in YOLO dataset format.
func (h *Training) Download(c *gin.Context) {
	images, err := h.DB.ListImages()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	// classes.txt
	cw, _ := zw.Create("classes.txt")
	for i := 0; i < 80; i++ {
		fmt.Fprintf(cw, "%s\n", cocoLabels[i])
	}

	// data.yaml
	yw, _ := zw.Create("data.yaml")
	fmt.Fprintf(yw, "path: .\ntrain: images\nval: images\nnc: 80\nnames: [")
	for i := 0; i < 80; i++ {
		if i > 0 {
			fmt.Fprint(yw, ", ")
		}
		fmt.Fprintf(yw, "'%s'", cocoLabels[i])
	}
	fmt.Fprint(yw, "]\n")

	for _, img := range images {
		dets, err := h.DB.ListDetections(img.ID)
		if err != nil {
			zw.Close()
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		// write image file
		srcPath := h.Store.Abs(img.OriginalPath)
		data, err := os.ReadFile(srcPath)
		if err != nil {
			continue
		}
		ext := filepath.Ext(img.Filename)
		if ext == "" {
			ext = ".jpg"
		}
		imgName := fmt.Sprintf("images/%d%s", img.ID, ext)
		iw, _ := zw.Create(imgName)
		iw.Write(data)

		// write label file
		lw, _ := zw.Create(fmt.Sprintf("labels/%d.txt", img.ID))
		for _, d := range dets {
			td := normalize(d, img.Width, img.Height)
			fmt.Fprintf(lw, "%s\n", td.YOLOLine)
		}
	}

	// README inside zip
	rw, _ := zw.Create("README.txt")
	fmt.Fprint(rw, "YOLO training dataset exported from YOLO Inventory.\n")
	fmt.Fprint(rw, "Each image has a matching label file in labels/ with YOLO format lines:\n")
	fmt.Fprint(rw, "  <class_id> <x_center> <y_center> <width> <height>\n")
	fmt.Fprint(rw, "All values are normalized to 0-1.\n")

	if err := zw.Close(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", "attachment; filename=\"yolo-training-dataset.zip\"")
	c.Data(http.StatusOK, "application/zip", buf.Bytes())
}

func normalize(d database.Detection, imgW, imgH int) trainingDetection {
	if imgW <= 0 {
		imgW = 1
	}
	if imgH <= 0 {
		imgH = 1
	}
	xc := float64(d.XMin+d.XMax) / 2.0 / float64(imgW)
	yc := float64(d.YMin+d.YMax) / 2.0 / float64(imgH)
	w := float64(d.XMax-d.XMin) / float64(imgW)
	h := float64(d.YMax-d.YMin) / float64(imgH)
	// clamp
	clamp := func(v float64) float64 {
		if v < 0 {
			return 0
		}
		if v > 1 {
			return 1
		}
		return v
	}
	xc, yc, w, h = clamp(xc), clamp(yc), clamp(w), clamp(h)

	label := d.Label
	if label == "" && d.ClassID >= 0 && d.ClassID < 80 {
		label = cocoLabels[d.ClassID]
	}

	area := (d.XMax - d.XMin) * (d.YMax - d.YMin)
	areaRatio := float64(area) / float64(imgW*imgH)
	aspect := 0.0
	if (d.YMax - d.YMin) > 0 {
		aspect = float64(d.XMax-d.XMin) / float64(d.YMax-d.YMin)
	}

	td := trainingDetection{
		ID:          d.ID,
		ImageID:     d.ImageID,
		ClassID:     d.ClassID,
		Label:       label,
		Confidence:  d.Confidence,
		XMin:        d.XMin,
		YMin:        d.YMin,
		XMax:        d.XMax,
		YMax:        d.YMax,
		XCenter:     xc,
		YCenter:     yc,
		Width:       w,
		Height:      h,
		YOLOLine:    fmt.Sprintf("%d %.6f %.6f %.6f %.6f", d.ClassID, xc, yc, w, h),
		AreaPx:      area,
		AreaRatio:   areaRatio,
		AspectRatio: aspect,
		CropURL:     fmt.Sprintf("/api/objects/%d/image", d.ID),
	}
	return td
}


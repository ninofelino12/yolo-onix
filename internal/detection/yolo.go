package detection

import (
	"fmt"
	"image"
	"math"
	"os"
	"sort"
	"sync"

	ort "github.com/yalue/onnxruntime_go"

	"yolo-inventory/config"
)

// cocoLabels are the 80 class names of the COCO dataset used by YOLOv8.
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

const (
	inputName  = "images"
	outputName = "output0"
	numClasses = 80
	channels   = 4 + numClasses // cx, cy, w, h, 80 class scores
)

// Labels returns the 80 COCO class names used by the model.
func Labels() [80]string { return cocoLabels }

// Box is one detected object in original image pixel coordinates.
type Box struct {
	ClassID    int
	Label      string
	Confidence float32
	XMin       int
	YMin       int
	XMax       int
	YMax       int
}

// Detector runs YOLOv8n inference through ONNX Runtime.
type Detector struct {
	mu        sync.Mutex
	session   *ort.DynamicAdvancedSession
	inputSize int
	anchors   int
	conf      float32
	iou       float32
	ownsEnv   bool
}

// New loads the ONNX model and prepares the inference session.
func New(cfg config.Config) (*Detector, error) {
	if _, err := os.Stat(cfg.ModelPath); err != nil {
		return nil, fmt.Errorf("model file not found at %q: %w", cfg.ModelPath, err)
	}
	if _, err := os.Stat(cfg.ORTLibPath); err != nil {
		return nil, fmt.Errorf("ONNX Runtime library not found at %q (set ORT_LIB_PATH): %w", cfg.ORTLibPath, err)
	}

	ort.SetSharedLibraryPath(cfg.ORTLibPath)
	ownsEnv := false
	if !ort.IsInitialized() {
		if err := ort.InitializeEnvironment(ort.WithLogLevelError()); err != nil {
			return nil, fmt.Errorf("init onnxruntime: %w", err)
		}
		ownsEnv = true
	}

	opts, err := ort.NewSessionOptions()
	if err != nil {
		destroyEnvIf(ownsEnv)
		return nil, fmt.Errorf("create session options: %w", err)
	}
	defer opts.Destroy()

	session, err := ort.NewDynamicAdvancedSession(cfg.ModelPath, []string{inputName}, []string{outputName}, opts)
	if err != nil {
		destroyEnvIf(ownsEnv)
		return nil, fmt.Errorf("load model %q: %w", cfg.ModelPath, err)
	}

	size := cfg.InputSize
	if size <= 0 || size%32 != 0 {
		session.Destroy()
		destroyEnvIf(ownsEnv)
		return nil, fmt.Errorf("INPUT_SIZE must be a positive multiple of 32, got %d", size)
	}
	anchors := (size/8)*(size/8) + (size/16)*(size/16) + (size/32)*(size/32)

	return &Detector{
		session:   session,
		inputSize: size,
		anchors:   anchors,
		conf:      cfg.ConfThreshold,
		iou:       cfg.IOUThreshold,
		ownsEnv:   ownsEnv,
	}, nil
}

func destroyEnvIf(owns bool) {
	if owns {
		_ = ort.DestroyEnvironment()
	}
}

// Close releases the session and the ONNX Runtime environment.
func (d *Detector) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	var err error
	if d.session != nil {
		err = d.session.Destroy()
		d.session = nil
	}
	destroyEnvIf(d.ownsEnv)
	return err
}

// Detect finds objects in img. Safe for concurrent use.
func (d *Detector) Detect(img image.Image) ([]Box, error) {
	bounds := img.Bounds()
	origW, origH := bounds.Dx(), bounds.Dy()
	if origW == 0 || origH == 0 {
		return nil, fmt.Errorf("image is empty")
	}

	data, scale, padX, padY := preprocess(img, d.inputSize)

	inputTensor, err := ort.NewTensor(ort.NewShape(1, 3, int64(d.inputSize), int64(d.inputSize)), data)
	if err != nil {
		return nil, fmt.Errorf("create input tensor: %w", err)
	}
	defer inputTensor.Destroy()

	outputTensor, err := ort.NewEmptyTensor[float32](ort.NewShape(1, channels, int64(d.anchors)))
	if err != nil {
		return nil, fmt.Errorf("create output tensor: %w", err)
	}
	defer outputTensor.Destroy()

	d.mu.Lock()
	err = d.session.Run([]ort.Value{inputTensor}, []ort.Value{outputTensor})
	d.mu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("run inference: %w", err)
	}

	out := outputTensor.GetData()
	if len(out) < channels*d.anchors {
		return nil, fmt.Errorf("unexpected model output size: got %d", len(out))
	}

	boxes := d.postprocess(out, origW, origH, scale, padX, padY)
	return boxes, nil
}

// preprocess converts img to a normalized CHW float32 tensor with letterbox
// padding (color 114/255). It returns the tensor data, the scale factor and
// the padding offsets.
func preprocess(img image.Image, size int) (data []float32, scale float32, padX, padY int) {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()

	scale = float32(math.Min(float64(size)/float64(w), float64(size)/float64(h)))
	newW := int(math.Round(float64(w) * float64(scale)))
	newH := int(math.Round(float64(h) * float64(scale)))
	if newW < 1 {
		newW = 1
	}
	if newH < 1 {
		newH = 1
	}
	padX = (size - newW) / 2
	padY = (size - newH) / 2

	plane := size * size
	data = make([]float32, 3*plane)
	fill := float32(114.0 / 255.0)
	for i := 0; i < 3*plane; i++ {
		data[i] = fill
	}

	for y := 0; y < newH; y++ {
		// Source y in image coordinates, pixel centers aligned.
		sy := (float64(y)+0.5)/float64(scale) - 0.5
		if sy < 0 {
			sy = 0
		}
		if sy > float64(h-1) {
			sy = float64(h - 1)
		}
		y0 := int(math.Floor(sy))
		y1 := y0 + 1
		if y1 >= h {
			y1 = h - 1
		}
		fy := float32(sy - float64(y0))

		for x := 0; x < newW; x++ {
			sx := (float64(x)+0.5)/float64(scale) - 0.5
			if sx < 0 {
				sx = 0
			}
			if sx > float64(w-1) {
				sx = float64(w - 1)
			}
			x0 := int(math.Floor(sx))
			x1 := x0 + 1
			if x1 >= w {
				x1 = w - 1
			}
			fx := float32(sx - float64(x0))

			r00, g00, b00 := pixelRGB(img, bounds.Min.X+x0, bounds.Min.Y+y0)
			r10, g10, b10 := pixelRGB(img, bounds.Min.X+x1, bounds.Min.Y+y0)
			r01, g01, b01 := pixelRGB(img, bounds.Min.X+x0, bounds.Min.Y+y1)
			r11, g11, b11 := pixelRGB(img, bounds.Min.X+x1, bounds.Min.Y+y1)

			topR := r00 + (r10-r00)*fx
			botR := r01 + (r11-r01)*fx
			topG := g00 + (g10-g00)*fx
			botG := g01 + (g11-g01)*fx
			topB := b00 + (b10-b00)*fx
			botB := b01 + (b11-b01)*fx

			idx := (padY+y)*size + (padX + x)
			data[idx] = topR + (botR-topR)*fy
			data[plane+idx] = topG + (botG-topG)*fy
			data[2*plane+idx] = topB + (botB-topB)*fy
		}
	}
	return data, scale, padX, padY
}

// pixelRGB returns normalized R, G, B values (0..1) at (x, y).
func pixelRGB(img image.Image, x, y int) (float32, float32, float32) {
	r, g, b, _ := img.At(x, y).RGBA()
	return float32(r) / 65535.0, float32(g) / 65535.0, float32(b) / 65535.0
}

// postprocess turns raw YOLOv8 output ([84, anchors]) into filtered, NMS-ed
// boxes in original image coordinates.
func (d *Detector) postprocess(out []float32, origW, origH int, scale float32, padX, padY int) []Box {
	anchors := d.anchors
	candidates := make([]Box, 0, 64)

	for i := 0; i < anchors; i++ {
		bestScore := float32(0)
		bestClass := 0
		for c := 0; c < numClasses; c++ {
			s := out[(4+c)*anchors+i]
			if s > bestScore {
				bestScore = s
				bestClass = c
			}
		}
		if bestScore < d.conf {
			continue
		}

		cx := out[0*anchors+i]
		cy := out[1*anchors+i]
		bw := out[2*anchors+i]
		bh := out[3*anchors+i]

		x1 := (cx - bw/2 - float32(padX)) / scale
		y1 := (cy - bh/2 - float32(padY)) / scale
		x2 := (cx + bw/2 - float32(padX)) / scale
		y2 := (cy + bh/2 - float32(padY)) / scale

		x1 = clampF(x1, 0, float32(origW))
		y1 = clampF(y1, 0, float32(origH))
		x2 = clampF(x2, 0, float32(origW))
		y2 = clampF(y2, 0, float32(origH))

		ix1, iy1 := int(math.Round(float64(x1))), int(math.Round(float64(y1)))
		ix2, iy2 := int(math.Round(float64(x2))), int(math.Round(float64(y2)))
		if ix2 <= ix1 || iy2 <= iy1 {
			continue
		}

		candidates = append(candidates, Box{
			ClassID:    bestClass,
			Label:      cocoLabels[bestClass],
			Confidence: bestScore,
			XMin:       ix1,
			YMin:       iy1,
			XMax:       ix2,
			YMax:       iy2,
		})
	}

	return nms(candidates, d.iou)
}

func clampF(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// nms applies non-maximum suppression per class, keeping higher confidence boxes.
func nms(boxes []Box, iouThresh float32) []Box {
	if len(boxes) == 0 {
		return boxes
	}
	sort.SliceStable(boxes, func(i, j int) bool {
		return boxes[i].Confidence > boxes[j].Confidence
	})

	kept := make([]Box, 0, len(boxes))
	for _, cand := range boxes {
		suppressed := false
		for _, k := range kept {
			if k.ClassID != cand.ClassID {
				continue
			}
			if iou(cand, k) > iouThresh {
				suppressed = true
				break
			}
		}
		if !suppressed {
			kept = append(kept, cand)
		}
	}
	return kept
}

func iou(a, b Box) float32 {
	interX1 := maxInt(a.XMin, b.XMin)
	interY1 := maxInt(a.YMin, b.YMin)
	interX2 := minInt(a.XMax, b.XMax)
	interY2 := minInt(a.YMax, b.YMax)
	iw := interX2 - interX1
	ih := interY2 - interY1
	if iw <= 0 || ih <= 0 {
		return 0
	}
	inter := float32(iw * ih)
	areaA := float32((a.XMax - a.XMin) * (a.YMax - a.YMin))
	areaB := float32((b.XMax - b.XMin) * (b.YMax - b.YMin))
	return inter / (areaA + areaB - inter)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

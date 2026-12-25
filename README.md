# YOLO Inventory

Aplikasi inventory lokal berbasis computer vision: ambil/upload foto, deteksi objek dengan YOLOv8n (ONNX Runtime), crop setiap objek, lalu simpan semua data di SQLite dan filesystem lokal. Tanpa Python, tanpa cloud.

## Prasyarat

- Go 1.23+ (butuh CGO untuk `go-sqlite3`, jadi sediakan `gcc`)
- ONNX Runtime shared library di `lib/onnxruntime/`
- Model `models/yolov8n.onnx`

## Menjalankan

```bash
go build -o yolo-inventory .
./yolo-inventory
```

Buka:
- Camera: http://localhost:8080/camera
- Album: http://localhost:8080/album
- Label: http://localhost:8080/label
- Health: http://localhost:8080/api/health

Untuk akses kamera dari HP di jaringan yang sama, buka lewat HTTPS atau `localhost`. Browser memblokir kamera di HTTP biasa.

## Konfigurasi (environment variable)

| Variabel | Default | Keterangan |
|---|---|---|
| `PORT` | `8080` | Port HTTP |
| `DATA_DIR` | `data` | Folder data (DB, gambar, crop) |
| `MODEL_PATH` | `models/yolov8n.onnx` | Path model ONNX |
| `ORT_LIB_PATH` | dicari di `lib/onnxruntime/` | Path library ONNX Runtime |
| `WEB_DIR` | `web` | Folder halaman statis |
| `INPUT_SIZE` | `640` | Ukuran input model (kelipatan 32) |
| `CONF_THRESHOLD` | `0.25` | Ambang confidence |
| `IOU_THRESHOLD` | `0.45` | Ambang NMS |
| `MAX_UPLOAD_MB` | `20` | Batas ukuran upload |

## API

| Method | Endpoint | Fungsi |
|---|---|---|
| GET | `/api/health` | Status aplikasi |
| POST | `/api/images` | Upload (`multipart` field `image`) dan analisis gambar |
| GET | `/api/images` | Daftar album |
| GET | `/api/images/:id` | Detail gambar + deteksi |
| GET | `/api/images/:id/file` | File gambar asli |
| GET | `/api/images/:id/objects` | Daftar objek (crop) |
| DELETE | `/api/images/:id` | Hapus gambar, deteksi, dan file |
| GET | `/api/objects/:id/image` | Ambil gambar crop |
| GET | `/api/classes` | Daftar 80 kelas COCO |
| PUT | `/api/images/:id/labels` | Simpan label manual (box + kelas) untuk labeling YOLO |
| GET | `/api/training` | Data training (JSON, box YOLO ternormalisasi) |
| GET | `/api/training/download` | Unduh dataset zip (images + labels + classes.txt + data.yaml) |

## Struktur Data

```
data/
├── inventory.db
├── images/       # gambar asli
├── detections/   # metadata JSON per gambar
└── objects/      # crop per objek (PNG)
```

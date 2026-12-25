# Pemakaian API YOLO - YOLO Inventory

Dokumen ini menjelaskan cara memakai API deteksi YOLO pada aplikasi
YOLO Inventory.

## 1. Ringkasan

Model: **YOLOv8n ONNX** (80 kelas COCO).
Inference berjalan lokal via ONNX Runtime (CGO).
Server mendengarkan default di `http://localhost:8080`.

Semua endpoint berada di bawah prefix `/api`.

## 2. Endpoint Deteksi

### POST /api/detect

Menjalankan deteksi YOLO pada satu gambar. Tidak menyimpan apa pun
ke database atau filesystem. Dipakai untuk preview live dan auto-detect
labeling.

Request:
- `Content-Type: multipart/form-data`
- Field `image` (file gambar JPEG/PNG/GIF).

Response 200:
```json
{
  "width": 640,
  "height": 480,
  "detections": [
    {
      "label": "person",
      "confidence": 0.87,
      "x_min": 10,
      "y_min": 20,
      "x_max": 100,
      "y_max": 200
    }
  ]
}
```

Catatan:
- Koordinat dalam piksel gambar asli.
- Confidence ambang default 0.25 (`CONF_THRESHOLD`).
- IOU threshold default 0.45 (`IOU_THRESHOLD`).

Contoh curl:
```
curl -X POST http://localhost:8080/api/detect \
  -F "image=@foto.jpg"
```

### GET /api/classes

Mengembalikan 80 nama kelas COCO.

Response 200:
```json
{
  "classes": [
    { "id": 0, "name": "person" },
    { "id": 1, "name": "bicycle" }
  ]
}
```

## 3. Endpoint Upload + Deteksi (Simpan)

### POST /api/images

Mengunggah gambar, menjalankan deteksi, menyimpan gambar asli,
crop objek, dan metadata ke SQLite + filesystem.

Request:
- `Content-Type: multipart/form-data`
- Field wajib: `image`.
- Field opsional: `tag`, `user_id`, `gps`, `mode`, `taken_at`.

Response 201:
```json
{
  "image": {
    "id": 1,
    "filename": "123_ab.jpg",
    "original_path": "images/123_ab.jpg",
    "width": 640,
    "height": 480,
    "tag": "photo",
    "created_at": "2026-...",
    "object_count": 2,
    "image_url": "/api/images/1/file"
  },
  "detections": [
    {
      "id": 1,
      "image_id": 1,
      "class_id": 0,
      "label": "person",
      "confidence": 0.87,
      "x_min": 10,
      "y_min": 20,
      "x_max": 100,
      "y_max": 200,
      "crop_path": "objects/1_01_person.png",
      "crop_url": "/api/objects/1/image",
      "created_at": "2026-..."
    }
  ]
}
```

## 4. Konfigurasi Model

Variabel lingkungan yang mempengaruhi YOLO:

| Variabel | Default | Keterangan |
|---|---|---|
| `MODEL_PATH` | `models/yolov8n.onnx` | Path file model ONNX. |
| `ORT_LIB_PATH` | dicari di `lib/onnxruntime/` | Path library ONNX Runtime. |
| `INPUT_SIZE` | `640` | Ukuran input model (kelipatan 32). |
| `CONF_THRESHOLD` | `0.25` | Ambang confidence. |
| `IOU_THRESHOLD` | `0.45` | Ambang NMS. |

## 5. Alur Preprocessing (ringkas)

1. Gambar di-resize dengan letterbox ke `INPUT_SIZE x INPUT_SIZE`.
2. Normalisasi piksel ke 0-1 (RGB, CHW).
3. Padding warna 114/255.
4. Inference ONNX.
5. Postprocessing: pilih kelas dengan skor tertinggi per anchor,
   threshold confidence, konversi box ke koordinat asli, NMS per kelas.

## 6. Kelas COCO (80)

Daftar lengkap dapat diambil dari `GET /api/classes`.
Contoh: person, bicycle, car, motorcycle, airplane, bus, train, truck,
boat, traffic light, fire hydrant, stop sign, parking meter, bench, bird,
cat, dog, horse, sheep, cow, elephant, bear, zebra, giraffe, backpack,
umbrella, handbag, tie, suitcase, frisbee, skis, snowboard, sports ball,
kite, baseball bat, baseball glove, skateboard, surfboard, tennis racket,
bottle, wine glass, cup, fork, knife, spoon, bowl, banana, apple,
sandwich, orange, broccoli, carrot, hot dog, pizza, donut, cake, chair,
couch, potted plant, bed, dining table, toilet, tv, laptop, mouse,
remote, keyboard, cell phone, microwave, oven, toaster, sink,
refrigerator, book, clock, vase, scissors, teddy bear, hair drier,
toothbrush.

## 7. Contoh Pemakaian dari Frontend

### Live preview (camera.js)
- Setiap 700 ms ambil frame video, kirim ke `/api/detect`.
- Gambar bounding box di canvas overlay.

### Auto detect labeling (label.js)
- Ambil gambar dari `/api/images/:id/file`.
- Kirim ke `/api/detect`.
- Hasil box menjadi daftar label.

### Upload foto (camera.js sync)
- Kirim gambar ke `/api/images` agar tersimpan + terdeteksi.

## 8. Catatan

- Endpoint `/api/detect` tidak menyimpan data.
- Endpoint `/api/images` menyimpan gambar, deteksi, dan crop.
- Bounding box koordinat relatif terhadap gambar asli (piksel).
- Jika inference gagal pada upload, gambar tetap tersimpan (tanpa deteksi).

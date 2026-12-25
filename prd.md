PRD: YOLO INVENTORY

Versi: 1.0
Status: Draft
Platform: Local Web Application
Backend: Golang
AI Engine: YOLO ONNX Runtime
Database: SQLite

1. Tujuan

Membangun aplikasi inventory berbasis computer vision untuk mengambil foto, mendeteksi objek menggunakan YOLO, memisahkan objek hasil deteksi, dan menyimpan seluruh data secara lokal.

Aplikasi tidak membutuhkan cloud pada tahap pertama.

2. Ruang Lingkup V1

Hanya memiliki dua halaman utama:

A. Camera ("/camera")

Fitur:

- Mengakses kamera perangkat melalui browser.
- Mengambil foto.
- Upload foto dari galeri perangkat.
- Preview gambar.
- Menjalankan deteksi YOLO.
- Menampilkan bounding box.
- Menyimpan gambar asli.
- Menyimpan hasil deteksi.
- Menyimpan crop setiap objek.

B. Album ("/album")

Fitur:

- Menampilkan seluruh foto.
- Grid thumbnail.
- Membuka detail foto.
- Menampilkan bounding box dan label.
- Menampilkan confidence score.
- Menampilkan kumpulan objek hasil crop.
- Menampilkan jumlah objek terdeteksi.
- Menghapus foto dan hasil deteksinya.

3. Teknologi

Komponen| Teknologi
Backend| Go
HTTP Server| Gin
AI Model| YOLOv8n ONNX
Inference| ONNX Runtime
Database| SQLite
Image Processing| Go Image
Frontend| HTML + Vanilla JS
CSS| Pico.css
Storage| Local Filesystem

Tidak menggunakan Python.

4. Struktur Direktori

yolo-inventory/
├── main.go
├── go.mod
├── config/
├── models/
│   └── yolov8n.onnx
├── internal/
│   ├── camera/
│   ├── detection/
│   ├── album/
│   ├── storage/
│   └── database/
├── web/
│   ├── camera.html
│   ├── album.html
│   ├── css/
│   └── js/
├── data/
│   ├── inventory.db
│   ├── images/
│   ├── detections/
│   └── objects/
└── README.md

5. Database

Table: images

- id
- filename
- original_path
- width
- height
- created_at

Table: detections

- id
- image_id
- class_id
- label
- confidence
- x_min
- y_min
- x_max
- y_max
- crop_path
- created_at

Relasi: satu gambar memiliki banyak detection.

6. API

Method| Endpoint| Fungsi
GET| /api/health| Status aplikasi
POST| /api/images| Upload dan analisis gambar
GET| /api/images| Daftar album
GET| /api/images/:id| Detail gambar
GET| /api/images/:id/objects| Daftar objek
DELETE| /api/images/:id| Hapus gambar
GET| /api/objects/:id/image| Ambil gambar crop

7. Alur Deteksi

1. User mengambil atau mengupload gambar.
2. Backend menyimpan gambar asli.
3. YOLO melakukan inference.
4. Backend memproses bounding box.
5. Setiap objek dipotong menjadi gambar terpisah.
6. Metadata disimpan di SQLite.
7. Album menampilkan gambar dan hasil deteksi.

8. Batasan V1

- Tidak ada authentication.
- Tidak ada cloud storage.
- Tidak ada sinkronisasi.
- Tidak ada Firebase.
- Tidak ada Neon.
- Tidak ada Vercel.
- Tidak ada modul inventory transaksi.
- Tidak ada Python.

9. Tahap Pengembangan

Milestone 1: Setup Go, Gin, SQLite dan struktur proyek.

Milestone 2: Camera page dan upload gambar.

Milestone 3: Integrasi YOLO ONNX Runtime.

Milestone 4: Object cropping dan penyimpanan lokal.

Milestone 5: Album page dan detail deteksi.

Milestone 6: Testing dan optimasi.

10. Roadmap V2

- Sinkronisasi ke server.
- Cloud image storage.
- Firebase atau Neon.
- Multi-device.
- Pengelompokan objek.
- Pengembangan inventory database.

11. Kriteria Selesai

V1 dianggap selesai apabila:

- Aplikasi dapat dijalankan secara lokal.
- HP dapat mengakses kamera melalui browser.
- Gambar dapat disimpan secara permanen.
- YOLO dapat mendeteksi objek.
- Setiap objek dapat di-crop.
- Album dapat menampilkan hasil deteksi.
- Data tetap tersedia setelah aplikasi direstart.
- Aplikasi tidak membutuhkan Python.

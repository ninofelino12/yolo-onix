package database

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// Image is one row of the images table.
type Image struct {
	ID           int64  `json:"id"`
	Filename     string `json:"filename"`
	OriginalPath string `json:"original_path"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	Tag          string `json:"tag"`
	CreatedAt    string `json:"created_at"`
	ObjectCount  int    `json:"object_count"`
	ImageURL     string `json:"image_url,omitempty"`
}

// Detection is one row of the detections table.
type Detection struct {
	ID         int64   `json:"id"`
	ImageID    int64   `json:"image_id"`
	ClassID    int     `json:"class_id"`
	Label      string  `json:"label"`
	Confidence float64 `json:"confidence"`
	XMin       int     `json:"x_min"`
	YMin       int     `json:"y_min"`
	XMax       int     `json:"x_max"`
	YMax       int     `json:"y_max"`
	CropPath   string  `json:"crop_path"`
	CreatedAt  string  `json:"created_at"`
	CropURL    string  `json:"crop_url,omitempty"`
}

// DB wraps the SQLite connection.
type DB struct {
	conn *sql.DB
}

// Open opens (or creates) the SQLite database and creates the tables.
func Open(path string) (*DB, error) {
	dsn := "file:" + path + "?_foreign_keys=on&_busy_timeout=5000&_journal_mode=WAL"
	conn, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// One connection keeps SQLite away from "database is locked" errors.
	conn.SetMaxOpenConns(1)
	db := &DB{conn: conn}
	if err := db.migrate(); err != nil {
		conn.Close()
		return nil, err
	}
	return db, nil
}

func (db *DB) Close() error {
	return db.conn.Close()
}

func (db *DB) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS images (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			filename TEXT NOT NULL,
			original_path TEXT NOT NULL,
			width INTEGER NOT NULL,
			height INTEGER NOT NULL,
			tag TEXT NOT NULL DEFAULT 'photo',
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS detections (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			image_id INTEGER NOT NULL,
			class_id INTEGER NOT NULL,
			label TEXT NOT NULL,
			confidence REAL NOT NULL,
			x_min INTEGER NOT NULL,
			y_min INTEGER NOT NULL,
			x_max INTEGER NOT NULL,
			y_max INTEGER NOT NULL,
			crop_path TEXT NOT NULL,
			created_at TEXT NOT NULL,
			FOREIGN KEY (image_id) REFERENCES images(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_detections_image_id ON detections(image_id)`,
	}
	for _, s := range stmts {
		if _, err := db.conn.Exec(s); err != nil {
			return fmt.Errorf("migrate database: %w", err)
		}
	}
	// Existing databases created before the tag column existed: add it.
	if _, err := db.conn.Exec(`ALTER TABLE images ADD COLUMN tag TEXT NOT NULL DEFAULT 'photo'`); err != nil {
		if !strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
			return fmt.Errorf("migrate database: %w", err)
		}
	}
	return nil
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// CreateImage inserts an image row and sets img.ID and img.CreatedAt.
func (db *DB) CreateImage(img *Image) error {
	if img.CreatedAt == "" {
		img.CreatedAt = now()
	}
	if img.Tag == "" {
		img.Tag = "photo"
	}
	res, err := db.conn.Exec(
		`INSERT INTO images (filename, original_path, width, height, tag, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		img.Filename, img.OriginalPath, img.Width, img.Height, img.Tag, img.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert image: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("insert image: %w", err)
	}
	img.ID = id
	return nil
}

// AddDetection inserts a detection row and sets det.ID and det.CreatedAt.
func (db *DB) AddDetection(det *Detection) error {
	if det.CreatedAt == "" {
		det.CreatedAt = now()
	}
	res, err := db.conn.Exec(
		`INSERT INTO detections
			(image_id, class_id, label, confidence, x_min, y_min, x_max, y_max, crop_path, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		det.ImageID, det.ClassID, det.Label, det.Confidence,
		det.XMin, det.YMin, det.XMax, det.YMax, det.CropPath, det.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert detection: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return fmt.Errorf("insert detection: %w", err)
	}
	det.ID = id
	return nil
}

// ListImages returns all images with their object count, newest first.
func (db *DB) ListImages() ([]Image, error) {
	rows, err := db.conn.Query(
		`SELECT i.id, i.filename, i.original_path, i.width, i.height, i.tag, i.created_at,
		        (SELECT COUNT(*) FROM detections d WHERE d.image_id = i.id)
		 FROM images i ORDER BY i.id DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list images: %w", err)
	}
	defer rows.Close()

	images := make([]Image, 0)
	for rows.Next() {
		var img Image
		if err := rows.Scan(&img.ID, &img.Filename, &img.OriginalPath, &img.Width, &img.Height, &img.Tag, &img.CreatedAt, &img.ObjectCount); err != nil {
			return nil, fmt.Errorf("list images: %w", err)
		}
		images = append(images, img)
	}
	return images, rows.Err()
}

// GetImage returns one image with its object count. Returns sql.ErrNoRows if missing.
func (db *DB) GetImage(id int64) (*Image, error) {
	var img Image
	err := db.conn.QueryRow(
		`SELECT i.id, i.filename, i.original_path, i.width, i.height, i.tag, i.created_at,
		        (SELECT COUNT(*) FROM detections d WHERE d.image_id = i.id)
		 FROM images i WHERE i.id = ?`, id,
	).Scan(&img.ID, &img.Filename, &img.OriginalPath, &img.Width, &img.Height, &img.Tag, &img.CreatedAt, &img.ObjectCount)
	if err != nil {
		return nil, err
	}
	return &img, nil
}

// ListDetections returns all detections of one image, ordered by confidence (high first).
func (db *DB) ListDetections(imageID int64) ([]Detection, error) {
	rows, err := db.conn.Query(
		`SELECT id, image_id, class_id, label, confidence, x_min, y_min, x_max, y_max, crop_path, created_at
		 FROM detections WHERE image_id = ? ORDER BY confidence DESC, id ASC`, imageID,
	)
	if err != nil {
		return nil, fmt.Errorf("list detections: %w", err)
	}
	defer rows.Close()

	dets := make([]Detection, 0)
	for rows.Next() {
		var d Detection
		if err := rows.Scan(&d.ID, &d.ImageID, &d.ClassID, &d.Label, &d.Confidence,
			&d.XMin, &d.YMin, &d.XMax, &d.YMax, &d.CropPath, &d.CreatedAt); err != nil {
			return nil, fmt.Errorf("list detections: %w", err)
		}
		dets = append(dets, d)
	}
	return dets, rows.Err()
}

// GetDetection returns one detection. Returns sql.ErrNoRows if missing.
func (db *DB) GetDetection(id int64) (*Detection, error) {
	var d Detection
	err := db.conn.QueryRow(
		`SELECT id, image_id, class_id, label, confidence, x_min, y_min, x_max, y_max, crop_path, created_at
		 FROM detections WHERE id = ?`, id,
	).Scan(&d.ID, &d.ImageID, &d.ClassID, &d.Label, &d.Confidence,
		&d.XMin, &d.YMin, &d.XMax, &d.YMax, &d.CropPath, &d.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// DeleteDetections removes all detections of one image.
func (db *DB) DeleteDetections(imageID int64) error {
	_, err := db.conn.Exec(`DELETE FROM detections WHERE image_id = ?`, imageID)
	if err != nil {
		return fmt.Errorf("delete detections: %w", err)
	}
	return nil
}

// DeleteImage deletes an image and all its detections. Returns sql.ErrNoRows if missing.
func (db *DB) DeleteImage(id int64) error {
	tx, err := db.conn.Begin()
	if err != nil {
		return fmt.Errorf("delete image: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM detections WHERE image_id = ?`, id); err != nil {
		return fmt.Errorf("delete image: %w", err)
	}
	res, err := tx.Exec(`DELETE FROM images WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete image: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete image: %w", err)
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

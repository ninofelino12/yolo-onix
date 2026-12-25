package storage

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Store saves and removes files under the data directory.
type Store struct {
	DataDir string
}

// New creates the data sub-directories.
func New(dataDir string) (*Store, error) {
	s := &Store{DataDir: dataDir}
	for _, dir := range []string{"images", "detections", "objects"} {
		if err := os.MkdirAll(filepath.Join(dataDir, dir), 0o755); err != nil {
			return nil, fmt.Errorf("create data directory: %w", err)
		}
	}
	return s, nil
}

// Abs turns a stored relative path (slash separated) into a local path.
func (s *Store) Abs(rel string) string {
	return filepath.Join(s.DataDir, filepath.FromSlash(rel))
}

// SaveOriginal writes the uploaded image bytes and returns the filename and
// the relative path (for example "images/123_ab.jpg").
func (s *Store) SaveOriginal(data []byte, ext string) (filename, relPath string, err error) {
	filename = fmt.Sprintf("%d_%s%s", time.Now().UnixNano(), randomHex(4), ext)
	relPath = "images/" + filename
	if err := os.WriteFile(s.Abs(relPath), data, 0o644); err != nil {
		return "", "", fmt.Errorf("save original image: %w", err)
	}
	return filename, relPath, nil
}

// SaveCrop writes one object crop as PNG and returns its relative path.
func (s *Store) SaveCrop(img image.Image, imageID int64, index int, label string) (string, error) {
	name := fmt.Sprintf("%d_%02d_%s.png", imageID, index, sanitize(label))
	relPath := "objects/" + name
	f, err := os.Create(s.Abs(relPath))
	if err != nil {
		return "", fmt.Errorf("save crop: %w", err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		return "", fmt.Errorf("save crop: %w", err)
	}
	return relPath, nil
}

// SaveDetectionsJSON stores detection metadata as data/detections/<imageID>.json.
func (s *Store) SaveDetectionsJSON(imageID int64, payload any) error {
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("save detection metadata: %w", err)
	}
	relPath := fmt.Sprintf("detections/%d.json", imageID)
	if err := os.WriteFile(s.Abs(relPath), data, 0o644); err != nil {
		return fmt.Errorf("save detection metadata: %w", err)
	}
	return nil
}

// Remove deletes files. Missing files are ignored.
func (s *Store) Remove(relPaths ...string) {
	for _, rel := range relPaths {
		if rel == "" {
			continue
		}
		_ = os.Remove(s.Abs(rel))
	}
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

func sanitize(label string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(label) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "object"
	}
	return out
}

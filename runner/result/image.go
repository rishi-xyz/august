package result

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
)

// ErrNotImage is a screenshot that is not a PNG, JPEG or WebP image.
var ErrNotImage = errors.New("not a PNG, JPEG or WebP image")

// ImageType sniffs a screenshot's content type from its first bytes: one
// of the image types screenshots may have (PNG, JPEG, WebP).
func ImageType(path string) (string, error) {
	in, err := os.Open(path) //nolint:gosec // the run's own screenshot
	if err != nil {
		return "", fmt.Errorf("open screenshot: %w", err)
	}
	defer func() { _ = in.Close() }() // read only
	head := make([]byte, 512)
	n, err := io.ReadFull(in, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	switch ct := http.DetectContentType(head[:n]); ct {
	case "image/png", "image/jpeg", "image/webp":
		return ct, nil
	}
	return "", fmt.Errorf("%s: %w", path, ErrNotImage)
}

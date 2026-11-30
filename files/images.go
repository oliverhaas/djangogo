package files

import (
	"image"
	"io"
	"slices"

	// Register the image formats that ReadImage reads.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	// Register the image formats of golang.org/x/image as well.
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// Image describes an image file: its format and its size in pixels, the
// parts of a Pillow image that Django reads.
type Image struct {
	// Format is the name of the format, such as "png" or "jpeg", as the
	// image package names it.
	Format string
	// Width and Height are the size in pixels.
	Width, Height int
}

// ContentType returns the media type of the format, such as "image/png".
func (i *Image) ContentType() string { return "image/" + i.Format }

// imageExtensions holds the file extensions of each format that ReadImage
// reads, as Pillow registers them.
var imageExtensions = map[string][]string{
	"bmp":  {"bmp", "dib"},
	"gif":  {"gif"},
	"jpeg": {"jfif", "jpe", "jpg", "jpeg"},
	"png":  {"png", "apng"},
	"tiff": {"tif", "tiff"},
	"webp": {"webp"},
}

// ImageExtensions returns the file extensions of the image formats that
// ReadImage reads, without dots and sorted (Django's
// get_available_image_extensions).
func ImageExtensions() []string {
	var out []string
	for _, exts := range imageExtensions {
		out = append(out, exts...)
	}
	slices.Sort(out)
	return out
}

// ReadImage reads the header of an image from r and returns its format and
// size. It reads the GIF, JPEG, PNG, BMP, TIFF and WebP formats, and those
// that the program registers with image.RegisterFormat. Like Pillow's
// verify, it does not decode the pixels.
func ReadImage(r io.Reader) (*Image, error) {
	config, format, err := image.DecodeConfig(r)
	if err != nil {
		return nil, err
	}
	return &Image{Format: format, Width: config.Width, Height: config.Height}, nil
}

package httpapi

import (
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/imeghazi/jellypick/backend/internal/apierr"
)

const (
	// assetPrefix is the directory the bundler writes its hashed bundles into.
	assetPrefix = "assets/"
	// indexName is the document every browser path falls back to.
	indexName = "index.html"
	// immutableCache is how long a hashed bundle may be cached without a
	// revalidation request, which is safe because its name changes with its bytes.
	immutableCache = "public, max-age=31536000, immutable"
	// revalidateCache asks the browser to check for a new revision before reusing
	// a cached entry document, so a deploy is picked up immediately.
	revalidateCache = "no-cache"
	// noSniff stops a browser from guessing a media type the server did not send.
	noSniff = "nosniff"
)

// contentTypes maps the file extensions the interface ships to the media type
// served for them. The standard library table depends on the host configuration,
// so the types that matter are declared here.
var contentTypes = map[string]string{
	".html":  "text/html; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".mjs":   "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".json":  "application/json; charset=utf-8",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".jpg":   "image/jpeg",
	".jpeg":  "image/jpeg",
	".webp":  "image/webp",
	".ico":   "image/x-icon",
	".woff":  "font/woff",
	".woff2": "font/woff2",
	".txt":   "text/plain; charset=utf-8",
	".map":   "application/json; charset=utf-8",
}

// spaHandler serves the compiled single page application from an embedded file
// system, falling back to the entry document for the paths the client router
// owns.
type spaHandler struct {
	// files is the build output, rooted at the entry document.
	files fs.FS
	// index is the entry document, read once so every fallback needs no I/O.
	index []byte
	// logger receives the failures worth reporting.
	logger *slog.Logger
}

// newSPAHandler reads the entry document from the given file system and builds
// the handler.
//
// It returns an error when the file system holds no readable entry document,
// which means the frontend was not built, or when the logger is nil.
func newSPAHandler(files fs.FS, logger *slog.Logger) (*spaHandler, error) {
	if files == nil {
		return nil, fmt.Errorf("building the interface handler: no file system was given")
	}
	if logger == nil {
		return nil, fmt.Errorf("building the interface handler: the logger is nil")
	}

	index, err := fs.ReadFile(files, indexName)
	if err != nil {
		return nil, fmt.Errorf("reading the embedded entry document: %w", err)
	}

	return &spaHandler{files: files, index: index, logger: logger}, nil
}

// ServeHTTP writes one interface asset, or the entry document for a path the
// client router owns.
func (h *spaHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, h.logger, apierr.MethodNotAllowed("method_not_allowed",
			"only GET and HEAD are served for the interface"))
		return
	}

	name := requestPath(r.URL.Path)

	info, err := fs.Stat(h.files, name)
	if err != nil || info.IsDir() {
		h.serveMissing(w, r, name)
		return
	}

	h.serveFile(w, r, name, info)
}

// serveMissing answers a path the build output does not hold: a hashed bundle
// gets a not found, because answering it with the application shell would make
// the browser cache the wrong bytes under that name, while anything else is a
// deep link the client router resolves.
func (h *spaHandler) serveMissing(w http.ResponseWriter, r *http.Request, name string) {
	if strings.HasPrefix(name, assetPrefix) {
		writeError(w, h.logger, apierr.NotFound("asset_not_found",
			"no interface asset matches the requested path"))
		return
	}

	h.serveIndex(w, r)
}

// serveFile writes one asset with the content type and the cache policy that
// suit it.
func (h *spaHandler) serveFile(w http.ResponseWriter, r *http.Request,
	name string, info fs.FileInfo) {

	file, err := h.files.Open(name)
	if err != nil {
		h.logger.Error("opening an interface asset failed",
			"path", name, "error", err.Error())
		writeError(w, h.logger, apierr.Internal("the interface asset could not be read"))
		return
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			h.logger.Error("closing an interface asset failed",
				"path", name, "error", closeErr.Error())
		}
	}()

	seeker, ok := file.(io.ReadSeeker)
	if !ok {
		h.logger.Error("an interface asset is not seekable", "path", name)
		writeError(w, h.logger, apierr.Internal("the interface asset could not be read"))
		return
	}

	setAssetHeaders(w.Header(), name)

	modTime := info.ModTime()
	if modTime.IsZero() {
		// An embedded file system reports no modification time, and a conditional
		// request cannot be answered without one.
		modTime = time.Unix(0, 0)
	}

	http.ServeContent(w, r, path.Base(name), modTime, seeker)
}

// serveIndex writes the entry document, which is what a deep link resolves to.
func (h *spaHandler) serveIndex(w http.ResponseWriter, r *http.Request) {
	setAssetHeaders(w.Header(), indexName)
	http.ServeContent(w, r, indexName, time.Time{}, strings.NewReader(string(h.index)))
}

// setAssetHeaders writes the headers every interface response carries.
func setAssetHeaders(header http.Header, name string) {
	header.Set("Content-Type", contentTypeFor(name))
	header.Set("Cache-Control", cacheControlFor(name))
	header.Set("X-Content-Type-Options", noSniff)
}

// requestPath turns a URL path into a path relative to the file system root.
//
// A path that escapes the root is answered with the entry document, which the
// client router turns into a not found, rather than reading outside the build.
func requestPath(urlPath string) string {
	cleaned := path.Clean("/" + urlPath)
	if cleaned == "/" {
		return indexName
	}

	name := strings.TrimPrefix(cleaned, "/")
	if !fs.ValidPath(name) {
		return indexName
	}

	return name
}

// contentTypeFor reports the media type served for a file name.
func contentTypeFor(name string) string {
	extension := strings.ToLower(path.Ext(name))

	if declared, ok := contentTypes[extension]; ok {
		return declared
	}
	if detected := mime.TypeByExtension(extension); detected != "" {
		return detected
	}

	return "application/octet-stream"
}

// cacheControlFor reports the cache policy for a file name.
func cacheControlFor(name string) string {
	if strings.HasPrefix(name, assetPrefix) {
		return immutableCache
	}
	return revalidateCache
}

package api

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"hash"
	"io"
	"net/http"
	"strconv"
)

// storedFile is a large response kept gzipped, which any number of requests
// send at once without a copy of their own.
type storedFile struct {
	gzipped []byte
	// The length and the ETag of the file itself, not compressed.
	size int64
	etag string
}

// send writes the file to a client, whose other headers are set. Its length
// is announced, so that a file cut short is not taken for a whole one.
func (f *storedFile) send(w http.ResponseWriter, r *http.Request) {
	if acceptsGzip(r.Header.Values("Accept-Encoding")) {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Length", strconv.Itoa(len(f.gzipped)))
		if r.Method != http.MethodHead {
			w.Write(f.gzipped)
		}
		return
	}
	w.Header().Set("Content-Length", strconv.FormatInt(f.size, 10))
	if r.Method != http.MethodHead {
		// Decompressed as the client reads. It cannot fail: only the client
		// can, by leaving.
		if reader, err := gzip.NewReader(bytes.NewReader(f.gzipped)); err == nil {
			io.Copy(w, reader)
		}
	}
}

// fileWriter makes a storedFile from what is written to it.
type fileWriter struct {
	gzipped    bytes.Buffer
	compressor *gzip.Writer
	hash       hash.Hash
	size       int64
}

func newFileWriter() *fileWriter {
	writer := &fileWriter{hash: sha256.New()}
	writer.compressor = gzip.NewWriter(&writer.gzipped)
	return writer
}

func (w *fileWriter) Write(data []byte) (int, error) {
	w.hash.Write(data)
	w.size += int64(len(data))
	return w.compressor.Write(data)
}

func (w *fileWriter) close() (*storedFile, error) {
	if err := w.compressor.Close(); err != nil {
		return nil, err
	}
	return &storedFile{
		// Without the room the buffer had left to grow.
		gzipped: bytes.Clone(w.gzipped.Bytes()),
		size:    w.size,
		etag:    etagOf(w.hash.Sum(nil)),
	}, nil
}

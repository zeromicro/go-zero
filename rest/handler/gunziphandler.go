package handler

import (
	"compress/gzip"
	"errors"
	"net/http"
	"strings"

	"github.com/zeromicro/go-zero/rest/httpx"
)

const gzipEncoding = "gzip"

// GunzipHandler returns a middleware to gunzip http request body.
func GunzipHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Header.Get(httpx.ContentEncoding), gzipEncoding) {
			reader, err := gzip.NewReader(r.Body)
			if err != nil {
				var tooLarge *http.MaxBytesError
				if errors.As(err, &tooLarge) {
					w.WriteHeader(http.StatusRequestEntityTooLarge)
				} else {
					w.WriteHeader(http.StatusBadRequest)
				}
				return
			}

			if body, ok := r.Body.(*limitedBody); ok {
				r.Body = http.MaxBytesReader(w, reader, body.limit)
			} else {
				r.Body = reader
			}
		}

		next.ServeHTTP(w, r)
	})
}

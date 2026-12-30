package handler

import (
	"io"
	"net/http"

	"github.com/zeromicro/go-zero/rest/internal"
)

// limitedBody carries the request limit through GunzipHandler.
type limitedBody struct {
	io.ReadCloser
	limit int64
}

// MaxBytesHandler rejects oversized Content-Length values and limits body reads
// to n bytes. Reading past the limit returns *http.MaxBytesError.
func MaxBytesHandler(n int64) func(http.Handler) http.Handler {
	if n <= 0 {
		return func(next http.Handler) http.Handler {
			return next
		}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > n {
				internal.Errorf(r, "request entity too large, limit is %d, but got %d, rejected with code %d",
					n, r.ContentLength, http.StatusRequestEntityTooLarge)
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				return
			}

			r.Body = &limitedBody{ReadCloser: http.MaxBytesReader(w, r.Body, n), limit: n}
			next.ServeHTTP(w, r)
		})
	}
}

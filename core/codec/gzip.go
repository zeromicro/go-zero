package codec

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
)

const unzipLimit = 100 * 1024 * 1024 // 100MB

// errUnzipLimitExceeded indicates that the uncompressed data exceeds unzipLimit.
var errUnzipLimitExceeded = errors.New("uncompressed data exceeds the limit of 100MB")

// Gzip compresses bs.
func Gzip(bs []byte) []byte {
	var b bytes.Buffer

	w := gzip.NewWriter(&b)
	w.Write(bs)
	w.Close()

	return b.Bytes()
}

// Gunzip uncompresses bs.
// It returns an error if the uncompressed data exceeds 100MB.
func Gunzip(bs []byte) ([]byte, error) {
	return gunzip(bs, unzipLimit)
}

func gunzip(bs []byte, limit int64) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewBuffer(bs))
	if err != nil {
		return nil, err
	}
	defer r.Close()

	var c bytes.Buffer
	// read one more byte than the limit to tell oversized data from data of exactly the limit
	n, err := io.Copy(&c, io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if n > limit {
		return nil, errUnzipLimitExceeded
	}

	return c.Bytes(), nil
}

package sources

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// A sample is only a comparison hint. Positions are part of the encoding.
// Merge touching windows so small files require just one read.
const window int64 = 64 << 10

func sample(r io.ReaderAt, size int64) (string, error) {
	if size <= 0 {
		return "", nil
	}
	h := sha256.New()
	h.Write([]byte("arcade-sample-v1"))
	number := func(v int64) { h.Write(binary.BigEndian.AppendUint64(nil, uint64(v))) }
	number(size)
	buf := make([]byte, min(size, 5*window))
	read := func(start, end int64) error {
		number(start)
		number(end - start)
		b := buf[:end-start]
		if _, err := r.ReadAt(b, start); err != nil {
			return err
		}
		h.Write(b)
		return nil
	}
	last := max(size-window, 0)
	start, end := int64(0), min(size, window)
	for i := int64(1); i <= 4; i++ {
		offset := last/4*i + (last%4)*i/4
		if offset > end {
			if err := read(start, end); err != nil {
				return "", err
			}
			start = offset
		}
		end = min(size, offset+window)
	}
	if err := read(start, end); err != nil {
		return "", err
	}
	return fmt.Sprintf("v1:%x", h.Sum(nil)), nil
}

type sampleFile interface {
	io.ReaderAt
	io.Closer
	Stat() (os.FileInfo, error)
}

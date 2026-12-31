//go:build wasip1 && wasm

package wasmplugin

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"runtime/debug"
)

func init() {
	debug.SetGCPercent(50)
}

type SizedReaderAt interface {
	io.ReaderAt
	Size() int64
}

type BufferedReaderAt struct {
	r      io.ReaderAt
	size   int64
	buf    []byte
	bufOff int64
	bufLen int
}

func NewBufferedReaderAt(r io.ReaderAt, size int64, bufSize int) *BufferedReaderAt {
	if bufSize <= 0 {
		bufSize = 64 << 10
	}
	return &BufferedReaderAt{
		r:    r,
		size: size,
		buf:  make([]byte, bufSize),
	}
}

func (b *BufferedReaderAt) Size() int64 { return b.size }

func (b *BufferedReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if off < 0 || off >= b.size {
		return 0, io.EOF
	}
	avail := b.size - off
	want := len(p)
	eof := false
	if int64(want) > avail {
		want = int(avail)
		eof = true
	}
	if want >= len(b.buf) {
		total := 0
		for total < want {
			n, err := b.r.ReadAt(p[total:want], off+int64(total))
			total += n
			if err != nil {
				if err == io.EOF && total == want && !eof {
					return total, nil
				}
				return total, err
			}
			if n == 0 {
				return total, io.EOF
			}
		}
		if eof {
			return total, io.EOF
		}
		return total, nil
	}
	total := 0
	for total < want {
		cur := off + int64(total)
		if b.bufLen == 0 || cur < b.bufOff || cur >= b.bufOff+int64(b.bufLen) {
			readLen := len(b.buf)
			rem := b.size - cur
			if int64(readLen) > rem {
				readLen = int(rem)
			}
			n, err := b.r.ReadAt(b.buf[:readLen], cur)
			b.bufOff = cur
			b.bufLen = n
			if n == 0 {
				if err != nil {
					return total, err
				}
				return total, io.EOF
			}
		}
		start := int(cur - b.bufOff)
		copied := copy(p[total:want], b.buf[start:b.bufLen])
		total += copied
	}
	if eof {
		return total, io.EOF
	}
	return total, nil
}

type assetReaderAt struct {
	size int64
}

func (a assetReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= a.size {
		return 0, io.EOF
	}
	n, err := AssetReadAt(uint64(off), p)
	if err != nil {
		return 0, err
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

type fsReaderAt struct {
	path string
	size int64
}

func (f fsReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= f.size {
		return 0, io.EOF
	}
	n, err := FSReadRange(f.path, uint64(off), p)
	if err != nil {
		return 0, err
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func OpenAsset(bufSize ...int) (*BufferedReaderAt, error) {
	sz := AssetSize()
	if sz == 0 {
		return nil, errors.New("asset unavailable")
	}
	bs := 64 << 10
	if len(bufSize) > 0 && bufSize[0] > 0 {
		bs = bufSize[0]
	}
	return NewBufferedReaderAt(assetReaderAt{size: int64(sz)}, int64(sz), bs), nil
}

func OpenFile(path string, bufSize ...int) (*BufferedReaderAt, error) {
	sz, err := FSSize(path)
	if err != nil || sz == 0 {
		return nil, errors.New("file unavailable")
	}
	bs := 128 << 10
	if len(bufSize) > 0 && bufSize[0] > 0 {
		bs = bufSize[0]
	}
	return NewBufferedReaderAt(fsReaderAt{path: path, size: int64(sz)}, int64(sz), bs), nil
}

func EncodeFloat32sLE(dst []byte, vals []float32) []byte {
	need := len(vals) * 4
	if cap(dst) < need {
		dst = make([]byte, need)
	} else {
		dst = dst[:need]
	}
	for i, v := range vals {
		binary.LittleEndian.PutUint32(dst[i*4:], math.Float32bits(v))
	}
	return dst
}

func EncodeUint16sLE(dst []byte, vals []uint32) []byte {
	need := len(vals) * 2
	if cap(dst) < need {
		dst = make([]byte, need)
	} else {
		dst = dst[:need]
	}
	for i, v := range vals {
		binary.LittleEndian.PutUint16(dst[i*2:], uint16(v))
	}
	return dst
}

func EncodeUint32sLE(dst []byte, vals []uint32) []byte {
	need := len(vals) * 4
	if cap(dst) < need {
		dst = make([]byte, need)
	} else {
		dst = dst[:need]
	}
	for i, v := range vals {
		binary.LittleEndian.PutUint32(dst[i*4:], v)
	}
	return dst
}

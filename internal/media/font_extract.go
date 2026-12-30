package media

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

const (
	sfntHeaderBytes  = 12
	sfntRecordBytes  = 16
	maxExtractTables = 4096
)

// readStandaloneFontFace 从单字体文件或 TTC 集合中只读取指定 index 的单个 SFNT 面，
// 避免将整份几十 MB 的多面 TTC 集合全部读入内存
func readStandaloneFontFace(path string, index int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var magic [4]byte
	if _, err := io.ReadFull(f, magic[:]); err != nil {
		return nil, err
	}
	if string(magic[:]) != "ttcf" {
		if index != 0 {
			return nil, fmt.Errorf("font %s is not a collection", path)
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		return io.ReadAll(f)
	}

	// 1. 读取 TTC 头并定位目标 face 偏移
	var ttcHead [8]byte
	if _, err := io.ReadFull(f, ttcHead[:]); err != nil {
		return nil, err
	}
	faceCount := int(binary.BigEndian.Uint32(ttcHead[4:8]))
	if index < 0 || index >= faceCount {
		return nil, fmt.Errorf("ttc face index %d out of range (%d)", index, faceCount)
	}
	var offBuf [4]byte
	if _, err := f.ReadAt(offBuf[:], int64(12+4*index)); err != nil {
		return nil, err
	}
	faceOff := int64(binary.BigEndian.Uint32(offBuf[:]))

	// 2. 读取该 face 的 SFNT 头与表目录
	var sfntHead [sfntHeaderBytes]byte
	if _, err := f.ReadAt(sfntHead[:], faceOff); err != nil {
		return nil, err
	}
	numTables := int(binary.BigEndian.Uint16(sfntHead[4:6]))
	if numTables <= 0 || numTables > maxExtractTables {
		return nil, errors.New("invalid sfnt table count")
	}
	dirBuf := make([]byte, numTables*sfntRecordBytes)
	if _, err := f.ReadAt(dirBuf, faceOff+sfntHeaderBytes); err != nil {
		return nil, err
	}

	type tableRec struct {
		tag      [4]byte
		checksum uint32
		srcOff   int64
		length   uint32
		padded   uint32
	}
	recs := make([]tableRec, numTables)
	totalSize := uint64(sfntHeaderBytes + numTables*sfntRecordBytes)
	for i := range numTables {
		p := i * sfntRecordBytes
		var r tableRec
		copy(r.tag[:], dirBuf[p:p+4])
		r.checksum = binary.BigEndian.Uint32(dirBuf[p+4 : p+8])
		r.srcOff = int64(binary.BigEndian.Uint32(dirBuf[p+8 : p+12]))
		r.length = binary.BigEndian.Uint32(dirBuf[p+12 : p+16])
		r.padded = (r.length + 3) &^ 3
		totalSize += uint64(r.padded)
		recs[i] = r
	}
	if totalSize > 128<<20 {
		return nil, fmt.Errorf("extracted face too large: %d bytes", totalSize)
	}

	// 3. 拼装独立的单面 SFNT 字节流，仅读取该面实际引用的表数据
	out := make([]byte, totalSize)
	copy(out[:sfntHeaderBytes], sfntHead[:])
	dataCursor := uint32(sfntHeaderBytes + numTables*sfntRecordBytes)
	for i, r := range recs {
		p := sfntHeaderBytes + i*sfntRecordBytes
		copy(out[p:p+4], r.tag[:])
		binary.BigEndian.PutUint32(out[p+4:p+8], r.checksum)
		binary.BigEndian.PutUint32(out[p+8:p+12], dataCursor)
		binary.BigEndian.PutUint32(out[p+12:p+16], r.length)
		if r.length > 0 {
			if _, err := f.ReadAt(out[dataCursor:dataCursor+r.length], r.srcOff); err != nil {
				return nil, err
			}
		}
		dataCursor += r.padded
	}
	return out, nil
}

package apng

import (
	"encoding/binary"
	"hash/crc32"
	"io"
)

var pngHeader = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}

const (
	chunkIHDR = "IHDR"
	chunkIDAT = "IDAT"
	chunkIEND = "IEND"
	chunkACTL = "acTL"
	chunkFCTL = "fcTL"
	chunkFDAT = "fdAT"
)

// rawFrame maps directly to the fcTL chunk binary layout.
type rawFrame struct {
	seqNum             uint32
	width, height      uint32
	xOffset, yOffset   uint32
	delayNum, delayDen uint16
	dispOp             uint8
	blendOp            uint8
}

// readChunk reads and CRC-validates one PNG chunk. Returns io.EOF at end of stream.
func readChunk(r io.Reader) (typ string, data []byte, err error) {
	var length uint32
	if err = binary.Read(r, binary.BigEndian, &length); err != nil {
		return
	}
	h := crc32.NewIEEE()
	tr := io.TeeReader(r, h)

	typBuf := make([]byte, 4)
	if _, err = io.ReadFull(tr, typBuf); err != nil {
		return
	}
	typ = string(typBuf)
	data = make([]byte, length)
	if _, err = io.ReadFull(tr, data); err != nil {
		return
	}

	var crcVal uint32
	if err = binary.Read(r, binary.BigEndian, &crcVal); err != nil {
		return
	}
	if h.Sum32() != crcVal {
		err = ErrCRCMismatch
	}
	return
}

// writeChunk writes a PNG chunk (length + type + data + CRC-32).
func writeChunk(w io.Writer, typ string, data []byte) error {
	h := crc32.NewIEEE()
	mw := io.MultiWriter(w, h)

	if err := binary.Write(w, binary.BigEndian, uint32(len(data))); err != nil {
		return err
	}
	if _, err := mw.Write([]byte(typ)); err != nil {
		return err
	}

	if _, err := mw.Write(data); err != nil {
		return err
	}

	return binary.Write(w, binary.BigEndian, h.Sum32())
}

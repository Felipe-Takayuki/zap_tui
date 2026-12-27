package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"

	"golang.org/x/image/webp"
)

func isRIFFWebP(data []byte) bool {
	return len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP"
}

// IsAnimatedWebP inspeciona o container RIFF/WEBP e informa se trata de um WebP animado.
func IsAnimatedWebP(data []byte) bool {
	if !isRIFFWebP(data) {
		return false
	}

	offset := 12
	for offset+8 <= len(data) {
		fourCC := string(data[offset : offset+4])
		chunkSize := binary.LittleEndian.Uint32(data[offset+4 : offset+8])
		payloadStart := offset + 8
		if uint64(payloadStart)+uint64(chunkSize) > uint64(len(data)) {
			break
		}

		switch fourCC {
		case "ANIM", "ANMF":
			return true
		case "VP8X":
			if chunkSize >= 1 && data[payloadStart]&0x02 != 0 {
				return true
			}
		}

		offset = payloadStart + int(chunkSize) + int(chunkSize&1)
	}
	return false
}

// DecodeWebPFirstFrame decodifica um WebP estático ou o primeiro quadro de um WebP animado/estendido.
func DecodeWebPFirstFrame(data []byte) (image.Image, error) {
	if img, err := webp.Decode(bytes.NewReader(data)); err == nil {
		return img, nil
	}

	if !isRIFFWebP(data) {
		return nil, errors.New("dados não correspondem a um container RIFF/WEBP válido")
	}

	var (
		firstANMF    []byte
		alphChunk    []byte
		vp8Chunk     []byte
		canvasWidth  uint32
		canvasHeight uint32
	)

	offset := 12
	for offset+8 <= len(data) {
		fourCC := string(data[offset : offset+4])
		chunkSize := binary.LittleEndian.Uint32(data[offset+4 : offset+8])
		payloadStart := offset + 8
		if uint64(payloadStart)+uint64(chunkSize) > uint64(len(data)) {
			break
		}
		payloadEnd := payloadStart + int(chunkSize)
		paddedEnd := payloadEnd + int(chunkSize&1)
		if paddedEnd > len(data) {
			paddedEnd = len(data)
		}

		switch fourCC {
		case "VP8X":
			if chunkSize >= 10 {
				canvasWidth = readUint24LE(data[payloadStart+4:payloadStart+7]) + 1
				canvasHeight = readUint24LE(data[payloadStart+7:payloadStart+10]) + 1
			}
		case "ANMF":
			if len(firstANMF) == 0 {
				firstANMF = data[payloadStart:payloadEnd]
			}
		case "ALPH":
			if len(alphChunk) == 0 {
				alphChunk = data[offset:paddedEnd]
			}
		case "VP8 ", "VP8L":
			if len(vp8Chunk) == 0 {
				vp8Chunk = data[offset:paddedEnd]
			}
		}

		offset = payloadStart + int(chunkSize) + int(chunkSize&1)
	}

	// Caso exista quadro ANMF, extrai o primeiro quadro pulando seu cabeçalho de 16 bytes.
	if len(firstANMF) > 16 {
		frameW := readUint24LE(firstANMF[6:9]) + 1
		frameH := readUint24LE(firstANMF[9:12]) + 1
		frameAlph, frameVP8 := extractFrameChunks(firstANMF[16:])
		if len(frameVP8) > 0 {
			rebuilt := buildSingleFrameWebP(frameW, frameH, frameAlph, frameVP8)
			if img, err := webp.Decode(bytes.NewReader(rebuilt)); err == nil {
				return img, nil
			}
		}
	}

	// Caso haja chunks VP8 /VP8L (com ou sem ALPH) fora de ANMF (ex.: com EXIF/ICCP/XMP).
	if len(vp8Chunk) > 0 {
		rebuilt := buildSingleFrameWebP(canvasWidth, canvasHeight, alphChunk, vp8Chunk)
		if img, err := webp.Decode(bytes.NewReader(rebuilt)); err == nil {
			return img, nil
		}
	}

	return nil, errors.New("falha ao decodificar quadro WebP")
}

func extractFrameChunks(frameData []byte) (alphChunk, vp8Chunk []byte) {
	offset := 0
	for offset+8 <= len(frameData) {
		fourCC := string(frameData[offset : offset+4])
		chunkSize := binary.LittleEndian.Uint32(frameData[offset+4 : offset+8])
		payloadStart := offset + 8
		if uint64(payloadStart)+uint64(chunkSize) > uint64(len(frameData)) {
			break
		}
		paddedEnd := payloadStart + int(chunkSize) + int(chunkSize&1)
		if paddedEnd > len(frameData) {
			paddedEnd = len(frameData)
		}

		switch fourCC {
		case "ALPH":
			if len(alphChunk) == 0 {
				alphChunk = frameData[offset:paddedEnd]
			}
		case "VP8 ", "VP8L":
			if len(vp8Chunk) == 0 {
				vp8Chunk = frameData[offset:paddedEnd]
			}
		}

		offset = payloadStart + int(chunkSize) + int(chunkSize&1)
	}
	return alphChunk, vp8Chunk
}

func buildSingleFrameWebP(width, height uint32, alphChunk, vp8Chunk []byte) []byte {
	var body bytes.Buffer
	body.WriteString("WEBP")

	if len(alphChunk) > 0 && width > 0 && height > 0 {
		var vp8x [18]byte
		copy(vp8x[0:4], "VP8X")
		binary.LittleEndian.PutUint32(vp8x[4:8], 10)
		vp8x[8] = 0x10 // flag de canal alpha
		writeUint24LE(vp8x[12:15], width-1)
		writeUint24LE(vp8x[15:18], height-1)
		body.Write(vp8x[:])
		body.Write(alphChunk)
		if len(alphChunk)%2 != 0 {
			body.WriteByte(0)
		}
	}

	body.Write(vp8Chunk)
	if len(vp8Chunk)%2 != 0 {
		body.WriteByte(0)
	}

	var out bytes.Buffer
	out.Grow(8 + body.Len())
	out.WriteString("RIFF")
	var sizeBuf [4]byte
	binary.LittleEndian.PutUint32(sizeBuf[:], uint32(body.Len()))
	out.Write(sizeBuf[:])
	out.Write(body.Bytes())
	return out.Bytes()
}

func readUint24LE(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16
}

func writeUint24LE(dst []byte, v uint32) {
	dst[0] = byte(v)
	dst[1] = byte(v >> 8)
	dst[2] = byte(v >> 16)
}

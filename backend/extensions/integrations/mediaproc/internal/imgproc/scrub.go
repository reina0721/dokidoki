package imgproc

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"

	"github.com/disintegration/imaging"

	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
)

const pngSignature = "\x89PNG\r\n\x1a\n"

// scrubOriginalEXIF writes an EXIF-scrubbed copy of inputPath into outputDir
// named "scrubbed_original<ext>". JPEG and PNG files are scrubbed losslessly by
// walking segments/chunks without recompressing pixel data; other formats fall
// back to a clean PNG re-encode via imaging.
func scrubOriginalEXIF(inputPath, outputDir string, decoded image.Image) (string, error) {
	inFile, err := os.Open(inputPath)
	if err != nil {
		return "", fmt.Errorf("%w: open image for exif scrub: %v", mediaprocport.ErrInvalidMedia, err)
	}
	defer func() {
		_ = inFile.Close() // Read-only source image descriptor close error cannot affect scrubbed output.
	}()

	var magic [8]byte
	n, err := io.ReadFull(inFile, magic[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", fmt.Errorf("%w: read image magic for exif scrub: %v", mediaprocport.ErrInvalidMedia, err)
	}
	head := magic[:n]

	switch {
	case len(head) >= 2 && head[0] == 0xFF && head[1] == 0xD8:
		if _, err := inFile.Seek(0, io.SeekStart); err != nil {
			return "", fmt.Errorf("%w: rewind jpeg for exif scrub: %v", mediaprocport.ErrInvalidMedia, err)
		}
		outPath := filepath.Join(outputDir, "scrubbed_original.jpg")
		if err := scrubToFile(outPath, inFile, scrubJPEGStream); err != nil {
			return "", err
		}
		return outPath, nil

	case len(head) >= 8 && string(head[:8]) == pngSignature:
		if _, err := inFile.Seek(0, io.SeekStart); err != nil {
			return "", fmt.Errorf("%w: rewind png for exif scrub: %v", mediaprocport.ErrInvalidMedia, err)
		}
		outPath := filepath.Join(outputDir, "scrubbed_original.png")
		if err := scrubToFile(outPath, inFile, scrubPNGStream); err != nil {
			return "", err
		}
		return outPath, nil

	default:
		img := decoded
		if img == nil {
			img, err = decodeAutoOriented(inputPath)
			if err != nil {
				return "", err
			}
		}
		outPath := filepath.Join(outputDir, "scrubbed_original.png")
		if err := writeCleanPNGViaImaging(outPath, img); err != nil {
			return "", err
		}
		return outPath, nil
	}
}

func scrubToFile(outPath string, src io.Reader, scrubFn func(*bufio.Reader, *bufio.Writer) error) error {
	outFile, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create scrubbed image %s: %w", outPath, err)
	}

	br := bufio.NewReaderSize(src, 32*1024)
	bw := bufio.NewWriterSize(outFile, 32*1024)
	if err := scrubFn(br, bw); err != nil {
		_ = outFile.Close()    // Close follows failed scrub before deleting partial output.
		_ = os.Remove(outPath) // Partial scrubbed output is deleted after stream error.
		return err
	}
	if err := bw.Flush(); err != nil {
		_ = outFile.Close()    // Close follows failed flush before deleting partial output.
		_ = os.Remove(outPath) // Partial scrubbed output is deleted after flush error.
		return fmt.Errorf("flush scrubbed image %s: %w", outPath, err)
	}
	if err := outFile.Close(); err != nil {
		_ = os.Remove(outPath) // Partial scrubbed output is deleted after close error.
		return fmt.Errorf("close scrubbed image %s: %w", outPath, err)
	}
	return nil
}

func writeCleanPNGViaImaging(outPath string, img image.Image) error {
	outFile, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create scrubbed png %s: %w", outPath, err)
	}
	if err := imaging.Encode(outFile, img, imaging.PNG); err != nil {
		_ = outFile.Close()    // Close follows failed imaging PNG encode before deleting partial output.
		_ = os.Remove(outPath) // Partial scrubbed PNG output is deleted after encode error.
		return fmt.Errorf("encode scrubbed png %s: %w", outPath, err)
	}
	if err := outFile.Close(); err != nil {
		_ = os.Remove(outPath) // Partial scrubbed PNG output is deleted after close error.
		return fmt.Errorf("close scrubbed png %s: %w", outPath, err)
	}
	return nil
}

// scrubJPEGStream losslessly strips APP1 (EXIF/XMP), APP13 (IPTC/Photoshop),
// and COM (comment) segments while preserving APP0, APP2 ICC profile, SOF*,
// DQT, DHT, DRI, SOS, entropy scan data, and EOI bit-for-bit.
func scrubJPEGStream(r *bufio.Reader, w *bufio.Writer) error {
	var soi [2]byte
	if _, err := io.ReadFull(r, soi[:]); err != nil {
		return fmt.Errorf("%w: read jpeg soi: %v", mediaprocport.ErrInvalidMedia, err)
	}
	if soi[0] != 0xFF || soi[1] != 0xD8 {
		return fmt.Errorf("%w: missing jpeg soi marker", mediaprocport.ErrInvalidMedia)
	}
	if _, err := w.Write(soi[:]); err != nil {
		return fmt.Errorf("write jpeg soi: %w", err)
	}

	var (
		hasPending    bool
		pendingMarker byte
		sawSOS        bool
		lenBuf        [2]byte
	)

	for {
		var marker byte
		if hasPending {
			marker = pendingMarker
			hasPending = false
		} else {
			b, err := r.ReadByte()
			if errors.Is(err, io.EOF) {
				if sawSOS {
					return nil
				}
				return fmt.Errorf("%w: unexpected eof before jpeg scan", mediaprocport.ErrInvalidMedia)
			}
			if err != nil {
				return fmt.Errorf("read jpeg marker prefix: %w", err)
			}
			if b != 0xFF {
				return fmt.Errorf("%w: invalid jpeg marker prefix 0x%02x", mediaprocport.ErrInvalidMedia, b)
			}
			for {
				b, err = r.ReadByte()
				if err != nil {
					return fmt.Errorf("%w: truncated jpeg marker: %v", mediaprocport.ErrInvalidMedia, err)
				}
				if b != 0xFF {
					marker = b
					break
				}
			}
		}

		if marker == 0x00 {
			return fmt.Errorf("%w: unexpected stuffed 0xFF00 outside jpeg scan", mediaprocport.ErrInvalidMedia)
		}

		if marker == 0xD9 { // EOI
			if !sawSOS {
				return fmt.Errorf("%w: jpeg eoi before scan data", mediaprocport.ErrInvalidMedia)
			}
			if _, err := w.Write([]byte{0xFF, 0xD9}); err != nil {
				return fmt.Errorf("write jpeg eoi: %w", err)
			}
			return nil
		}

		// Standalone markers without length payload.
		if marker == 0xD8 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			if _, err := w.Write([]byte{0xFF, marker}); err != nil {
				return fmt.Errorf("write jpeg standalone marker 0x%02x: %w", marker, err)
			}
			continue
		}

		if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
			return fmt.Errorf("%w: read jpeg segment 0xFF%02X length: %v", mediaprocport.ErrInvalidMedia, marker, err)
		}
		segLen := int(binary.BigEndian.Uint16(lenBuf[:]))
		if segLen < 2 {
			return fmt.Errorf("%w: invalid jpeg segment 0xFF%02X length %d", mediaprocport.ErrInvalidMedia, marker, segLen)
		}
		payloadLen := int64(segLen - 2)

		if shouldDropJPEGMarker(marker) {
			if _, err := io.CopyN(io.Discard, r, payloadLen); err != nil {
				return fmt.Errorf("%w: skip jpeg metadata segment 0xFF%02X: %v", mediaprocport.ErrInvalidMedia, marker, err)
			}
			continue
		}

		if _, err := w.Write([]byte{0xFF, marker, lenBuf[0], lenBuf[1]}); err != nil {
			return fmt.Errorf("write jpeg segment 0xFF%02X header: %w", marker, err)
		}
		if _, err := io.CopyN(w, r, payloadLen); err != nil {
			return fmt.Errorf("%w: copy jpeg segment 0xFF%02X payload: %v", mediaprocport.ErrInvalidMedia, marker, err)
		}

		if marker == 0xDA { // SOS followed by entropy-coded scan data
			sawSOS = true
			next, found, err := copyJPEGEntropyScan(r, w)
			if err != nil {
				return err
			}
			if !found {
				return nil
			}
			pendingMarker = next
			hasPending = true
		}
	}
}

func copyJPEGEntropyScan(r *bufio.Reader, w *bufio.Writer) (nextMarker byte, found bool, err error) {
	for {
		chunk, sliceErr := r.ReadSlice(0xFF)
		switch {
		case errors.Is(sliceErr, bufio.ErrBufferFull):
			if _, wErr := w.Write(chunk); wErr != nil {
				return 0, false, fmt.Errorf("write jpeg scan data: %w", wErr)
			}
			continue
		case errors.Is(sliceErr, io.EOF):
			if len(chunk) > 0 {
				if _, wErr := w.Write(chunk); wErr != nil {
					return 0, false, fmt.Errorf("write trailing jpeg scan data: %w", wErr)
				}
			}
			return 0, false, nil
		case sliceErr != nil:
			return 0, false, fmt.Errorf("read jpeg scan data: %w", sliceErr)
		}

		// chunk ends with 0xFF; write all bytes preceding 0xFF first.
		if len(chunk) > 1 {
			if _, wErr := w.Write(chunk[:len(chunk)-1]); wErr != nil {
				return 0, false, fmt.Errorf("write jpeg scan segment: %w", wErr)
			}
		}

		ffCount := 1
		var b byte
		for {
			b, err = r.ReadByte()
			if errors.Is(err, io.EOF) {
				for range ffCount {
					if wErr := w.WriteByte(0xFF); wErr != nil {
						return 0, false, fmt.Errorf("write trailing jpeg 0xFF: %w", wErr)
					}
				}
				return 0, false, nil
			}
			if err != nil {
				return 0, false, fmt.Errorf("read jpeg scan marker byte: %w", err)
			}
			if b != 0xFF {
				break
			}
			ffCount++
		}

		// Stuffed 0xFF00 literal or RST0..RST7 marker stays inside entropy scan data.
		if b == 0x00 || (b >= 0xD0 && b <= 0xD7) {
			for range ffCount {
				if wErr := w.WriteByte(0xFF); wErr != nil {
					return 0, false, fmt.Errorf("write jpeg scan 0xFF: %w", wErr)
				}
			}
			if wErr := w.WriteByte(b); wErr != nil {
				return 0, false, fmt.Errorf("write jpeg scan escaped byte: %w", wErr)
			}
			continue
		}

		return b, true, nil
	}
}

func shouldDropJPEGMarker(marker byte) bool {
	switch marker {
	case 0xE1, // APP1 (EXIF / XMP)
		0xED, // APP13 (IPTC / Photoshop IRB)
		0xFE: // COM (Comment)
		return true
	default:
		return false
	}
}

// scrubPNGStream losslessly strips eXIf, tEXt, iTXt, and zTXt chunks while
// preserving IHDR, PLTE, iCCP, sRGB, gAMA, cHRM, tRNS, IDAT, and IEND chunks
// bit-for-bit with their original CRCs.
func scrubPNGStream(r *bufio.Reader, w *bufio.Writer) error {
	var sig [8]byte
	if _, err := io.ReadFull(r, sig[:]); err != nil {
		return fmt.Errorf("%w: read png signature: %v", mediaprocport.ErrInvalidMedia, err)
	}
	if string(sig[:]) != pngSignature {
		return fmt.Errorf("%w: invalid png signature", mediaprocport.ErrInvalidMedia)
	}
	if _, err := w.Write(sig[:]); err != nil {
		return fmt.Errorf("write png signature: %w", err)
	}

	var (
		hdr     [8]byte
		sawIHDR bool
		sawIEND bool
	)

	for {
		_, err := io.ReadFull(r, hdr[:])
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("%w: read png chunk header: %v", mediaprocport.ErrInvalidMedia, err)
		}

		chunkLen := binary.BigEndian.Uint32(hdr[:4])
		if chunkLen > 0x7FFFFFFF {
			return fmt.Errorf("%w: png chunk length %d exceeds spec limit", mediaprocport.ErrInvalidMedia, chunkLen)
		}
		chunkType := string(hdr[4:8])
		bodyAndCRC := int64(chunkLen) + 4

		if chunkType == "IHDR" {
			sawIHDR = true
		}

		if shouldDropPNGChunk(chunkType) {
			if _, err := io.CopyN(io.Discard, r, bodyAndCRC); err != nil {
				return fmt.Errorf("%w: skip png metadata chunk %q: %v", mediaprocport.ErrInvalidMedia, chunkType, err)
			}
			continue
		}

		if _, err := w.Write(hdr[:]); err != nil {
			return fmt.Errorf("write png chunk %q header: %w", chunkType, err)
		}
		if _, err := io.CopyN(w, r, bodyAndCRC); err != nil {
			return fmt.Errorf("%w: copy png chunk %q payload: %v", mediaprocport.ErrInvalidMedia, chunkType, err)
		}

		if chunkType == "IEND" {
			sawIEND = true
			break
		}
	}

	if !sawIHDR || !sawIEND {
		return fmt.Errorf("%w: incomplete png stream (ihdr=%v iend=%v)", mediaprocport.ErrInvalidMedia, sawIHDR, sawIEND)
	}
	return nil
}

func shouldDropPNGChunk(chunkType string) bool {
	switch chunkType {
	case "eXIf", "tEXt", "iTXt", "zTXt":
		return true
	default:
		return false
	}
}

package imgproc_test

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/mediaproc/internal/imgproc"
)

type tiffEntry struct {
	tag   uint16
	typ   uint16
	count uint32
	data  []byte // raw little-endian payload bytes
}

func tiffASCII(tag uint16, s string) tiffEntry {
	b := append([]byte(s), 0)
	return tiffEntry{tag: tag, typ: 2, count: uint32(len(b)), data: b}
}

func tiffShort(tag uint16, v uint16) tiffEntry {
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], v)
	return tiffEntry{tag: tag, typ: 3, count: 1, data: b[:]}
}

func tiffLong(tag uint16, v uint32) tiffEntry {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	return tiffEntry{tag: tag, typ: 4, count: 1, data: b[:]}
}

func tiffRational(tag uint16, num, den uint32) tiffEntry {
	var b [8]byte
	binary.LittleEndian.PutUint32(b[0:4], num)
	binary.LittleEndian.PutUint32(b[4:8], den)
	return tiffEntry{tag: tag, typ: 5, count: 1, data: b[:]}
}

func tiffRationals(tag uint16, pairs [][2]uint32) tiffEntry {
	b := make([]byte, len(pairs)*8)
	for i, p := range pairs {
		binary.LittleEndian.PutUint32(b[i*8:i*8+4], p[0])
		binary.LittleEndian.PutUint32(b[i*8+4:i*8+8], p[1])
	}
	return tiffEntry{tag: tag, typ: 5, count: uint32(len(pairs)), data: b}
}

// buildTIFFEXIF constructs a valid little-endian TIFF structure with IFD0 and
// optional ExifIFD, GPSInfoIFD, and InteroperabilityIFD sub-directories.
func buildTIFFEXIF(ifd0, exifIFD, gpsIFD, interopIFD []tiffEntry) []byte {
	var buf bytes.Buffer
	// Header: "II", 42, offset to IFD0 (8).
	buf.WriteString("II")
	_ = binary.Write(&buf, binary.LittleEndian, uint16(42)) // Byte-buffer writes never return errors.
	_ = binary.Write(&buf, binary.LittleEndian, uint32(8))  // Byte-buffer writes never return errors.

	writeIFD := func(entries []tiffEntry, pointerFixups map[uint16]*int) {
		_ = binary.Write(&buf, binary.LittleEndian, uint16(len(entries))) // Byte-buffer writes never return errors.
		type deferredValue struct {
			offsetPos int
			data      []byte
		}
		var deferred []deferredValue
		for _, e := range entries {
			_ = binary.Write(&buf, binary.LittleEndian, e.tag)   // Byte-buffer writes never return errors.
			_ = binary.Write(&buf, binary.LittleEndian, e.typ)   // Byte-buffer writes never return errors.
			_ = binary.Write(&buf, binary.LittleEndian, e.count) // Byte-buffer writes never return errors.
			if ptrSlot, ok := pointerFixups[e.tag]; ok {
				*ptrSlot = buf.Len()
				_ = binary.Write(&buf, binary.LittleEndian, uint32(0)) // Byte-buffer writes never return errors.
				continue
			}
			if len(e.data) <= 4 {
				var inline [4]byte
				copy(inline[:], e.data)
				buf.Write(inline[:])
			} else {
				deferred = append(deferred, deferredValue{offsetPos: buf.Len(), data: e.data})
				_ = binary.Write(&buf, binary.LittleEndian, uint32(0)) // Byte-buffer writes never return errors.
			}
		}
		// Next IFD offset = 0 (no IFD1).
		_ = binary.Write(&buf, binary.LittleEndian, uint32(0)) // Byte-buffer writes never return errors.

		for _, dv := range deferred {
			valOffset := uint32(buf.Len())
			buf.Write(dv.data)
			if len(dv.data)%2 == 1 {
				buf.WriteByte(0)
			}
			raw := buf.Bytes()
			binary.LittleEndian.PutUint32(raw[dv.offsetPos:dv.offsetPos+4], valOffset)
		}
	}

	rootEntries := append([]tiffEntry(nil), ifd0...)
	var exifPtrPos, gpsPtrPos int
	rootFixups := map[uint16]*int{}
	if len(exifIFD) > 0 || len(interopIFD) > 0 {
		rootEntries = append(rootEntries, tiffLong(0x8769, 0))
		rootFixups[0x8769] = &exifPtrPos
	}
	if len(gpsIFD) > 0 {
		rootEntries = append(rootEntries, tiffLong(0x8825, 0))
		rootFixups[0x8825] = &gpsPtrPos
	}
	writeIFD(rootEntries, rootFixups)

	if len(exifIFD) > 0 || len(interopIFD) > 0 {
		exifStart := uint32(buf.Len())
		binary.LittleEndian.PutUint32(buf.Bytes()[exifPtrPos:exifPtrPos+4], exifStart)
		subEntries := append([]tiffEntry(nil), exifIFD...)
		var interopPtrPos int
		exifFixups := map[uint16]*int{}
		if len(interopIFD) > 0 {
			subEntries = append(subEntries, tiffLong(0xa005, 0))
			exifFixups[0xa005] = &interopPtrPos
		}
		writeIFD(subEntries, exifFixups)
		if len(interopIFD) > 0 {
			interopStart := uint32(buf.Len())
			binary.LittleEndian.PutUint32(buf.Bytes()[interopPtrPos:interopPtrPos+4], interopStart)
			writeIFD(interopIFD, nil)
		}
	}

	if len(gpsIFD) > 0 {
		gpsStart := uint32(buf.Len())
		binary.LittleEndian.PutUint32(buf.Bytes()[gpsPtrPos:gpsPtrPos+4], gpsStart)
		writeIFD(gpsIFD, nil)
	}

	return buf.Bytes()
}

func makeJPEGSegment(marker byte, payload []byte) []byte {
	var seg bytes.Buffer
	seg.Write([]byte{0xFF, marker})
	_ = binary.Write(&seg, binary.BigEndian, uint16(len(payload)+2)) // Byte-buffer writes never return errors.
	seg.Write(payload)
	return seg.Bytes()
}

func makePNGChunk(chunkType string, data []byte) []byte {
	var chunk bytes.Buffer
	_ = binary.Write(&chunk, binary.BigEndian, uint32(len(data))) // Byte-buffer writes never return errors.
	chunk.WriteString(chunkType)
	chunk.Write(data)
	crc := crc32.NewIEEE()
	_, _ = crc.Write([]byte(chunkType))                     // Hash writes never return errors.
	_, _ = crc.Write(data)                                  // Hash writes never return errors.
	_ = binary.Write(&chunk, binary.BigEndian, crc.Sum32()) // Byte-buffer writes never return errors.
	return chunk.Bytes()
}

func injectPNGChunksAfterIHDR(t *testing.T, rawPNG []byte, chunks ...[]byte) []byte {
	t.Helper()
	// PNG signature (8 bytes) + IHDR chunk (4 len + 4 type + 13 data + 4 crc = 25 bytes).
	if len(rawPNG) < 33 || string(rawPNG[12:16]) != "IHDR" {
		t.Fatal("invalid base PNG")
	}
	ihdrEnd := 8 + 12 + int(binary.BigEndian.Uint32(rawPNG[8:12]))
	var out bytes.Buffer
	out.Write(rawPNG[:ihdrEnd])
	for _, ch := range chunks {
		out.Write(ch)
	}
	out.Write(rawPNG[ihdrEnd:])
	return out.Bytes()
}

func encodeSolidJPEG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 92}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func encodeSolidPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestExtractEXIFAndGPSStrippingFromJPEG(t *testing.T) {
	tmp := t.TempDir()
	baseJPEG := encodeSolidJPEG(t, 64, 48, color.RGBA{R: 40, G: 120, B: 200, A: 255})

	tiff := buildTIFFEXIF(
		[]tiffEntry{
			tiffASCII(0x010f, "SONY"),
			tiffASCII(0x0110, "ILCE-7M4"),
			tiffShort(0x0112, 1),
		},
		[]tiffEntry{
			tiffRational(0x829a, 1, 250),             // ExposureTime 1/250
			tiffRational(0x829d, 28, 10),             // FNumber f/2.8
			tiffShort(0x8827, 400),                   // ISO 400
			tiffASCII(0x9003, "2026:05:10 14:30:00"), // DateTimeOriginal
			tiffASCII(0x9011, "+08:00"),              // OffsetTimeOriginal
			tiffRational(0x920a, 50, 1),              // FocalLength 50mm
			tiffShort(0xa001, 1),                     // ColorSpace sRGB
			tiffASCII(0xa434, "FE 50mm F1.2 GM"),     // LensModel
		},
		[]tiffEntry{
			tiffASCII(0x0001, "N"),
			tiffRationals(0x0002, [][2]uint32{{35, 1}, {41, 1}, {22, 1}}),
			tiffASCII(0x0003, "E"),
			tiffRationals(0x0004, [][2]uint32{{139, 1}, {41, 1}, {30, 1}}),
		},
		nil,
	)

	var jpegWithEXIF bytes.Buffer
	jpegWithEXIF.Write(baseJPEG[:2])
	jpegWithEXIF.Write(makeJPEGSegment(0xE1, append([]byte("Exif\x00\x00"), tiff...)))
	jpegWithEXIF.Write(baseJPEG[2:])

	inPath := filepath.Join(tmp, "camera.jpg")
	if err := os.WriteFile(inPath, jpegWithEXIF.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	engine := imgproc.New(67108864, nil)
	res, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath:   inPath,
		ExtractEXIF: true,
		StripGPS:    true,
	})
	if err != nil {
		t.Fatalf("ProcessImage failed: %v", err)
	}
	if len(res.Variants) != 0 {
		t.Fatalf("expected 0 variants when Sizes is empty and ExtractEXIF is set, got %d", len(res.Variants))
	}
	if res.EXIF == nil {
		t.Fatal("expected non-nil EXIF metadata")
	}

	wantTakenAt := time.Date(2026, 5, 10, 14, 30, 0, 0, time.FixedZone("+08", 8*3600)).UnixMilli()
	want := mediaprocport.EXIFMetadata{
		Make:         "SONY",
		Model:        "ILCE-7M4",
		LensModel:    "FE 50mm F1.2 GM",
		FocalLength:  "50mm",
		Aperture:     "f/2.8",
		ExposureTime: "1/250",
		ISO:          400,
		TakenAt:      wantTakenAt,
		Orientation:  1,
		ColorSpace:   "sRGB",
		HasGPS:       true,
		GPSScrubbed:  true,
	}
	if *res.EXIF != want {
		t.Fatalf("EXIF mismatch:\n got: %+v\nwant: %+v", *res.EXIF, want)
	}

	// Verify StripGPS=false and ScrubOriginalEXIF=false keeps HasGPS=true and GPSScrubbed=false.
	resNoStrip, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath:   inPath,
		ExtractEXIF: true,
		StripGPS:    false,
	})
	if err != nil {
		t.Fatalf("ProcessImage without StripGPS failed: %v", err)
	}
	if resNoStrip.EXIF == nil || !resNoStrip.EXIF.HasGPS || resNoStrip.EXIF.GPSScrubbed {
		t.Fatalf("expected HasGPS=true GPSScrubbed=false, got %+v", resNoStrip.EXIF)
	}
}

func TestExtractEXIFInteroperabilityIFDDoesNotTriggerFalseGPSAndCreateDateFallback(t *testing.T) {
	tmp := t.TempDir()
	baseJPEG := encodeSolidJPEG(t, 40, 40, color.RGBA{R: 100, G: 100, B: 100, A: 255})

	tiff := buildTIFFEXIF(
		[]tiffEntry{
			tiffASCII(0x010f, "Canon"),
			tiffASCII(0x0110, "EOS R5"),
		},
		[]tiffEntry{
			tiffRational(0x829a, 15, 10),             // ExposureTime 1.5s
			tiffRational(0x829d, 4, 1),               // FNumber f/4
			tiffShort(0x8827, 800),                   // ISO 800
			tiffASCII(0x9004, "2026:03:01 09:15:30"), // CreateDate (UTC fallback)
			tiffRational(0x920a, 245, 10),            // FocalLength 24.5mm
			tiffShort(0xa001, 65535),                 // ColorSpace Uncalibrated
		},
		nil,
		// InteroperabilityIFD tag 0x0001 ("R98") collides with GPSLatitudeRef in flat tag tables.
		[]tiffEntry{
			tiffASCII(0x0001, "R98"),
		},
	)

	var buf bytes.Buffer
	buf.Write(baseJPEG[:2])
	buf.Write(makeJPEGSegment(0xE1, append([]byte("Exif\x00\x00"), tiff...)))
	buf.Write(baseJPEG[2:])

	inPath := filepath.Join(tmp, "interop.jpg")
	if err := os.WriteFile(inPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	engine := imgproc.New(67108864, nil)
	res, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath:   inPath,
		ExtractEXIF: true,
		StripGPS:    true,
	})
	if err != nil {
		t.Fatalf("ProcessImage failed: %v", err)
	}
	if res.EXIF == nil {
		t.Fatal("expected non-nil EXIF")
	}
	if res.EXIF.HasGPS || res.EXIF.GPSScrubbed {
		t.Fatalf("InteroperabilityIFD triggered false GPS detection: %+v", res.EXIF)
	}
	wantTS := time.Date(2026, 3, 1, 9, 15, 30, 0, time.UTC).UnixMilli()
	if res.EXIF.TakenAt != wantTS {
		t.Fatalf("TakenAt = %d, want %d", res.EXIF.TakenAt, wantTS)
	}
	if res.EXIF.ExposureTime != "1.5s" || res.EXIF.Aperture != "f/4" || res.EXIF.FocalLength != "24.5mm" || res.EXIF.ColorSpace != "Uncalibrated" {
		t.Fatalf("unexpected EXIF fields: %+v", *res.EXIF)
	}
}

func TestLosslessJPEGScrubPreservesPixelsAndICCWhileDroppingMetadata(t *testing.T) {
	tmp := t.TempDir()
	baseJPEG := encodeSolidJPEG(t, 80, 60, color.RGBA{R: 180, G: 60, B: 90, A: 255})

	// Build expected JPEG with only preserved segments (APP0 JFIF + APP2 ICC + base scan).
	app0 := makeJPEGSegment(0xE0, []byte("JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00"))
	app2 := makeJPEGSegment(0xE2, []byte("ICC_PROFILE\x00\x01\x01fake-icc-payload"))

	var expected bytes.Buffer
	expected.Write(baseJPEG[:2])
	expected.Write(app0)
	expected.Write(app2)
	expected.Write(baseJPEG[2:])

	// Build dirty JPEG adding APP1 EXIF (with GPS), APP1 XMP, APP13 IPTC, and COM.
	tiff := buildTIFFEXIF(
		[]tiffEntry{
			tiffASCII(0x010f, "Fujifilm"),
			tiffASCII(0x0110, "X-T5"),
		},
		[]tiffEntry{
			tiffShort(0x8827, 160),
		},
		[]tiffEntry{
			tiffASCII(0x0001, "N"),
			tiffRationals(0x0002, [][2]uint32{{37, 1}, {46, 1}, {30, 1}}),
		},
		nil,
	)
	app1EXIF := makeJPEGSegment(0xE1, append([]byte("Exif\x00\x00"), tiff...))
	app1XMP := makeJPEGSegment(0xE1, []byte("http://ns.adobe.com/xap/1.0/\x00<x:xmpmeta>secret</x:xmpmeta>"))
	app13IPTC := makeJPEGSegment(0xED, []byte("Photoshop 3.0\x008BIMsecret-iptc"))
	comSeg := makeJPEGSegment(0xFE, []byte("private camera comment"))

	var dirty bytes.Buffer
	dirty.Write(baseJPEG[:2])
	dirty.Write(app0)
	dirty.Write(app1EXIF)
	dirty.Write(app1XMP)
	dirty.Write(app2)
	dirty.Write(app13IPTC)
	dirty.Write(comSeg)
	dirty.Write(baseJPEG[2:])

	inPath := filepath.Join(tmp, "dirty.jpg")
	if err := os.WriteFile(inPath, dirty.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(tmp, "out")
	engine := imgproc.New(67108864, nil)
	res, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath:         inPath,
		OutputDir:         outDir,
		ExtractEXIF:       true,
		ScrubOriginalEXIF: true,
	})
	if err != nil {
		t.Fatalf("ProcessImage failed: %v", err)
	}
	if !res.EXIFScrubbed {
		t.Fatal("expected EXIFScrubbed = true")
	}
	wantPath := filepath.Join(outDir, "scrubbed_original.jpg")
	if res.ScrubbedOriginalPath != wantPath {
		t.Fatalf("ScrubbedOriginalPath = %q, want %q", res.ScrubbedOriginalPath, wantPath)
	}
	if res.EXIF == nil || !res.EXIF.HasGPS || !res.EXIF.GPSScrubbed {
		t.Fatalf("expected EXIF with HasGPS=true GPSScrubbed=true when ScrubOriginalEXIF=true, got %+v", res.EXIF)
	}

	scrubbedBytes, err := os.ReadFile(res.ScrubbedOriginalPath)
	if err != nil {
		t.Fatalf("read scrubbed jpeg: %v", err)
	}
	// Bit-for-bit equality proves APP0, APP2 ICC, DQT, SOF, DHT, SOS, entropy data, and EOI were preserved without recompression.
	if !bytes.Equal(scrubbedBytes, expected.Bytes()) {
		t.Fatalf("scrubbed JPEG does not match expected bit-for-bit lossless stream (got %d bytes, want %d bytes)", len(scrubbedBytes), expected.Len())
	}
	for _, forbidden := range []string{"Exif\x00\x00", "xmpmeta", "Photoshop 3.0", "private camera comment"} {
		if bytes.Contains(scrubbedBytes, []byte(forbidden)) {
			t.Fatalf("scrubbed JPEG still contains %q", forbidden)
		}
	}

	decoded, format, err := image.Decode(bytes.NewReader(scrubbedBytes))
	if err != nil || format != "jpeg" {
		t.Fatalf("scrubbed JPEG failed image.Decode: format=%q err=%v", format, err)
	}
	if decoded.Bounds().Dx() != 80 || decoded.Bounds().Dy() != 60 {
		t.Fatalf("decoded scrubbed JPEG dimensions = %dx%d, want 80x60", decoded.Bounds().Dx(), decoded.Bounds().Dy())
	}

	// Re-extracting EXIF on scrubbed output must yield nil.
	recheck, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath:   res.ScrubbedOriginalPath,
		ExtractEXIF: true,
	})
	if err != nil {
		t.Fatalf("re-extract EXIF on scrubbed JPEG failed: %v", err)
	}
	if recheck.EXIF != nil {
		t.Fatalf("expected nil EXIF after JPEG scrub, got %+v", *recheck.EXIF)
	}
}

func TestLosslessPNGScrubPreservesColorChunksAndDropsMetadata(t *testing.T) {
	tmp := t.TempDir()
	basePNG := encodeSolidPNG(t, 48, 36, color.RGBA{R: 25, G: 190, B: 110, A: 255})

	srgbChunk := makePNGChunk("sRGB", []byte{0})
	iccpChunk := makePNGChunk("iCCP", append([]byte("sRGB\x00\x00"), []byte{0x78, 0x9c, 0x03, 0x00, 0x00, 0x00, 0x00, 0x01}...))
	expectedPNG := injectPNGChunksAfterIHDR(t, basePNG, srgbChunk, iccpChunk)

	tiff := buildTIFFEXIF(
		[]tiffEntry{
			tiffASCII(0x010f, "Nikon"),
			tiffASCII(0x0110, "Z8"),
		},
		[]tiffEntry{
			tiffShort(0x8827, 64),
		},
		[]tiffEntry{
			tiffASCII(0x0001, "S"),
			tiffRationals(0x0002, [][2]uint32{{33, 1}, {52, 1}, {7, 1}}),
		},
		nil,
	)
	exifChunk := makePNGChunk("eXIf", tiff)
	textChunk := makePNGChunk("tEXt", []byte("Author\x00PrivateCreator"))
	itxtChunk := makePNGChunk("iTXt", []byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00<x:xmpmeta/>"))

	var zbuf bytes.Buffer
	zbuf.WriteString("Comment\x00")
	zbuf.WriteByte(0)
	zw := zlib.NewWriter(&zbuf)
	if _, err := zw.Write([]byte("compressed secret")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	ztxtChunk := makePNGChunk("zTXt", zbuf.Bytes())

	dirtyPNG := injectPNGChunksAfterIHDR(t, basePNG, srgbChunk, exifChunk, iccpChunk, textChunk, itxtChunk, ztxtChunk)
	inPath := filepath.Join(tmp, "dirty.png")
	if err := os.WriteFile(inPath, dirtyPNG, 0o644); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(tmp, "out")
	engine := imgproc.New(67108864, nil)
	res, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath:         inPath,
		OutputDir:         outDir,
		ExtractEXIF:       true,
		StripGPS:          true,
		ScrubOriginalEXIF: true,
	})
	if err != nil {
		t.Fatalf("ProcessImage on PNG failed: %v", err)
	}
	if res.EXIF == nil || res.EXIF.Make != "Nikon" || res.EXIF.Model != "Z8" || res.EXIF.ISO != 64 || !res.EXIF.HasGPS || !res.EXIF.GPSScrubbed {
		t.Fatalf("unexpected PNG EXIF extraction: %+v", res.EXIF)
	}
	wantPath := filepath.Join(outDir, "scrubbed_original.png")
	if !res.EXIFScrubbed || res.ScrubbedOriginalPath != wantPath {
		t.Fatalf("unexpected scrub result: scrubbed=%v path=%q", res.EXIFScrubbed, res.ScrubbedOriginalPath)
	}

	scrubbedBytes, err := os.ReadFile(res.ScrubbedOriginalPath)
	if err != nil {
		t.Fatalf("read scrubbed png: %v", err)
	}
	if !bytes.Equal(scrubbedBytes, expectedPNG) {
		t.Fatalf("scrubbed PNG does not match expected bit-for-bit lossless stream (got %d bytes, want %d bytes)", len(scrubbedBytes), len(expectedPNG))
	}
	for _, forbidden := range []string{"eXIf", "tEXt", "iTXt", "zTXt", "PrivateCreator", "Nikon"} {
		if bytes.Contains(scrubbedBytes, []byte(forbidden)) {
			t.Fatalf("scrubbed PNG still contains %q", forbidden)
		}
	}

	decoded, format, err := image.Decode(bytes.NewReader(scrubbedBytes))
	if err != nil || format != "png" {
		t.Fatalf("scrubbed PNG failed image.Decode: format=%q err=%v", format, err)
	}
	if decoded.Bounds().Dx() != 48 || decoded.Bounds().Dy() != 36 {
		t.Fatalf("decoded scrubbed PNG dimensions = %dx%d, want 48x36", decoded.Bounds().Dx(), decoded.Bounds().Dy())
	}

	recheck, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath:   res.ScrubbedOriginalPath,
		ExtractEXIF: true,
	})
	if err != nil {
		t.Fatalf("re-extract EXIF on scrubbed PNG failed: %v", err)
	}
	if recheck.EXIF != nil {
		t.Fatalf("expected nil EXIF after PNG scrub, got %+v", *recheck.EXIF)
	}
}

func TestScrubFallbackAndGracefulNilEXIFForUnsupportedContainer(t *testing.T) {
	tmp := t.TempDir()
	// Encode a valid GIF (unsupported EXIF container, exercises imaging fallback scrub).
	palette := color.Palette{
		color.RGBA{R: 255, G: 0, B: 0, A: 255},
		color.RGBA{R: 0, G: 0, B: 255, A: 255},
	}
	palImg := image.NewPaletted(image.Rect(0, 0, 32, 24), palette)
	for y := 0; y < 24; y++ {
		for x := 0; x < 32; x++ {
			if x < 20 {
				palImg.SetColorIndex(x, y, 0)
			} else {
				palImg.SetColorIndex(x, y, 1)
			}
		}
	}
	inPath := filepath.Join(tmp, "sample.gif")
	f, err := os.Create(inPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := gif.Encode(f, palImg, nil); err != nil {
		_ = f.Close() // Test fixture file close follows failed GIF encode.
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(tmp, "out")
	engine := imgproc.New(67108864, nil)
	res, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath:         inPath,
		OutputDir:         outDir,
		ExtractEXIF:       true,
		ExtractPalette:    true,
		ScrubOriginalEXIF: true,
	})
	if err != nil {
		t.Fatalf("ProcessImage on GIF failed: %v", err)
	}
	if res.EXIF != nil {
		t.Fatalf("expected nil EXIF for GIF, got %+v", *res.EXIF)
	}
	if !res.EXIFScrubbed || !strings.HasSuffix(res.ScrubbedOriginalPath, "scrubbed_original.png") {
		t.Fatalf("expected PNG fallback scrub for GIF, got scrubbed=%v path=%q", res.EXIFScrubbed, res.ScrubbedOriginalPath)
	}
	scrubFile, err := os.Open(res.ScrubbedOriginalPath)
	if err != nil {
		t.Fatal(err)
	}
	decoded, format, err := image.Decode(scrubFile)
	_ = scrubFile.Close() // Read-only scrubbed fallback PNG closed after decode verification.
	if err != nil || format != "png" {
		t.Fatalf("fallback scrubbed file failed decode: format=%q err=%v", format, err)
	}
	if decoded.Bounds().Dx() != 32 || decoded.Bounds().Dy() != 24 {
		t.Fatalf("fallback scrubbed dimensions = %dx%d, want 32x24", decoded.Bounds().Dx(), decoded.Bounds().Dy())
	}
	if !reflect.DeepEqual(res.DominantColors, []string{"#FF0000", "#0000FF"}) {
		t.Fatalf("DominantColors = %v, want [#FF0000 #0000FF]", res.DominantColors)
	}
}

func TestExtractDominantColorsOrderingAndLimits(t *testing.T) {
	tmp := t.TempDir()

	// Build a 400x200 image (>256px to exercise thumbnail downscaling):
	// 50% pure Red (#FF0000), 30% pure Blue (#0000FF), 20% pure Green (#00FF00).
	img := image.NewNRGBA(image.Rect(0, 0, 400, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 400; x++ {
			switch {
			case x < 200:
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
			case x < 320:
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 255, A: 255})
			default:
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
			}
		}
	}
	inPath := filepath.Join(tmp, "palette.png")
	f, err := os.Create(inPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close() // Test fixture file close follows failed PNG encode.
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	engine := imgproc.New(67108864, nil)
	hexRe := regexp.MustCompile(`^#[0-9A-F]{6}$`)

	resDefault, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath:      inPath,
		ExtractPalette: true,
	})
	if err != nil {
		t.Fatalf("ProcessImage palette default failed: %v", err)
	}
	wantAll := []string{"#FF0000", "#0000FF", "#00FF00"}
	if !reflect.DeepEqual(resDefault.DominantColors, wantAll) {
		t.Fatalf("DominantColors = %v, want %v", resDefault.DominantColors, wantAll)
	}
	for _, c := range resDefault.DominantColors {
		if !hexRe.MatchString(c) {
			t.Fatalf("invalid uppercase hex color %q", c)
		}
	}

	// Verify maxColors truncation.
	resTwo, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath:        inPath,
		ExtractPalette:   true,
		PaletteMaxColors: 2,
	})
	if err != nil {
		t.Fatalf("ProcessImage palette max=2 failed: %v", err)
	}
	wantTwo := []string{"#FF0000", "#0000FF"}
	if !reflect.DeepEqual(resTwo.DominantColors, wantTwo) {
		t.Fatalf("DominantColors (max=2) = %v, want %v", resTwo.DominantColors, wantTwo)
	}

	// Verify plain PNG with no EXIF returns nil EXIF without error.
	resNoEXIF, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath:   inPath,
		ExtractEXIF: true,
	})
	if err != nil {
		t.Fatalf("ProcessImage no-EXIF failed: %v", err)
	}
	if resNoEXIF.EXIF != nil {
		t.Fatalf("expected nil EXIF for plain PNG, got %+v", *resNoEXIF.EXIF)
	}
}

func TestBackwardCompatibilityDefaultOriginalVariantWhenNoNewFlagsSet(t *testing.T) {
	tmp := t.TempDir()
	inPath := filepath.Join(tmp, "plain.png")
	if err := os.WriteFile(inPath, encodeSolidPNG(t, 40, 30, color.RGBA{R: 10, G: 20, B: 30, A: 255}), 0o644); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(tmp, "out")
	engine := imgproc.New(67108864, nil)
	res, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath: inPath,
		OutputDir: outDir,
	})
	if err != nil {
		t.Fatalf("ProcessImage default failed: %v", err)
	}
	if len(res.Variants) != 1 || res.Variants[0].Preset != "original" || res.Variants[0].Format != "jpeg" {
		t.Fatalf("expected backward-compatible original jpeg variant, got %+v", res.Variants)
	}
	if res.EXIF != nil || len(res.DominantColors) != 0 || res.EXIFScrubbed || res.ScrubbedOriginalPath != "" {
		t.Fatalf("expected zero new fields when new flags are unset, got %+v", res)
	}
}

func TestLosslessJPEGScrubWithByteStuffedEntropyTrailingCommentAndCombinedOptions(t *testing.T) {
	tmp := t.TempDir()

	// Create a high-entropy multi-color pattern so the JPEG entropy stream contains 0xFF 0x00 byte stuffing.
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			if x < 160 {
				img.SetRGBA(x, y, color.RGBA{
					R: uint8(220 + ((x*37 ^ y*53) % 35)),
					G: uint8((x*19 ^ y*29) % 40),
					B: uint8((x*11 ^ y*17) % 40),
					A: 255,
				})
			} else {
				img.SetRGBA(x, y, color.RGBA{
					R: uint8((x*13 ^ y*23) % 40),
					G: uint8((x*31 ^ y*41) % 40),
					B: uint8(215 + ((x*47 ^ y*59) % 40)),
					A: 255,
				})
			}
		}
	}
	var baseBuf bytes.Buffer
	if err := jpeg.Encode(&baseBuf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatalf("encode noisy jpeg: %v", err)
	}
	baseJPEG := baseBuf.Bytes()
	if !bytes.Contains(baseJPEG, []byte{0xFF, 0x00}) {
		t.Fatal("test fixture must exercise 0xFF 0x00 byte stuffing inside JPEG entropy scan data")
	}

	tiff := buildTIFFEXIF(
		[]tiffEntry{
			tiffASCII(0x010f, "Leica"),
			tiffASCII(0x0110, "Q3"),
		},
		[]tiffEntry{
			tiffShort(0x8827, 100),
		},
		nil,
		nil,
	)
	app1 := makeJPEGSegment(0xE1, append([]byte("Exif\x00\x00"), tiff...))
	trailingCOM := makeJPEGSegment(0xFE, []byte("trailing comment before eoi"))

	// Insert APP1 after SOI and COM immediately before EOI (0xFF 0xD9).
	eoiPos := len(baseJPEG) - 2
	if baseJPEG[eoiPos] != 0xFF || baseJPEG[eoiPos+1] != 0xD9 {
		t.Fatal("base JPEG does not end with EOI")
	}
	var dirty bytes.Buffer
	dirty.Write(baseJPEG[:2])
	dirty.Write(app1)
	dirty.Write(baseJPEG[2:eoiPos])
	dirty.Write(trailingCOM)
	dirty.Write(baseJPEG[eoiPos:])

	inPath := filepath.Join(tmp, "noisy.jpg")
	if err := os.WriteFile(inPath, dirty.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(tmp, "out")
	engine := imgproc.New(67108864, nil)
	res, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath:         inPath,
		OutputDir:         outDir,
		Sizes:             []mediaprocport.ImageSizeSpec{{Preset: "thumb", MaxWidth: 64, MaxHeight: 64, Format: "jpeg", Quality: 80}},
		ExtractEXIF:       true,
		StripGPS:          true,
		ExtractPalette:    true,
		PaletteMaxColors:  20, // verify cap to 12 works cleanly
		ScrubOriginalEXIF: true,
	})
	if err != nil {
		t.Fatalf("ProcessImage combined failed: %v", err)
	}
	if len(res.Variants) != 1 || res.Variants[0].Preset != "thumb" {
		t.Fatalf("unexpected variants: %+v", res.Variants)
	}
	if res.EXIF == nil || res.EXIF.Make != "Leica" || res.EXIF.Model != "Q3" || res.EXIF.ISO != 100 {
		t.Fatalf("unexpected EXIF: %+v", res.EXIF)
	}
	if len(res.DominantColors) < 2 || len(res.DominantColors) > 12 {
		t.Fatalf("unexpected DominantColors count: %v", res.DominantColors)
	}

	scrubbed, err := os.ReadFile(res.ScrubbedOriginalPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(scrubbed, baseJPEG) {
		t.Fatalf("scrubbed noisy JPEG does not match original scan bit-for-bit (got %d bytes, want %d bytes)", len(scrubbed), len(baseJPEG))
	}
	if _, _, err := image.Decode(bytes.NewReader(scrubbed)); err != nil {
		t.Fatalf("scrubbed noisy JPEG failed decode: %v", err)
	}
}

func TestExtractEXIFGracefullyHandlesCorruptEXIFPayload(t *testing.T) {
	tmp := t.TempDir()
	baseJPEG := encodeSolidJPEG(t, 32, 32, color.RGBA{R: 50, G: 80, B: 110, A: 255})

	var corrupt bytes.Buffer
	corrupt.Write(baseJPEG[:2])
	corrupt.Write(makeJPEGSegment(0xE1, []byte("Exif\x00\x00II\x2a\x00\xFF\xFF\xFF\xFF")))
	corrupt.Write(baseJPEG[2:])

	inPath := filepath.Join(tmp, "corrupt_exif.jpg")
	if err := os.WriteFile(inPath, corrupt.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	engine := imgproc.New(67108864, nil)
	res, err := engine.ProcessImage(t.Context(), mediaprocport.ImageRequest{
		InputPath:   inPath,
		ExtractEXIF: true,
	})
	if err != nil {
		t.Fatalf("ProcessImage should handle corrupt EXIF gracefully, got error: %v", err)
	}
	if res.EXIF != nil {
		t.Fatalf("expected nil EXIF for corrupt APP1 payload, got %+v", *res.EXIF)
	}
}

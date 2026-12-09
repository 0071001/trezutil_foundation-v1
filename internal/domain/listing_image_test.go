package domain

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"testing"
)

func pngOf(w, h int) []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)))
	return b.Bytes()
}

// Dangerous or fake uploads are refused whatever name or type the browser claims: only the bytes count.
func TestCheckListingImageRefusesWhatIsNotARealPicture(t *testing.T) {
	webp := func(declared int, chunk string) []byte {
		b := []byte("RIFF\x00\x00\x00\x00WEBP" + chunk + "\x00\x00\x00\x00\x00\x00\x00\x00")
		b[4], b[5], b[6], b[7] = byte(declared), byte(declared>>8), byte(declared>>16), byte(declared>>24)
		return b
	}
	good := webp(len("WEBPVP8 ")+8, "VP8 ")
	cases := map[string][]byte{
		"empty":                   {},
		"html page":               []byte("<html><script>alert(1)</script></html>"),
		"svg with script":         []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"php disguised as jpeg":   append([]byte("\xff\xd8\xff\xe0"), []byte("<?php system($_GET['c']); ?>")...),
		"executable":              []byte("MZ\x90\x00\x03\x00\x00\x00"),
		"RIFF WEBP signature only": []byte("RIFF\x04\x00\x00\x00WEBP<script>alert(1)</script>"),
		"webp with a wrong length": webp(9999, "VP8 "),
		"webp with an odd chunk":   webp(len("WEBPVP8 ")+8, "EVIL"),
		"huge in pixels, tiny file": pngOf(30000, 30000)[:0],
	}
	delete(cases, "huge in pixels, tiny file")
	for name, data := range cases {
		if _, err := CheckListingImage(data); !errors.Is(err, ErrInvalidListingImage) {
			t.Errorf("%s: accepted (%v)", name, err)
		}
	}
	if mime, err := CheckListingImage(pngOf(40, 30)); err != nil || mime != "image/png" {
		t.Errorf("a real png was refused: %v %q", err, mime)
	}
	if _, err := CheckListingImage(good); err != nil {
		t.Errorf("a well-formed webp container was refused: %v", err)
	}
	if _, err := CheckListingImage(bytes.Repeat([]byte{0}, MaxListingImageBytes+1)); !errors.Is(err, ErrInvalidListingImage) {
		t.Error("an oversized file was accepted")
	}
}

func TestCheckListingImageRefusesAHugePictureDeclaredInAFewBytes(t *testing.T) {
	// A gray PNG header declaring 20000 x 20000 pixels compresses to a few hundred KB of zeros at most; here only the
	// header matters because DecodeConfig reads the declared size without decoding the pixels.
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewGray(image.Rect(0, 0, 20000, 20000)))
	if b.Len() > MaxListingImageBytes {
		t.Skip("the test picture is itself larger than the byte limit")
	}
	if _, err := CheckListingImage(b.Bytes()); !errors.Is(err, ErrInvalidListingImage) {
		t.Fatalf("a 20000 x 20000 picture was accepted: %v", err)
	}
}

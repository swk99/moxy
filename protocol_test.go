package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"testing"
)

func TestCRCAndFrame(t *testing.T) {
	if got := crc8([]byte("123456789")); got != 0xf4 {
		t.Fatalf("CRC-8 check: %02x", got)
	}
	want := []byte{0x51, 0x78, 0xbe, 0, 1, 0, 1, 7, 0xff}
	if got := packet(0xbe, []byte{1}); !bytes.Equal(got, want) {
		t.Fatalf("frame %x", got)
	}
}
func TestRasterPacking(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 1))
	// Transparent pixels must remain white. Only the leftmost dot is black.
	img.Set(0, 0, color.Black)
	for _, tc := range []struct {
		order string
		want  byte
	}{{"lsb", 1}, {"msb", 128}} {
		got := raster(img, 8, 1, false, false, tc.order)
		if got[0][0] != tc.want {
			t.Fatalf("%s: %x", tc.order, got)
		}
	}
	if got := raster(img, 8, 1, false, true, "lsb")[0][0]; got != 254 {
		t.Fatalf("inversion %x", got)
	}
}
func TestResizeAndDither(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 16, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 16; x++ {
			v := uint8(255)
			if x < 8 {
				v = 0
			}
			img.SetGray(x, y, color.Gray{Y: v})
		}
	}
	for _, dither := range []bool{false, true} {
		rows := raster(img, 8, 1, dither, false, "lsb")
		if len(rows) != 1 || rows[0][0] != 15 {
			t.Fatalf("scaled raster %x", rows)
		}
	}
	gray := image.NewGray(image.Rect(0, 0, 8, 1))
	for x := 0; x < 8; x++ {
		gray.SetGray(x, 0, color.Gray{Y: 128})
	}
	if got := raster(gray, 8, 1, true, false, "lsb")[0][0]; got != 0xaa {
		t.Fatalf("dither %x", got)
	}
}
func TestJobSequence(t *testing.T) {
	var packets [][]byte
	err := sendJob([][]byte{{1}, {2}}, printOptions{energy: 0x1234, feed: 96}, func(p []byte) error { packets = append(packets, p); return nil })
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0xa3, 0xa4, 0xaf, 0xbe, 0xbd, 0xa6, 0xa2, 0xa2, 0xa6, 0xa1}
	if len(packets) != len(want) {
		t.Fatal(len(packets))
	}
	for i, p := range packets {
		if p[2] != want[i] {
			t.Fatalf("command %d", i)
		}
	}
	if !bytes.Equal(packets[2][6:8], []byte{0x34, 0x12}) {
		t.Fatal("energy byte order")
	}
}
func TestCLIRejectsInvalidInput(t *testing.T) {
	for _, args := range [][]string{{"print", "x.png", "--width", "385"}, {"print", "x.png", "--energy", "65536"}, {"scan", "--duration", "0s"}, {"inspect", "invalid"}} {
		if run(context.Background(), args) == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}

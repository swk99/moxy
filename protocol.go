package main

import (
	"context"
	"fmt"
	"time"
)

func crc8(data []byte) byte {
	var c byte
	for _, b := range data {
		c ^= b
		for i := 0; i < 8; i++ {
			if c&0x80 != 0 {
				c = (c << 1) ^ 7
			} else {
				c <<= 1
			}
		}
	}
	return c
}
func packet(cmd byte, payload []byte) []byte {
	if len(payload) > 255 {
		panic("protocol payload exceeds 255 bytes")
	}
	p := []byte{0x51, 0x78, cmd, 0, byte(len(payload)), 0}
	p = append(p, payload...)
	return append(p, crc8(payload), 0xff)
}
func le16(n int) []byte { return []byte{byte(n), byte(n >> 8)} }

var latticeStart = []byte{0xaa, 0x55, 0x17, 0x38, 0x44, 0x5f, 0x5f, 0x5f, 0x44, 0x38, 0x2c}
var latticeEnd = []byte{0xaa, 0x55, 0x17, 0, 0, 0, 0, 0, 0, 0, 0x17}

type printOptions struct {
	address, name, service, write, notify, order, mode string
	width, energy, quality, speed, feed, chunk         int
	delay                                              time.Duration
	dither, invert, dry                                bool
}

func (o printOptions) validate() error {
	if o.width < 8 || o.width > 576 || o.width%8 != 0 {
		return fmt.Errorf("width must be a multiple of 8 from 8 to 576")
	}
	if o.energy < 0 || o.energy > 65535 || o.feed < 0 || o.feed > 65535 {
		return fmt.Errorf("energy and feed must be 0..65535")
	}
	if o.quality < 0 || o.quality > 255 || o.speed < 1 || o.speed > 255 {
		return fmt.Errorf("quality must be 0..255 and speed 1..255")
	}
	if o.chunk < 1 || o.chunk > 512 || o.delay < 0 {
		return fmt.Errorf("chunk must be 1..512 and delay nonnegative")
	}
	if o.order != "lsb" && o.order != "msb" {
		return fmt.Errorf("bit-order must be lsb or msb")
	}
	if o.mode != "auto" && o.mode != "response" && o.mode != "without-response" {
		return fmt.Errorf("invalid write-mode")
	}
	for _, s := range []string{o.service, o.write} {
		if _, err := parseUUID(s); err != nil {
			return err
		}
	}
	if o.notify != "none" {
		if _, err := parseUUID(o.notify); err != nil {
			return err
		}
	}
	return nil
}
func sleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func sendJob(rows [][]byte, o printOptions, send func([]byte) error) error {
	for _, c := range []struct {
		cmd  byte
		data []byte
	}{{0xa3, []byte{0}}, {0xa4, []byte{byte(o.quality)}}, {0xaf, le16(o.energy)}, {0xbe, []byte{1}}, {0xbd, []byte{byte(o.speed)}}, {0xa6, latticeStart}} {
		if err := send(packet(c.cmd, c.data)); err != nil {
			return err
		}
	}
	for i, row := range rows {
		if err := send(packet(0xa2, row)); err != nil {
			return fmt.Errorf("row %d: %w", i, err)
		}
	}
	if err := send(packet(0xa6, latticeEnd)); err != nil {
		return err
	}
	return send(packet(0xa1, le16(o.feed)))
}

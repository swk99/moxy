package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"
	bt "tinygo.org/x/bluetooth"
)

func printPNG(ctx context.Context, path string, o printOptions) error {
	if o.protocol != "cat" {
		fmt.Fprintln(os.Stderr, "Experimental", o.protocol, "protocol; cat energy/quality/speed commands are not sent. Use --bit-order msb for ESC/POS.")
	}
	rows, err := loadPNG(path, o.width, o.dither, o.invert, o.order)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Raster: %d x %d dots; %d bytes/row; %s first\n", o.width, len(rows), o.width/8, o.order)
	if o.dry {
		return sendJob(rows, o, func(p []byte) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			fmt.Printf("TX % X\n", p)
			return nil
		})
	}
	if o.address == "" {
		matches := map[string]bool{}
		if err := scan(ctx, 15*time.Second, func(r bt.ScanResult) {
			if r.LocalName() == o.name {
				matches[r.Address.String()] = true
			}
		}); err != nil {
			return err
		}
		if len(matches) != 1 {
			return fmt.Errorf("found %d devices named %q; run scan and specify --address", len(matches), o.name)
		}
		for addr := range matches {
			o.address = addr
		}
	}
	d, err := connect(ctx, o.address)
	if err != nil {
		return err
	}
	defer d.Disconnect()
	service, _ := parseUUID(o.service)
	write, _ := parseUUID(o.write)
	services, err := d.DiscoverServices([]bt.UUID{service})
	if err != nil {
		return fmt.Errorf("service discovery: %w; run inspect", err)
	}
	chars, err := services[0].DiscoverCharacteristics(nil)
	if err != nil {
		return err
	}
	var out *bt.DeviceCharacteristic
	for i := range chars {
		if chars[i].UUID() == write {
			out = &chars[i]
		}
	}
	if out == nil {
		return fmt.Errorf("write characteristic %s not found", write)
	}
	mode := o.mode
	p := out.Properties()
	if mode == "auto" {
		if p&4 != 0 {
			mode = "without-response"
		} else {
			mode = "response"
		}
	}
	if (mode == "response" && p&8 == 0) || (mode == "without-response" && p&4 == 0) {
		return fmt.Errorf("characteristic does not support write-mode %s", mode)
	}
	var paused atomic.Bool
	if o.notify != "none" {
		uuid, _ := parseUUID(o.notify)
		found := false
		var mu sync.Mutex
		var buffer []byte
		for i := range chars {
			c := &chars[i]
			if c.UUID() != uuid {
				continue
			}
			found = true
			err = c.EnableNotifications(func(data []byte) {
				if debug {
					fmt.Fprintf(os.Stderr, "RX % X\n", data)
				}
				mu.Lock()
				defer mu.Unlock()
				buffer = append(buffer, data...)
				// Reassemble framed notifications, including split or coalesced packets.
				for len(buffer) >= 8 {
					if buffer[0] != 0x51 || buffer[1] != 0x78 {
						buffer = buffer[1:]
						continue
					}
					n := int(buffer[4]) + int(buffer[5])*256
					if n > 255 {
						buffer = buffer[1:]
						continue
					}
					if len(buffer) < n+8 {
						break
					}
					frame := buffer[:n+8]
					if frame[n+7] != 0xff || crc8(frame[6:6+n]) != frame[n+6] {
						buffer = buffer[1:]
						continue
					}
					if o.protocol == "cat" && frame[2] == 0xae && frame[3] == 1 && n == 1 {
						paused.Store(frame[6] == 0x10)
					}
					buffer = buffer[n+8:]
				}
			})
			if err != nil {
				return fmt.Errorf("subscribe: %w (use --notify-char none only if appropriate)", err)
			}
			defer c.EnableNotifications(nil)
		}
		if !found {
			return fmt.Errorf("notification characteristic not found; inspect or explicitly use --notify-char none")
		}
	}
	mtu, err := out.GetMTU()
	if err != nil || mtu < 23 {
		mtu = 23
	}
	chunk := o.chunk
	if chunk > int(mtu)-3 {
		chunk = int(mtu) - 3
	}
	fmt.Fprintf(os.Stderr, "MTU=%d chunk=%d mode=%s\n", mtu, chunk, mode)
	send := func(data []byte) error {
		if debug {
			fmt.Fprintf(os.Stderr, "PACKET % X\n", data)
		}
		for offset := 0; offset < len(data); {
			deadline := time.Now().Add(30 * time.Second)
			for paused.Load() {
				if time.Now().After(deadline) {
					return fmt.Errorf("printer stayed paused for 30s")
				}
				if err := sleepContext(ctx, 20*time.Millisecond); err != nil {
					return err
				}
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			end := offset + chunk
			if end > len(data) {
				end = len(data)
			}
			part := data[offset:end]
			if debug {
				fmt.Fprintf(os.Stderr, "TX % X\n", part)
			}
			var n int
			var err error
			if mode == "response" {
				n, err = out.Write(part)
			} else {
				n, err = out.WriteWithoutResponse(part)
			}
			if err != nil {
				return err
			}
			if n != len(part) {
				return io.ErrShortWrite
			}
			offset = end
			if err := sleepContext(ctx, o.delay); err != nil {
				return err
			}
		}
		if o.protocol != "cat" && (len(data) == 2 || len(data) == 4) {
			return sleepContext(ctx, 300*time.Millisecond)
		}
		return nil
	}
	if err := sendJob(rows, o, send); err != nil {
		return err
	}
	if err := sleepContext(ctx, time.Second); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Job sent. Physical printing is not confirmed by this protocol.")
	return nil
}

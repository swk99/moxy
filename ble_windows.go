package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
	bt "tinygo.org/x/bluetooth"
)

func scan(ctx context.Context, duration time.Duration, callback func(bt.ScanResult)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	a := bt.DefaultAdapter
	if err := a.Enable(); err != nil {
		return fmt.Errorf("enable Bluetooth: %w", err)
	}
	// Scan blocks until StopScan; the timer must run concurrently.
	var mu sync.Mutex
	active := true
	done := make(chan struct{})
	stopDone := make(chan struct{})
	go func() {
		defer close(stopDone)
		timer := time.NewTimer(duration)
		defer timer.Stop()
		select {
		case <-done:
			return
		case <-ctx.Done():
		case <-timer.C:
		}
		_ = a.StopScan()
	}()
	err := a.Scan(func(_ *bt.Adapter, r bt.ScanResult) {
		mu.Lock()
		defer mu.Unlock()
		if active {
			callback(r)
		}
	})
	close(done)
	<-stopDone
	mu.Lock()
	active = false
	mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func scanDevices(ctx context.Context, duration time.Duration) error {
	fmt.Fprintf(os.Stderr, "Scanning ALL BLE advertisements for %s (no name or UUID filter)...\n", duration)
	count := 0
	err := scan(ctx, duration, func(r bt.ScanResult) {
		count++
		fmt.Printf("name=%q address=%s RSSI=%d services=%v manufacturer=[", r.LocalName(), r.Address.String(), r.RSSI, r.ServiceUUIDs())
		for i, m := range r.ManufacturerData() {
			if i > 0 {
				fmt.Print(" ")
			}
			fmt.Printf("company=0x%04X data=%X", m.CompanyID, m.Data)
		}
		fmt.Println("]")
	})
	fmt.Fprintf(os.Stderr, "Received %d advertisements (duplicates retained).\n", count)
	return err
}

func connect(ctx context.Context, address string) (bt.Device, error) {
	var a bt.Address
	mac, err := bt.ParseMAC(address)
	if err != nil {
		return bt.Device{}, fmt.Errorf("invalid address: %w", err)
	}
	a.MAC = mac
	if err := bt.DefaultAdapter.Enable(); err != nil {
		return bt.Device{}, err
	}
	for attempt := 1; attempt <= 2; attempt++ {
		if err := ctx.Err(); err != nil {
			return bt.Device{}, err
		}
		fmt.Fprintf(os.Stderr, "Connecting to %s (attempt %d/2, timeout 30s)\n", address, attempt)
		d, connectErr := bt.DefaultAdapter.Connect(a, bt.ConnectionParams{ConnectionTimeout: bt.NewDuration(30 * time.Second)})
		if connectErr == nil {
			return d, nil
		}
		err = connectErr
		// Retry only connection timeouts, before any print commands are sent.
		if !strings.Contains(connectErr.Error(), "timeout on Connect") || attempt == 2 {
			break
		}
		fmt.Fprintln(os.Stderr, "Connection timed out; waiting 2s before one retry. Wake the printer and disconnect WalkPrint.")
		if err := sleepContext(ctx, 2*time.Second); err != nil {
			return bt.Device{}, err
		}
	}
	return bt.Device{}, fmt.Errorf("connect failed: %w; wake/power-cycle the printer, disconnect phone Bluetooth, and retry", err)
}

func inspectDevice(ctx context.Context, address string) error {
	d, err := connect(ctx, address)
	if err != nil {
		return err
	}
	defer d.Disconnect()
	services, err := d.DiscoverServices(nil)
	if err != nil {
		return err
	}
	var failed bool
	for _, s := range services {
		fmt.Println("Service", s.UUID())
		chars, err := s.DiscoverCharacteristics(nil)
		if err != nil {
			fmt.Println("  discovery error:", err)
			failed = true
			continue
		}
		for _, c := range chars {
			p := c.Properties()
			fmt.Printf("  Characteristic %s read=%t write=%t write-without-response=%t notify=%t indicate=%t properties=0x%X\n", c.UUID(), p&2 != 0, p&8 != 0, p&4 != 0, p&16 != 0, p&32 != 0, p)
		}
	}
	if failed {
		return fmt.Errorf("one or more services could not be inspected")
	}
	return nil
}

func parseUUID(s string) (bt.UUID, error) {
	s = strings.TrimPrefix(strings.ToLower(s), "0x")
	if len(s) == 4 {
		s = "0000" + s + "-0000-1000-8000-00805f9b34fb"
	}
	return bt.ParseUUID(s)
}

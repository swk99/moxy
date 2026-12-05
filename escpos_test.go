package main

import (
	"bytes"
	"errors"
	"testing"
)

func TestESCPOSFrames(t *testing.T) {
	for _, mode := range []string{"escpos", "yhk"} {
		var got [][]byte
		err := sendJob([][]byte{{0x80}}, printOptions{protocol: mode, width: 8, feed: 1}, func(p []byte) error { got = append(got, p); return nil })
		if err != nil {
			t.Fatal(err)
		}
		want := [][]byte{{0x1b, 0x40}}
		if mode == "yhk" {
			want = append(want, []byte{0x1d, 0x49, 0xf0, 0x19})
		}
		want = append(want, []byte{0x1d, 0x76, 0x30, 0, 1, 0, 1, 0, 0x80}, []byte{0x1d, 0x76, 0x30, 0, 1, 0, 1, 0, 0})
		if len(got) != len(want) {
			t.Fatal(got)
		}
		for i := range want {
			if !bytes.Equal(got[i], want[i]) {
				t.Fatalf("%s command %d: %x", mode, i, got[i])
			}
		}
	}
}
func TestESCStopsOnWriteError(t *testing.T) {
	want := errors.New("write failed")
	calls := 0
	err := sendJob([][]byte{{0x80}, {0x80}}, printOptions{protocol: "escpos", width: 8, feed: 10}, func([]byte) error {
		calls++
		if calls == 2 {
			return want
		}
		return nil
	})
	if !errors.Is(err, want) || calls != 2 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

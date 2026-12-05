package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"
)

var debug bool

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "moxy:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	// Accept the global debug switch before or after the subcommand.
	clean := []string{}
	for _, a := range args {
		if a == "--debug" {
			debug = true
		} else {
			clean = append(clean, a)
		}
	}
	if len(clean) == 0 || clean[0] == "--help" || clean[0] == "help" {
		fmt.Println("moxy scan [--duration 15s]\nmoxy inspect <address>\nmoxy print <image.png> [options]\nUse moxy print --help for options. Global: --debug")
		return nil
	}
	cmd, args := clean[0], clean[1:]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	switch cmd {
	case "scan":
		duration := fs.Duration("duration", 15*time.Second, "scan duration")
		if err := fs.Parse(args); err != nil {
			return helpError(err)
		}
		if fs.NArg() != 0 || *duration <= 0 {
			return errors.New("scan requires a positive duration and no positional arguments")
		}
		return scanDevices(ctx, *duration)
	case "inspect":
		if len(args) != 1 {
			return errors.New("usage: moxy inspect <address>")
		}
		return inspectDevice(ctx, args[0])
	case "print":
		o := printOptions{}
		fs.StringVar(&o.protocol, "protocol", "cat", "cat, escpos, or yhk (experimental ESC/POS with YHK start)")
		fs.StringVar(&o.address, "address", "", "printer address from scan; otherwise find exact name")
		fs.StringVar(&o.name, "name", "MoxiPrinter", "exact advertised name when no address supplied")
		fs.StringVar(&o.service, "service", "ae30", "service UUID (16-bit or full)")
		fs.StringVar(&o.write, "write-char", "ae01", "write characteristic UUID")
		fs.StringVar(&o.notify, "notify-char", "ae02", "notification UUID; 'none' disables")
		fs.IntVar(&o.width, "width", 384, "print width, multiple of 8, max 576")
		fs.IntVar(&o.energy, "energy", 0x3000, "thermal energy 0..65535")
		fs.IntVar(&o.quality, "quality", 50, "A4 quality/DPI byte 0..255; model dependent")
		fs.IntVar(&o.speed, "speed", 8, "BD speed byte 1..255; lower is faster")
		fs.IntVar(&o.feed, "feed", 96, "trailing feed in dots 0..65535")
		fs.IntVar(&o.chunk, "chunk", 20, "maximum write bytes, capped at negotiated MTU minus 3")
		fs.DurationVar(&o.delay, "delay", 10*time.Millisecond, "delay after each chunk")
		fs.StringVar(&o.order, "bit-order", "lsb", "lsb or msb")
		fs.StringVar(&o.mode, "write-mode", "auto", "auto, response, or without-response")
		fs.BoolVar(&o.dither, "dither", false, "Floyd-Steinberg dithering")
		fs.BoolVar(&o.invert, "invert", false, "invert black/white dots")
		fs.BoolVar(&o.dry, "dry-run", false, "encode and log packets without Bluetooth")
		// Support the documented filename-first form as well as flags-first.
		path := ""
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			path, args = args[0], args[1:]
		}
		if err := fs.Parse(args); err != nil {
			return helpError(err)
		}
		if path == "" && fs.NArg() == 1 {
			path = fs.Arg(0)
		} else if fs.NArg() != 0 {
			return errors.New("expected one PNG filename")
		}
		if path == "" {
			return errors.New("usage: moxy print <image.png> [options]")
		}
		if err := o.validate(); err != nil {
			return err
		}
		return printPNG(ctx, path, o)
	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
}
func helpError(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	return err
}

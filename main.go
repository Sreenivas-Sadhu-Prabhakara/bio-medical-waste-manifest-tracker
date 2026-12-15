// Command bio-medical-waste-manifest-tracker keeps the daily bio-medical waste
// record a clinic, laboratory or dispensing pharmacy has to keep under the
// Bio-Medical Waste Management Rules, 2016: what was generated, in which of the
// four colour-coded categories, on which day, and what was handed over to the
// common treatment facility, to whom, and under whose signature.
//
// The register is append-only. An entry is never edited and never deleted: a
// mistake is corrected by a new entry that supersedes the original, with a
// reason, and both stay in the file and in every export. The annual return is
// derived by replaying the daily entries, so it can never say something the
// register does not.
//
// Weights are whole grams throughout, never a binary float, because a weight
// here is a quantity a pollution control board reconciles against a
// weighbridge.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything in
// a plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, and no link to any
// pollution control board.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./bio-medical-waste-manifest-tracker-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("bio-medical-waste-manifest-tracker: %v", err)
	}
}

func run(addr, data string) error {
	store, err := OpenStore(data)
	if err != nil {
		return err
	}

	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		return fmt.Errorf("could not open the embedded interface: %w", err)
	}

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("could not listen on %s: %w", addr, err)
	}

	server := &http.Server{
		Handler:           NewServer(store, ui),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	out := log.New(os.Stdout, "", 0)
	out.Printf("Bio-medical waste manifest tracker")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  register  %s", store.Path())
	out.Printf("  appends   entries are never edited or deleted; a correction supersedes")
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

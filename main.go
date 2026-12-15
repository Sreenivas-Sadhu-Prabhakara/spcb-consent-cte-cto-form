// Command spcb-consent-cte-cto-form is the compliance register a small Indian
// factory keeps around its State Pollution Control Board consents: the Consent
// to Establish and Consent to Operate it holds and when they lapse, the
// Environmental Statement in Form V and the hazardous-waste annual return in
// Form 4 that fall due every year, and the Form 10 manifests of every
// consignment of hazardous waste that leaves the gate.
//
// It is one binary with no dependencies outside the Go standard library. It
// serves a small web interface on the loopback address and stores everything in
// a plain JSON file on the same machine. It makes no outbound network
// connection of any kind: no telemetry, no update check, and no link to any
// Board's portal. It cannot confirm that a consent number or an authorisation
// number is real or current, and it never claims to.
//
// No certificate, report or manifest is ever uploaded or stored. Each document
// carries a reference — a folder, a drawer, a path — to where the paper itself
// is kept.
//
// Two things in it are deliberate and worth knowing before using it:
//
//   - The manifest register is append-only and hash-chained. There is no edit
//     and no delete, anywhere. A mistake is corrected by a new entry that
//     supersedes the original, and both stay in the file.
//   - Every statutory date is a parameter the operator confirms. Until they do,
//     anything derived from it is stamped DRAFT. The tool ships no figure it
//     could not source, and invents no category criterion, fee or penalty.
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
	addr := flag.String("addr", "127.0.0.1:20605", "address to listen on; loopback only unless you deliberately change it")
	data := flag.String("data", "./spcb-consent-cte-cto-form-data.json", "path to the local data file")
	flag.Parse()

	if err := run(*addr, *data); err != nil {
		log.Fatalf("spcb-consent-cte-cto-form: %v", err)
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
	out.Printf("SPCB consent, Form V and hazardous-waste returns tracker")
	out.Printf("  open      http://%s", listener.Addr().String())
	out.Printf("  data file %s", store.Path())
	out.Printf("  offline   nothing is sent anywhere; stop with Ctrl-C")

	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

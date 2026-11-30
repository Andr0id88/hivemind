//go:build server

package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/services"
)

// main serves the same app on loopback, for machines without GTK/WebKit
// headers to build the desktop window against.
//
// The page drives terminals, so loopback alone is not the guard. Hivemind's
// own front server (server_gate.go) owns the address the browser uses and
// checks every request, Wails' WebSockets included: the Host must be this
// address (a DNS-rebinding page names its own), the request must come from
// this origin (a page on another loopback port counts as "same site" and
// would otherwise carry the cookie), and it must carry the session cookie,
// which only the printed key or a one-time --open link hands out. Wails
// listens behind it on a random loopback address and answers only the front.
func main() {
	if code, ok := subcommand(); ok {
		os.Exit(code)
	}
	port := flag.Int("port", 7431, "loopback port")
	hostFlag := flag.String("host", "", "loopback IPv4 address to listen on (default: a random 127.x.y.z per run; 127.0.0.1 also accepts localhost, for ssh port forwarding)")
	open := flag.Bool("open", false, "open the URL in the browser")
	flag.Parse()
	if v := os.Getenv("HIVEMIND_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			*port = p
		}
	}
	host, err := loopbackHost(*hostFlag)
	if err != nil {
		log.Fatalf("hivemind: %v", err)
	}
	if removed := clearWailsEnv(); len(removed) > 0 {
		fmt.Fprintf(os.Stderr, "hivemind: ignoring %v; hivemind-server only listens on loopback\n", removed)
	}

	hub, err := overview.Open(overview.DefaultPaths())
	if err != nil {
		log.Fatalf("hivemind: %v", err)
	}
	cfg := serverConfig{
		host: host,
		port: *port,
		newApp: func(innerHost string, innerPort int, mw application.Middleware) *application.App {
			return application.New(application.Options{
				Name:     "Hivemind",
				Services: services.All(hub),
				Assets: application.AssetOptions{
					Handler:    application.AssetFileServerFS(assets),
					Middleware: mw,
				},
				Server: application.ServerOptions{Host: innerHost, Port: innerPort},
			})
		},
	}
	err = serve(cfg, func(keyURL string, f *front) {
		fmt.Println("Hivemind:", keyURL)
		fmt.Println("Treat this URL as a password: anyone who has it can run commands as you.")
		if *open {
			// Command lines are readable by every local user, so the browser
			// gets a link that works once instead of the key.
			exec.Command("xdg-open", fmt.Sprintf("http://%s/?once=%s", net.JoinHostPort(host, strconv.Itoa(*port)), f.OnceToken())).Start()
		}
	})
	if err != nil {
		log.Fatalf("hivemind: %v", err)
	}
}

type serverConfig struct {
	host   string
	port   int
	newApp func(innerHost string, innerPort int, mw application.Middleware) *application.App
}

// serve binds the browser-facing address first, so nothing is printed or
// opened while another process holds the port, then runs Wails behind the
// front and announces the URL once Wails answers.
func serve(cfg serverConfig, announce func(keyURL string, f *front)) error {
	addr := net.JoinHostPort(cfg.host, strconv.Itoa(cfg.port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()

	innerHost := randomLoopback()
	innerPort, err := freePort(innerHost)
	if err != nil {
		return err
	}
	secret := newSecret()
	app := cfg.newApp(innerHost, innerPort, requireProxy(secret))
	target := &url.URL{Scheme: "http", Host: net.JoinHostPort(innerHost, strconv.Itoa(innerPort))}
	f := newFront(allowedHosts(cfg.host, cfg.port), newSecret(), proxyTo(target, secret))

	srv := &http.Server{Handler: f, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	go srv.Serve(ln)
	defer srv.Close()
	go func() {
		if waitDial(target.Host, 15*time.Second) {
			announce(fmt.Sprintf("http://%s/?key=%s", addr, f.key), f)
		}
	}()
	return app.Run()
}

func freePort(host string) (int, error) {
	l, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func waitDial(addr string, within time.Duration) bool {
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			c.Close()
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

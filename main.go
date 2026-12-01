package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

//go:embed web
var webFS embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8090", "dirección de la interfaz web (0.0.0.0:8090 para abrirla desde otros equipos de tu red; no tiene contraseña)")
	noWindow := flag.Bool("no-window", false, "no abrir la ventana al arrancar")
	flag.Parse()

	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	appURL := "http://" + *addr + "/"
	if host, port, err := net.SplitHostPort(*addr); err == nil && (host == "0.0.0.0" || host == "") {
		appURL = "http://127.0.0.1:" + port + "/"
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		// Already running: just bring up a window to it.
		if !*noWindow {
			openWindow(appURL)
		}
		log.Fatalf("no se puede usar %s (¿ya está abierto?): %v", *addr, err)
	}

	store, err := openStore(filepath.Join(dir, "data"))
	if err != nil {
		log.Fatal(err)
	}

	g2exe, err := findGo2RTC(dir)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	g2, err := startGo2RTC(ctx, g2exe)
	if err != nil {
		log.Fatal(err)
	}

	pbProxy, err := startRTSPProxy()
	if err != nil {
		log.Fatal(err)
	}
	app := &App{store: store, g2: g2, sdk: newSDKHelper(filepath.Join(dir, "bin", "hiksdk.exe")), rtspPB: pbProxy}
	web, _ := fs.Sub(webFS, "web")
	srv := &http.Server{Handler: app.routes(http.FileServerFS(web)), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()

	log.Printf("IPCammer en %s (Ctrl+C para cerrar)", appURL)
	if !*noWindow {
		openWindow(appURL)
	}
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func findGo2RTC(dir string) (string, error) {
	for _, p := range []string{filepath.Join(dir, "bin", "go2rtc.exe"), filepath.Join(dir, "go2rtc.exe")} {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("falta go2rtc.exe: colócalo en %s", filepath.Join(dir, "bin"))
}

// openWindow opens the UI as an app window (no tabs or address bar) with Edge
// or Chrome, falling back to the default browser.
func openWindow(u string) {
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Microsoft\Edge\Application\msedge.exe`),
		filepath.Join(os.Getenv("ProgramFiles"), `Google\Chrome\Application\chrome.exe`),
		filepath.Join(os.Getenv("LocalAppData"), `Google\Chrome\Application\chrome.exe`),
	}
	for _, b := range candidates {
		if _, err := os.Stat(b); err == nil {
			if exec.Command(b, "--app="+u, "--window-size=1400,900").Start() == nil {
				return
			}
		}
	}
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
}

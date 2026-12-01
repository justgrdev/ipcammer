package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// sdkHelper manages bin/hiksdk.exe, which speaks Hikvision's private SDK
// protocol for sites where only that port (the one in the QR) is reachable.
// It starts on first use and dies with this process.
type sdkHelper struct {
	exe string

	mu     sync.Mutex
	port   int
	token  string
	gen    int            // bumps each time the helper (re)starts
	logged map[string]int // camera id -> gen it was logged in on
}

var sdkHTTP = &http.Client{Timeout: 40 * time.Second}

func newSDKHelper(exe string) *sdkHelper {
	return &sdkHelper{exe: exe, logged: map[string]int{}}
}

func (h *sdkHelper) available() bool {
	_, err := os.Stat(h.exe)
	return err == nil
}

// base returns the helper's URL prefix, starting it if needed.
func (h *sdkHelper) base() (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.port != 0 {
		return h.prefix(), nil
	}
	if !h.available() {
		return "", errors.New("falta bin\\hiksdk.exe (componente SDK de Hikvision)")
	}
	token := randHex(16)
	cmd := exec.Command(h.exe)
	cmd.Dir = filepath.Dir(h.exe)
	cmd.Env = append(os.Environ(), "HIKSDK_TOKEN="+token)
	stdin, _ := cmd.StdinPipe() // closing it (our exit) tells the helper to quit
	out, _ := cmd.StdoutPipe()
	cmd.Stderr = &logWriter{prefix: "hiksdk"}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	killWithParent(cmd)

	portCh := make(chan int, 1)
	go func() {
		line, _ := bufio.NewReader(out).ReadString('\n')
		p, _ := strconv.Atoi(strings.TrimSpace(line))
		portCh <- p
	}()
	select {
	case p := <-portCh:
		if p == 0 {
			_ = cmd.Process.Kill()
			return "", errors.New("el componente SDK no arrancó (¿faltan sus DLL en bin\\?)")
		}
		h.port, h.token = p, token
	case <-time.After(15 * time.Second):
		_ = cmd.Process.Kill()
		return "", errors.New("el componente SDK no respondió al arrancar")
	}
	h.gen++
	go func() {
		_ = cmd.Wait()
		_ = stdin.Close()
		h.mu.Lock()
		h.port = 0
		h.mu.Unlock()
		log.Printf("hiksdk terminó; se reiniciará cuando haga falta")
	}()
	return h.prefix(), nil
}

func (h *sdkHelper) prefix() string {
	return fmt.Sprintf("http://127.0.0.1:%d/%s", h.port, h.token)
}

type sdkInfo struct {
	Serial   string `json:"serial"`
	Analog   int    `json:"analog"`
	IP       int    `json:"ip"`
	Channels int    `json:"channels"`
}

func (h *sdkHelper) call(ctx context.Context, method, path string, body any, out any) error {
	base, err := h.base()
	if err != nil {
		return err
	}
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequestWithContext(ctx, method, base+path, rd)
	resp, err := sdkHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		var e struct{ Error string }
		if json.Unmarshal(data, &e) == nil && e.Error != "" {
			return errors.New(sdkMessage(e.Error))
		}
		return fmt.Errorf("el componente SDK respondió HTTP %d", resp.StatusCode)
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

// sdkMessage turns the SDK's English errors into something actionable.
func sdkMessage(e string) string {
	l := strings.ToLower(e)
	switch {
	case strings.Contains(l, "password") || strings.Contains(l, "user name"):
		return "Usuario o contraseña incorrectos."
	case strings.Contains(l, "locked"):
		return "El equipo bloqueó el usuario por demasiados intentos fallidos; espera unos minutos."
	case strings.Contains(l, "network") || strings.Contains(l, "connect"):
		return "No se pudo conectar con el equipo por el puerto del SDK."
	}
	return e
}

// login registers the device with the helper.
func (h *sdkHelper) login(ctx context.Context, c *Camera, pass string) (*sdkInfo, error) {
	var info sdkInfo
	err := h.call(ctx, "POST", "/login", map[string]any{
		"id": c.ID, "host": c.Host, "port": c.SDKPort, "user": c.User, "pass": pass,
	}, &info)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	h.logged[c.ID] = h.gen
	h.mu.Unlock()
	return &info, nil
}

// ensure logs in again if the helper restarted since the last login.
func (h *sdkHelper) ensure(ctx context.Context, c *Camera) error {
	if _, err := h.base(); err != nil {
		return err
	}
	h.mu.Lock()
	ok := h.logged[c.ID] == h.gen && h.gen > 0
	h.mu.Unlock()
	if ok {
		return nil
	}
	_, err := h.login(ctx, c, c.password())
	return err
}

func (h *sdkHelper) forget(id string) {
	h.mu.Lock()
	delete(h.logged, id)
	running := h.port != 0
	h.mu.Unlock()
	if running {
		_ = h.call(context.Background(), "POST", "/logout/"+url.PathEscape(id), nil, nil)
	}
}

// streamURL is what go2rtc reads. kind is "live" or "pb".
func (h *sdkHelper) streamURL(kind, id string, q url.Values) (string, error) {
	base, err := h.base()
	if err != nil {
		return "", err
	}
	return base + "/" + kind + "/" + url.PathEscape(id) + "?" + q.Encode(), nil
}

// activeChannels lists the channels that deliver video (1-based, as the app numbers them).
func (h *sdkHelper) activeChannels(ctx context.Context, id string) ([]int, error) {
	var res struct{ Channels []int }
	if err := h.call(ctx, "GET", "/channels/"+url.PathEscape(id), nil, &res); err != nil {
		return nil, err
	}
	return res.Channels, nil
}

func (h *sdkHelper) search(ctx context.Context, id string, ch int, day string) ([]Segment, error) {
	var res struct{ Segments []Segment }
	q := url.Values{"ch": {strconv.Itoa(ch)}, "date": {day}}
	if err := h.call(ctx, "GET", "/search/"+url.PathEscape(id)+"?"+q.Encode(), nil, &res); err != nil {
		return nil, err
	}
	return res.Segments, nil
}

type logWriter struct{ prefix string }

func (l *logWriter) Write(p []byte) (int, error) {
	for _, line := range strings.Split(strings.TrimRight(string(p), "\r\n"), "\n") {
		log.Printf("[%s] %s", l.prefix, line)
	}
	return len(p), nil
}

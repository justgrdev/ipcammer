package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// go2rtc does the heavy lifting: it pulls RTSP from the DVR (one connection
// per stream, only while someone watches) and re-packages it, without
// re-encoding, as WebRTC/MSE for the browser.
type Go2RTC struct {
	exe  string
	base string // http://127.0.0.1:port
	cfg  string

	mu      sync.Mutex
	streams map[string]string // name -> source, re-applied if go2rtc restarts
	ready   chan struct{}
}

var g2Client = &http.Client{Timeout: 5 * time.Second}

func startGo2RTC(ctx context.Context, exe string) (*Go2RTC, error) {
	apiPort, err := freePort()
	if err != nil {
		return nil, err
	}
	rtcPort, err := freePort()
	if err != nil {
		return nil, err
	}
	// Inline config, so go2rtc has no file to write streams (with passwords) to.
	cfg, _ := json.Marshal(map[string]any{
		"api":    map[string]any{"listen": fmt.Sprintf("127.0.0.1:%d", apiPort), "origin": "*"},
		"rtsp":   map[string]any{"listen": ""},
		"webrtc": map[string]any{"listen": fmt.Sprintf(":%d", rtcPort)},
		"log":    map[string]any{"level": "warn", "format": "text"},
	})
	g := &Go2RTC{
		exe:     exe,
		base:    fmt.Sprintf("http://127.0.0.1:%d", apiPort),
		cfg:     string(cfg),
		streams: map[string]string{},
		ready:   make(chan struct{}),
	}
	go g.supervise(ctx)
	select {
	case <-g.ready:
		return g, nil
	case <-time.After(15 * time.Second):
		return nil, fmt.Errorf("go2rtc no arrancó (%s)", exe)
	}
}

// supervise keeps go2rtc running and restores the streams after a restart.
func (g *Go2RTC) supervise(ctx context.Context) {
	first := true
	for ctx.Err() == nil {
		cmd := exec.CommandContext(ctx, g.exe, "-config", g.cfg)
		out, _ := cmd.StdoutPipe()
		cmd.Stderr = cmd.Stdout
		if err := cmd.Start(); err != nil {
			log.Printf("go2rtc: %v", err)
			time.Sleep(3 * time.Second)
			continue
		}
		killWithParent(cmd)
		go pipeLog("go2rtc", out)

		if g.waitAPI(ctx) {
			g.mu.Lock()
			for name, src := range g.streams {
				if err := g.apply(name, src); err != nil {
					log.Printf("go2rtc: restaurando %s: %v", name, err)
				}
			}
			g.mu.Unlock()
			if first {
				close(g.ready)
				first = false
			}
		}
		err := cmd.Wait()
		if ctx.Err() != nil {
			return
		}
		log.Printf("go2rtc terminó (%v), reiniciando", err)
		time.Sleep(2 * time.Second)
	}
}

func (g *Go2RTC) waitAPI(ctx context.Context) bool {
	for i := 0; i < 100 && ctx.Err() == nil; i++ {
		if resp, err := g2Client.Get(g.base + "/api"); err == nil {
			resp.Body.Close()
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// ensure creates the stream or changes its source. go2rtc only connects to
// the DVR when a viewer opens it.
func (g *Go2RTC) ensure(name, src string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.streams[name] == src {
		return nil
	}
	if err := g.apply(name, src); err != nil {
		return err
	}
	g.streams[name] = src
	return nil
}

func (g *Go2RTC) apply(name, src string) error {
	q := url.Values{"name": {name}, "src": {src}}
	req, _ := http.NewRequest(http.MethodPut, g.base+"/api/streams?"+q.Encode(), nil)
	resp, err := g2Client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == 200 {
		return nil
	}
	// With an inline config go2rtc creates the stream but answers 400 because
	// it cannot save it to a file. Trust the stream list instead.
	if g.exists(name) {
		return nil
	}
	return fmt.Errorf("go2rtc rechazó el stream (HTTP %d)", resp.StatusCode)
}

func (g *Go2RTC) exists(name string) bool {
	resp, err := g2Client.Get(g.base + "/api/streams")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var list map[string]json.RawMessage
	if json.NewDecoder(resp.Body).Decode(&list) != nil {
		return false
	}
	_, ok := list[name]
	return ok
}

// removePrefix deletes every stream whose name starts with prefix.
func (g *Go2RTC) removePrefix(prefix string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for name := range g.streams {
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		req, _ := http.NewRequest(http.MethodDelete, g.base+"/api/streams?"+url.Values{"src": {name}}.Encode(), nil)
		if resp, err := g2Client.Do(req); err == nil {
			resp.Body.Close()
		}
		delete(g.streams, name)
	}
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func pipeLog(prefix string, r io.Reader) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		log.Printf("[%s] %s", prefix, sc.Text())
	}
}

//go:build hiksdk

// Command hiksdk is a helper for ipcammer: it talks Hikvision's private SDK
// protocol (the port in the QR, 8000 by default) for devices that don't expose
// RTSP, and serves their video as MPEG-TS over local HTTP so go2rtc can read it.
//
// It is a separate program because the SDK is native code (cgo + DLLs): it
// keeps the main app pure Go and isolates SDK crashes.
//
// Protocol (all paths start with the random token given in HIKSDK_TOKEN):
//
//	POST /{t}/login                     {id,host,port,user,pass} -> channel info
//	GET  /{t}/live/{id}?ch=1&q=main|sub  MPEG-TS, runs until the client leaves
//	GET  /{t}/pb/{id}?ch=1&start=...     MPEG-TS from a recording, real-time pace
//	GET  /{t}/channels/{id}              channels that really deliver video
//	GET  /{t}/search/{id}?ch=1&date=...  recorded spans of a day
//	POST /{t}/logout/{id}
package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/elyor04/go-hikvision-sdk/hikvision"

	"ipcammer/internal/psmux"
)

type creds struct {
	Host string `json:"host"`
	Port int    `json:"port"`
	User string `json:"user"`
	Pass string `json:"pass"`
}

type session struct {
	creds
	dev *hikvision.Device
}

type server struct {
	token string
	mu    sync.Mutex
	devs  map[string]*session
}

type loginReq struct {
	ID string `json:"id"`
	creds
}

type loginResp struct {
	Serial   string `json:"serial"`
	Analog   int    `json:"analog"`
	IP       int    `json:"ip"`
	Channels int    `json:"channels"`
}

func main() {
	token := os.Getenv("HIKSDK_TOKEN")
	if len(token) < 16 {
		log.Fatal("HIKSDK_TOKEN missing (this program is started by ipcammer)")
	}
	// The SDK's components (HCNetSDKCom/, libssl...) live next to this exe.
	if exe, err := os.Executable(); err == nil {
		if err := hikvision.Configure(hikvision.Config{ComponentPath: filepath.Dir(exe)}); err != nil {
			log.Fatal(err)
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	// The parent reads the port from the first stdout line.
	fmt.Println(ln.Addr().(*net.TCPAddr).Port)

	s := &server{token: token, devs: map[string]*session{}}
	go func() { // exit with the parent even if its job object failed
		b := make([]byte, 1)
		_, _ = os.Stdin.Read(b)
		os.Exit(0)
	}()
	log.Fatal((&http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}).Serve(ln))
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 2 || subtle.ConstantTimeCompare([]byte(parts[0]), []byte(s.token)) != 1 {
		http.NotFound(w, r)
		return
	}
	op, id := parts[1], ""
	if len(parts) > 2 {
		id = parts[2]
	}
	switch op {
	case "login":
		s.login(w, r)
	case "logout":
		s.drop(id)
		w.WriteHeader(204)
	case "live":
		s.stream(w, r, id, false)
	case "pb":
		s.stream(w, r, id, true)
	case "search":
		s.search(w, r, id)
	case "channels":
		s.activeChannels(w, r, id)
	default:
		http.NotFound(w, r)
	}
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == "" {
		fail(w, 400, errors.New("petición no válida"))
		return
	}
	s.drop(req.ID)
	sess, err := s.connect(req.ID, req.creds)
	if err != nil {
		fail(w, 502, err)
		return
	}
	i := sess.dev.Info
	writeJSON(w, loginResp{Serial: i.SerialNumber, Analog: int(i.AnalogChannels), IP: int(i.IPChannels),
		Channels: int(i.AnalogChannels) + int(i.IPChannels)})
}

func (s *server) connect(id string, c creds) (*session, error) {
	dev, err := hikvision.Login(hikvision.LoginOptions{Address: c.Host, Port: uint16(c.Port), Username: c.User, Password: c.Pass})
	if err != nil {
		return nil, err
	}
	sess := &session{creds: c, dev: dev}
	s.mu.Lock()
	s.devs[id] = sess
	s.mu.Unlock()
	return sess, nil
}

func (s *server) drop(id string) {
	s.mu.Lock()
	old := s.devs[id]
	delete(s.devs, id)
	s.mu.Unlock()
	if old != nil {
		go old.dev.Close() // logout can block on a dead link
	}
}

// get returns the logged-in session for id.
func (s *server) get(id string) (*session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess := s.devs[id]; sess != nil {
		return sess, nil
	}
	return nil, errors.New("equipo sin sesión: vuelve a comprobarlo")
}

// sdkChannel maps the app's channel number (1..analog+ip) to the SDK's:
// analog channels start at StartChannel, IP channels at StartIPChannel.
func sdkChannel(i hikvision.DeviceInfo, n int) (int32, error) {
	analog := int(i.AnalogChannels)
	switch {
	case n >= 1 && n <= analog:
		return int32(int(i.StartChannel) + n - 1), nil
	case n > analog && n <= analog+int(i.IPChannels):
		return int32(int(i.StartIPChannel) + n - analog - 1), nil
	}
	return 0, fmt.Errorf("el equipo no tiene canal %d", n)
}

// stream pipes live video or a recording to the client as MPEG-TS.
func (s *server) stream(w http.ResponseWriter, r *http.Request, id string, playback bool) {
	sess, err := s.get(id)
	if err != nil {
		fail(w, 404, err)
		return
	}
	n, _ := strconv.Atoi(r.URL.Query().Get("ch"))
	ch, err := sdkChannel(sess.dev.Info, n)
	if err != nil {
		fail(w, 400, err)
		return
	}
	kind := map[bool]string{false: "live", true: "pb"}[playback]
	log.Printf("%s %s ch=%d (sdk %d) start=%s", kind, id, n, ch, r.URL.Query().Get("start"))

	if playback {
		start, err := time.Parse("2006-01-02T15:04:05", r.URL.Query().Get("start"))
		if err != nil {
			fail(w, 400, errors.New("hora de inicio no válida"))
			return
		}
		s.servePlayback(w, r, sess, id, n, ch, start)
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	q := hikvision.MainStream
	if r.URL.Query().Get("q") == "sub" {
		q = hikvision.SubStream
	}
	st, err := sess.dev.RealPlay(ctx, ch, q)
	if err != nil {
		s.dropIfDead(id, err)
		fail(w, 502, err)
		return
	}
	defer st.Close()

	beginTS(w)
	mux := psmux.New(&flushWriter{w: w, f: w.(http.Flusher)})
	copyFrames(st, mux, fmt.Sprintf("live %s ch=%d", id, n))
	_ = mux.Flush()
}

func beginTS(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "video/mp2t")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(200)
}

// copyFrames feeds the SDK's buffers to the remuxer until the stream ends or
// the client goes away (a write error). It returns how it ended.
func copyFrames(st *hikvision.Stream, mux *psmux.Remuxer, what string) error {
	began := time.Now()
	counts := map[hikvision.StreamDataType]int{}
	defer func() {
		log.Printf("%s ended after %v, buffers by type: %v", what, time.Since(began).Round(time.Millisecond), counts)
	}()
	for f := range st.Frames() {
		counts[f.Type]++
		if counts[f.Type] == 1 {
			log.Printf("%s: first buffer type %d (%d bytes) after %v", what, f.Type, len(f.Data), time.Since(began).Round(time.Millisecond))
		}
		if f.Type != hikvision.StreamData { // type 1 is the private header, 3/5 audio
			continue
		}
		if _, err := mux.Write(f.Data); err != nil {
			return err
		}
	}
	return nil
}

// openPlayback starts a remote playback from start to the end of that day.
func openPlayback(ctx context.Context, dev *hikvision.Device, ch int32, start time.Time) (*hikvision.Stream, error) {
	stop := time.Date(start.Year(), start.Month(), start.Day(), 23, 59, 59, 0, time.UTC)
	st, pb, err := dev.Playback(ctx, ch, start, stop)
	if err != nil {
		return nil, err
	}
	// A remote playback sends nothing until it is told to start.
	if err := pb.Control(hikvision.PlaybackStart); err != nil {
		st.Close()
		return nil, err
	}
	return st, nil
}

// servePlayback plays a recording at real-time speed from start to the end of
// that day. The SDK itself continues across the gaps between motion clips.
func (s *server) servePlayback(w http.ResponseWriter, r *http.Request, sess *session, id string, n int, ch int32, start time.Time) {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	st, err := openPlayback(ctx, sess.dev, ch, start)
	if err != nil {
		fail(w, 502, err)
		return
	}
	defer st.Close()
	beginTS(w)
	mux := psmux.New(&flushWriter{w: w, f: w.(http.Flusher)})
	mux.Pace = pacer()
	copyFrames(st, mux, fmt.Sprintf("pb %s ch=%d", id, n))
	_ = mux.Flush()
}

// pacer returns a Pace func that sleeps so frames leave at their timestamps.
func pacer() func(int64) {
	var t0 time.Time
	var pts0 int64
	return func(pts int64) {
		if t0.IsZero() || pts < pts0 {
			t0, pts0 = time.Now(), pts
			return
		}
		due := t0.Add(time.Duration(pts-pts0) * time.Second / 90000)
		if d := time.Until(due); d > 0 {
			time.Sleep(min(d, time.Second))
		}
	}
}

type flushWriter struct {
	w http.ResponseWriter
	f http.Flusher
}

func (fw *flushWriter) Write(p []byte) (int, error) {
	n, err := fw.w.Write(p)
	fw.f.Flush()
	return n, err
}

// dropIfDead forgets a session whose link looks broken so the next login is fresh.
func (s *server) dropIfDead(id string, err error) {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "network") || strings.Contains(msg, "user") || strings.Contains(msg, "connect") {
		s.drop(id)
	}
}

type segment struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

func (s *server) search(w http.ResponseWriter, r *http.Request, id string) {
	sess, err := s.get(id)
	if err != nil {
		fail(w, 404, err)
		return
	}
	n, _ := strconv.Atoi(r.URL.Query().Get("ch"))
	ch, err := sdkChannel(sess.dev.Info, n)
	if err != nil {
		fail(w, 400, err)
		return
	}
	day, err := time.Parse("2006-01-02", r.URL.Query().Get("date"))
	if err != nil {
		fail(w, 400, errors.New("fecha no válida"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	recs, err := sess.dev.FindRecordings(ctx, ch, day, day.Add(24*time.Hour-time.Second))
	if err != nil {
		fail(w, 502, err)
		return
	}
	segs := []segment{}
	for _, rec := range recs {
		a, b := daySec(rec.Start, day), daySec(rec.Stop, day)
		if b > a {
			segs = append(segs, segment{a, b})
		}
	}
	writeJSON(w, map[string]any{"segments": segs})
}

// daySec is the wall-clock reading of t, in seconds since `day` 00:00, clipped.
func daySec(t time.Time, day time.Time) int {
	wall := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
	return max(0, min(86400, int(wall.Sub(day).Seconds())))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, err error) {
	log.Printf("error %d: %v", code, err)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

// countWriter counts the TS bytes the remuxer emits.
type countWriter struct{ n int }

func (c *countWriter) Write(p []byte) (int, error) { c.n += len(p); return len(p), nil }

// activeChannels opens every channel's sub stream and reports those that
// deliver a video frame within a few seconds. A recorder declares channels it
// has no camera on (unused analog inputs, unconfigured IP slots); those would
// only show as empty tiles.
func (s *server) activeChannels(w http.ResponseWriter, r *http.Request, id string) {
	sess, err := s.get(id)
	if err != nil {
		fail(w, 404, err)
		return
	}
	total := int(sess.dev.Info.AnalogChannels) + int(sess.dev.Info.IPChannels)
	ok := make([]bool, total+1)
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6) // don't open dozens of streams at once
	for n := 1; n <= total; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			ok[n] = hasVideo(r.Context(), sess.dev, n)
		}()
	}
	wg.Wait()
	out := []int{}
	for n := 1; n <= total; n++ {
		if ok[n] {
			out = append(out, n)
		}
	}
	writeJSON(w, map[string]any{"channels": out})
}

func hasVideo(ctx context.Context, dev *hikvision.Device, n int) bool {
	ch, err := sdkChannel(dev.Info, n)
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	st, err := dev.RealPlay(ctx, ch, hikvision.SubStream)
	if err != nil {
		return false
	}
	defer st.Close()
	cw := &countWriter{}
	mux := psmux.New(cw)
	for f := range st.Frames() {
		if f.Type != hikvision.StreamData {
			continue
		}
		mux.Write(f.Data)
		if cw.n > 0 {
			return true
		}
	}
	return false
}

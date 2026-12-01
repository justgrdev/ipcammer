package main

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
)

type App struct {
	store  *Store
	sdk    *sdkHelper
	rtspPB *rtspProxy
	g2     *Go2RTC
	pbSeq  atomic.Int64
	checks checks
}

// ---------- cameras ----------

type camInput struct {
	Name     string `json:"name"`
	Host     string `json:"host"`
	User     string `json:"user"`
	Pass     string `json:"pass"`
	RTSPPort int    `json:"rtspPort"`
	HTTPPort int    `json:"httpPort"`
	SDKPort  int    `json:"sdkPort"`
	Channels string `json:"channels"`
}

func (in *camInput) apply(c *Camera) error {
	host := strings.TrimSpace(in.Host)
	for _, p := range []string{"http://", "https://", "rtsp://"} {
		host = strings.TrimPrefix(host, p)
	}
	host = strings.TrimRight(host, "/")
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host == "" {
		return errors.New("falta la dirección")
	}
	if _, err := parseChannelSpec(in.Channels); err != nil {
		return err
	}
	c.Host = host
	c.Name = strings.TrimSpace(in.Name)
	if c.Name == "" {
		c.Name = host
	}
	c.User = strings.TrimSpace(in.User)
	c.RTSPPort = portOr(in.RTSPPort, 554)
	c.HTTPPort = portOr(in.HTTPPort, 80)
	if in.SDKPort > 0 {
		c.SDKPort = in.SDKPort
	}
	c.ChannelSpec = strings.TrimSpace(in.Channels)
	if c.ChannelSpec == "" {
		c.ChannelSpec = "auto"
	}
	if in.Pass != "" {
		enc, err := protect(in.Pass)
		if err != nil {
			return err
		}
		c.PassEnc = enc
	}
	return nil
}

func portOr(p, def int) int {
	if p > 0 && p < 65536 {
		return p
	}
	return def
}

// view is what the UI gets: no password, and whether a check is pending.
func (a *App) view(c Camera) Camera {
	c.PassEnc = ""
	c.Caps.Checking = a.checking(c.ID) || c.Caps.Checked.IsZero()
	if c.Channels == nil {
		c.Channels = []int{}
	}
	return c
}

func (a *App) listCameras(w http.ResponseWriter, r *http.Request) {
	cams := a.store.list()
	for i := range cams {
		cams[i] = a.view(cams[i])
	}
	writeJSON(w, cams)
}

func (a *App) createCamera(w http.ResponseWriter, r *http.Request) {
	var in camInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		httpErr(w, 400, err)
		return
	}
	c := Camera{ID: randHex(4)}
	if err := in.apply(&c); err != nil {
		httpErr(w, 400, err)
		return
	}
	if err := a.store.put(c); err != nil {
		httpErr(w, 500, err)
		return
	}
	a.startCheck(c.ID) // ports, credentials and channels: in the background
	writeJSON(w, a.view(c))
}

func (a *App) updateCamera(w http.ResponseWriter, r *http.Request) {
	c, ok := a.store.get(r.PathValue("id"))
	if !ok {
		httpErr(w, 404, errors.New("no existe"))
		return
	}
	var in camInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		httpErr(w, 400, err)
		return
	}
	if err := in.apply(&c); err != nil {
		httpErr(w, 400, err)
		return
	}
	a.g2.removePrefix(streamPrefix(c.ID))
	a.sdk.forget(c.ID)
	c.Caps, c.Channels = Caps{}, nil // stale until checked again
	if err := a.store.put(c); err != nil {
		httpErr(w, 500, err)
		return
	}
	a.startCheck(c.ID)
	writeJSON(w, a.view(c))
}

func (a *App) deleteCamera(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a.g2.removePrefix(streamPrefix(id))
	a.sdk.forget(id)
	if err := a.store.remove(id); err != nil {
		httpErr(w, 500, err)
		return
	}
	w.WriteHeader(204)
}

// probeCamera checks the device (or joins the check already running) and
// answers when it is done.
func (a *App) probeCamera(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, ok := a.store.get(id); !ok {
		httpErr(w, 404, errors.New("no existe"))
		return
	}
	select {
	case <-a.startCheck(id):
	case <-r.Context().Done():
		return
	}
	c, ok := a.store.get(id)
	if !ok {
		httpErr(w, 404, errors.New("no existe"))
		return
	}
	writeJSON(w, a.view(c))
}

// ---------- QR ----------

func (a *App) decodeQR(w http.ResponseWriter, r *http.Request) {
	var text string
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		f, _, err := r.FormFile("image")
		if err != nil {
			httpErr(w, 400, err)
			return
		}
		defer f.Close()
		if text, err = readQRImage(f); err != nil {
			httpErr(w, 422, err)
			return
		}
	} else {
		var body struct{ Text string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			httpErr(w, 400, err)
			return
		}
		text = body.Text
	}
	exp, err := parseQR(text)
	if err != nil {
		httpErr(w, 422, err)
		return
	}
	writeJSON(w, exp)
}

// go2rtcProxy exposes only what the player needs (its JS and the WebSocket),
// not go2rtc's API, which would reveal stream URLs with passwords.
func (a *App) go2rtcProxy() http.Handler {
	target, _ := url.Parse(a.g2.base)
	rp := &httputil.ReverseProxy{Rewrite: func(pr *httputil.ProxyRequest) {
		pr.SetURL(target)
		pr.Out.URL.Path = strings.TrimPrefix(pr.In.URL.Path, "/go2rtc")
		pr.Out.URL.RawPath = ""
	}}
	allowed := map[string]bool{"/go2rtc/api/ws": true, "/go2rtc/video-stream.js": true, "/go2rtc/video-rtc.js": true}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed[r.URL.Path] || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		rp.ServeHTTP(w, r)
	})
}

func (a *App) routes(static http.Handler) *http.ServeMux {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/cameras", a.listCameras)
	m.HandleFunc("POST /api/cameras", a.createCamera)
	m.HandleFunc("PUT /api/cameras/{id}", a.updateCamera)
	m.HandleFunc("DELETE /api/cameras/{id}", a.deleteCamera)
	m.HandleFunc("POST /api/cameras/{id}/probe", a.probeCamera)
	m.HandleFunc("GET /api/cameras/{id}/live", a.live)
	m.HandleFunc("GET /api/cameras/{id}/recordings", a.recordings)
	m.HandleFunc("POST /api/cameras/{id}/playback", a.playback)
	m.HandleFunc("POST /api/qr", a.decodeQR)
	m.Handle("/go2rtc/", a.go2rtcProxy())
	m.Handle("/", static)
	return m
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func httpErr(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

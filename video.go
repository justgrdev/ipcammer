package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

func streamPrefix(camID string) string { return "c" + camID + "_" }

func (a *App) camChannel(w http.ResponseWriter, r *http.Request) (Camera, int, bool) {
	c, ok := a.store.get(r.PathValue("id"))
	if !ok {
		httpErr(w, 404, errors.New("no existe"))
		return c, 0, false
	}
	ch, err := strconv.Atoi(r.URL.Query().Get("ch"))
	if err != nil || ch < 1 || ch > 256 {
		httpErr(w, 400, errors.New("canal no válido"))
		return c, 0, false
	}
	return c, ch, true
}

// live returns the go2rtc stream name for a channel. q=sub (grid) or main.
func (a *App) live(w http.ResponseWriter, r *http.Request) {
	c, ch, ok := a.camChannel(w, r)
	if !ok {
		return
	}
	if c.Caps.Live == "" {
		httpErr(w, 409, errors.New(orDefault(c.Caps.LiveError, "este equipo no permite ver en directo")))
		return
	}
	q := "main"
	if r.URL.Query().Get("q") == "sub" {
		q = "sub"
	}
	name := fmt.Sprintf("%slive_%d_%s", streamPrefix(c.ID), ch, q)

	var src string
	if c.Caps.Live == "sdk" {
		if err := a.sdk.ensure(r.Context(), &c); err != nil {
			httpErr(w, 502, err)
			return
		}
		u, err := a.sdk.streamURL("live", c.ID, url.Values{"ch": {strconv.Itoa(ch)}, "q": {q}})
		if err != nil {
			httpErr(w, 502, err)
			return
		}
		src = u
	} else {
		n := 1
		if q == "sub" {
			n = 2
		}
		src = c.rtspURL(c.password(), fmt.Sprintf("/Streaming/Channels/%d0%d", ch, n), "") + "#backchannel=0"
	}
	if err := a.g2.ensure(name, src); err != nil {
		httpErr(w, 502, err)
		return
	}
	writeJSON(w, map[string]string{"stream": name})
}

func (a *App) recordings(w http.ResponseWriter, r *http.Request) {
	c, ch, ok := a.camChannel(w, r)
	if !ok {
		return
	}
	day := r.URL.Query().Get("date")
	if _, err := time.Parse("2006-01-02", day); err != nil {
		httpErr(w, 400, errors.New("fecha no válida"))
		return
	}
	if !c.Caps.Search {
		httpErr(w, 409, errors.New("este equipo no permite buscar grabaciones"))
		return
	}
	var segs []Segment
	var err error
	if c.Caps.Play == "sdk" {
		if err = a.sdk.ensure(r.Context(), &c); err == nil {
			segs, err = a.sdk.search(r.Context(), c.ID, ch, day)
		}
	} else {
		d, _ := time.Parse("2006-01-02", day)
		segs, err = newISAPI(&c, c.password()).searchDay(r.Context(), ch, d)
	}
	if err != nil {
		httpErr(w, 502, err)
		return
	}
	if segs == nil {
		segs = []Segment{}
	}
	writeJSON(w, map[string]any{"segments": segs})
}

// playback points a fresh go2rtc stream at the recording from `start`
// (device local time, "2006-01-02T15:04:05") to the end of that day.
func (a *App) playback(w http.ResponseWriter, r *http.Request) {
	c, ch, ok := a.camChannel(w, r)
	if !ok {
		return
	}
	if c.Caps.Play == "" {
		httpErr(w, 409, errors.New(orDefault(c.Caps.PlayError, "este equipo no permite ver grabaciones")))
		return
	}
	start, err := time.Parse("2006-01-02T15:04:05", r.URL.Query().Get("start"))
	if err != nil {
		httpErr(w, 400, errors.New("hora no válida"))
		return
	}
	var src string
	if c.Caps.Play == "sdk" {
		if err := a.sdk.ensure(r.Context(), &c); err != nil {
			httpErr(w, 502, err)
			return
		}
		src, err = a.sdk.streamURL("pb", c.ID, url.Values{"ch": {strconv.Itoa(ch)}, "start": {start.Format("2006-01-02T15:04:05")}})
		if err != nil {
			httpErr(w, 502, err)
			return
		}
	} else {
		n := 1 // recordings are normally the main stream; some devices keep a sub one too
		if r.URL.Query().Get("q") == "sub" {
			n = 2
		}
		end := time.Date(start.Year(), start.Month(), start.Day(), 23, 59, 59, 0, time.UTC)
		// Through rtspProxy: it adds the Range header that makes the recorder
		// start at `start` rather than at the beginning of the file.
		src = a.rtspPB.add(&proxyTarget{
			host:  net.JoinHostPort(c.Host, strconv.Itoa(c.RTSPPort)),
			path:  fmt.Sprintf("/Streaming/tracks/%d0%d", ch, n),
			query: "starttime=" + start.Format("20060102T150405Z") + "&endtime=" + end.Format("20060102T150405Z"),
			user:  c.User,
			pass:  c.password(),
			clock: start.Format("20060102T150405Z"),
		}) + "#backchannel=0"
	}

	prefix := fmt.Sprintf("%spb_%d_", streamPrefix(c.ID), ch)
	a.g2.removePrefix(prefix)
	name := fmt.Sprintf("%s%d", prefix, a.pbSeq.Add(1))
	if err := a.g2.ensure(name, src); err != nil {
		httpErr(w, 502, err)
		return
	}
	writeJSON(w, map[string]string{"stream": name})
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

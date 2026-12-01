package main

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"
)

// probe works out, separately, whether live video and recordings are
// reachable and how: many sites expose only one of them, or only the SDK
// port. It stops early on wrong credentials (DVRs lock accounts after a few
// failed logins).
func (a *App) probe(ctx context.Context, c *Camera) {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	pass := c.password()
	caps := Caps{Checked: time.Now()}

	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); caps.RTSP = tcpOpen(ctx, c.Host, c.RTSPPort) }()
	go func() { defer wg.Done(); caps.HTTP = tcpOpen(ctx, c.Host, c.HTTPPort) }()
	go func() { defer wg.Done(); caps.SDKOpen = tcpOpen(ctx, c.Host, c.SDKPort) }()
	wg.Wait()

	manual, _ := parseChannelSpec(c.ChannelSpec)
	var channels []int
	badLogin := false

	// ---- RTSP: live video and, maybe, recordings ----
	if caps.RTSP {
		var found []int
		r, err := rtspDescribe(ctx, c.Host, c.RTSPPort, "/Streaming/Channels/101", c.User, pass)
		switch {
		case err != nil:
			caps.LiveError = "Error RTSP: " + err.Error()
		case r.Status == 401:
			badLogin = true
			caps.Error = "Usuario o contraseña incorrectos."
		case r.Status == 200:
			caps.CodecMain = r.Codec
			found = append(found, 1)
			if s, err := rtspDescribe(ctx, c.Host, c.RTSPPort, "/Streaming/Channels/102", c.User, pass); err == nil && s.Status == 200 {
				caps.CodecSub = s.Codec
			}
		}
		if err == nil && !badLogin && manual == nil {
			found = append(found, discoverChannels(ctx, c, pass)...)
		}
		if len(found) > 0 || manual != nil {
			if err == nil && !badLogin {
				caps.Live = "rtsp"
				channels = found
			}
		}
	} else {
		caps.LiveError = fmt.Sprintf("El puerto RTSP %d no responde.", c.RTSPPort)
	}

	// ---- HTTP (ISAPI): model and recording search ----
	var isa *isapi
	if caps.HTTP && !badLogin && pass != "" {
		isa = newISAPI(c, pass)
		if di, code, err := isa.deviceInfo(ctx); di != nil {
			caps.Model = di.Model
		} else if code == 401 && caps.Live == "" {
			caps.PlayError = "La API HTTP rechazó el usuario."
		} else if err != nil {
			log.Printf("ISAPI %s: %v", c.Host, err)
			isa = nil
		} else {
			isa = nil
		}
	}
	firstCh := 1
	if len(channels) > 0 {
		firstCh = channels[0]
	} else if len(manual) > 0 {
		firstCh = manual[0]
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	if isa != nil {
		if segs, err := isa.searchDay(ctx, firstCh, today); err == nil {
			caps.Play, caps.Search = "rtsp", true
			caps.PlaySub = hasSubRecording(ctx, c, pass, firstCh, today, segs)
		} else {
			log.Printf("ISAPI search %s: %v", c.Host, err)
		}
	}
	// No search: recordings may still play by time over RTSP.
	if caps.Play == "" && caps.RTSP && !badLogin {
		caps.Play, caps.PlayNote = checkRTSPPlayback(ctx, c, pass, firstCh)
		if caps.Play == "" {
			caps.PlayError = "El equipo no entrega grabaciones por RTSP."
		}
	}

	// ---- SDK: whatever RTSP couldn't do ----
	// Also when recordings play but cannot be searched: the SDK can give the timeline.
	needSDK := !badLogin && c.SDKPort > 0 && caps.SDKOpen && a.sdk.available() && (caps.Live == "" || caps.Play == "" || !caps.Search)
	if needSDK {
		a.probeSDK(ctx, c, pass, &caps, &channels)
	} else if !badLogin && caps.Live == "" && caps.Play == "" && caps.SDKOpen && c.SDKPort > 0 {
		caps.Error = "No se pudo usar el puerto del SDK."
	}

	if manual != nil {
		channels = manual
	}
	if caps.Live == "" && caps.Play == "" && caps.Error == "" {
		caps.Error = explainNothing(c, &caps)
	}
	if caps.Live != "" && len(channels) == 0 {
		caps.Live = ""
		caps.LiveError = "No se encontró ningún canal (prueba a indicarlos a mano)."
		if caps.Play == "" {
			caps.Error = caps.LiveError
		}
	}
	c.Channels = channels
	c.Caps = caps
}

// probeSDK tries the private protocol for what is still missing.
func (a *App) probeSDK(ctx context.Context, c *Camera, pass string, caps *Caps, channels *[]int) {
	if !a.sdk.available() {
		if caps.Live == "" && caps.Play == "" {
			caps.Error = fmt.Sprintf("Solo responde el puerto %d (SDK de Hikvision) y falta el componente bin\\hiksdk.exe.", c.SDKPort)
		}
		return
	}
	info, err := a.sdk.login(ctx, c, pass)
	if err != nil {
		if caps.Live == "" {
			caps.LiveError = "SDK: " + err.Error()
		}
		if caps.Play == "" {
			caps.PlayError = "SDK: " + err.Error()
		}
		if err.Error() == "Usuario o contraseña incorrectos." && caps.Live == "" && caps.Play == "" {
			caps.Error = err.Error()
		}
		return
	}
	if info.Serial != "" && caps.Model == "" {
		caps.Model = info.Serial
	}
	if caps.Live == "" {
		caps.Live, caps.LiveError = "sdk", ""
		*channels = seq(info.Channels)
		if act, err := a.sdk.activeChannels(ctx, c.ID); err == nil && len(act) > 0 {
			*channels = act
		}
		caps.Error = ""
	}
	if caps.Play == "" || !caps.Search {
		if _, err := a.sdk.search(ctx, c.ID, 1, time.Now().Format("2006-01-02")); err == nil {
			caps.Play, caps.Search, caps.PlayError, caps.PlayNote = "sdk", true, "", ""
		} else {
			caps.PlayError = "SDK: " + err.Error()
		}
	}
}

// hasSubRecording tells whether the recorder also keeps the low-quality
// stream: most only record the main one and answer 400 for track x02.
func hasSubRecording(ctx context.Context, c *Camera, pass string, ch int, day time.Time, segs []Segment) bool {
	if len(segs) == 0 {
		return false
	}
	at := day.Add(time.Duration(segs[len(segs)-1].Start+1) * time.Second)
	path := fmt.Sprintf("/Streaming/tracks/%d02?starttime=%s&endtime=%s", ch, at.Format("20060102T150405Z"), at.Add(time.Minute).Format("20060102T150405Z"))
	r, err := rtspDescribe(ctx, c.Host, c.RTSPPort, path, c.User, pass)
	return err == nil && r.Status == 200
}

// checkRTSPPlayback asks for a recording from the last hour. 200 proves it
// works; 404 only says nothing was recorded then, so it is accepted but not
// verified; the other answers mean the device refuses.
func checkRTSPPlayback(ctx context.Context, c *Camera, pass string, ch int) (play, note string) {
	end := time.Now().UTC()
	start := end.Add(-time.Hour)
	path := fmt.Sprintf("/Streaming/tracks/%d01?starttime=%s&endtime=%s", ch, start.Format("20060102T150405Z"), end.Format("20060102T150405Z"))
	r, err := rtspDescribe(ctx, c.Host, c.RTSPPort, path, c.User, pass)
	switch {
	case err != nil:
		return "", ""
	case r.Status == 200:
		return "rtsp", ""
	case r.Status == 404:
		return "rtsp", "No se pudo comprobar si el equipo permite ver grabaciones (no había ninguna en la última hora). Elige una hora y pulsa Reproducir."
	}
	return "", ""
}

func explainNothing(c *Camera, caps *Caps) string {
	switch {
	case caps.SDKOpen && !caps.RTSP:
		return fmt.Sprintf("Solo responde el puerto %d (SDK de Hikvision), que no sirve para vídeo estándar. Pide que redirijan también el puerto %d (RTSP).", c.SDKPort, c.RTSPPort)
	case !caps.RTSP && !caps.HTTP:
		return "El equipo no responde. Puede estar apagado, o no tener redirigidos los puertos en el router."
	}
	return "No se pudo acceder ni al directo ni a las grabaciones."
}

func seq(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i + 1
	}
	return out
}

// discoverChannels asks for channels 2..32 (main stream) a few at a time.
func discoverChannels(ctx context.Context, c *Camera, pass string) []int {
	const maxCh, workers = 32, 4
	ok := make([]bool, maxCh+1)
	next := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ch := range next {
				r, err := rtspDescribe(ctx, c.Host, c.RTSPPort, fmt.Sprintf("/Streaming/Channels/%d01", ch), c.User, pass)
				ok[ch] = err == nil && r.Status == 200
			}
		}()
	}
	for ch := 2; ch <= maxCh; ch++ {
		next <- ch
	}
	close(next)
	wg.Wait()
	var out []int
	for ch := 2; ch <= maxCh; ch++ {
		if ok[ch] {
			out = append(out, ch)
		}
	}
	return out
}

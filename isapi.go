package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"time"
)

// ISAPI is Hikvision's HTTP API. We use it only where RTSP can't help:
// device info and searching which time spans have recordings.

type isapi struct {
	base       string
	user, pass string
}

var isapiHTTP = &http.Client{Timeout: 15 * time.Second}

func newISAPI(c *Camera, pass string) *isapi {
	return &isapi{base: "http://" + net.JoinHostPort(c.Host, strconv.Itoa(c.HTTPPort)), user: c.User, pass: pass}
}

func (c *isapi) do(ctx context.Context, method, path string, body []byte) ([]byte, int, error) {
	send := func(auth string) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/xml")
		}
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		return isapiHTTP.Do(req)
	}
	resp, err := send("")
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		resp.Body.Close()
		auth, err := authHeader(resp.Header.Values("WWW-Authenticate"), method, path, c.user, c.pass)
		if err != nil {
			return nil, 0, err
		}
		if resp, err = send(auth); err != nil {
			return nil, 0, err
		}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return data, resp.StatusCode, err
}

type deviceInfo struct {
	Name     string `xml:"deviceName"`
	Model    string `xml:"model"`
	Firmware string `xml:"firmwareVersion"`
}

func (c *isapi) deviceInfo(ctx context.Context) (*deviceInfo, int, error) {
	data, code, err := c.do(ctx, "GET", "/ISAPI/System/deviceInfo", nil)
	if err != nil || code != 200 {
		return nil, code, err
	}
	var di deviceInfo
	if err := xml.Unmarshal(data, &di); err != nil {
		return nil, code, err
	}
	return &di, code, nil
}

// Segment is a recorded span within one day, in seconds since 00:00 (device time).
type Segment struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type cmSearchResult struct {
	Status string `xml:"responseStatusStrg"`
	Num    int    `xml:"numOfMatches"`
	Items  []struct {
		Start string `xml:"timeSpan>startTime"`
		End   string `xml:"timeSpan>endTime"`
	} `xml:"matchList>searchMatchItem"`
}

// searchDay lists recorded spans of one channel on one day.
func (c *isapi) searchDay(ctx context.Context, channel int, day time.Time) ([]Segment, error) {
	dayStr := day.Format("2006-01-02")
	var segs []Segment
	pos := 0
	for page := 0; page < 20; page++ {
		body := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<CMSearchDescription>
<searchID>%s</searchID>
<trackList><trackID>%d</trackID></trackList>
<timeSpanList><timeSpan><startTime>%sT00:00:00Z</startTime><endTime>%sT23:59:59Z</endTime></timeSpan></timeSpanList>
<maxResults>100</maxResults>
<searchResultPostion>%d</searchResultPostion>
<metadataList><metadataDescriptor>//recordType.meta.std-cgi.com</metadataDescriptor></metadataList>
</CMSearchDescription>`, uuid(), channel*100+1, dayStr, dayStr, pos)
		data, code, err := c.do(ctx, "POST", "/ISAPI/ContentMgmt/search", []byte(body))
		if err != nil {
			return nil, err
		}
		if code != 200 {
			return nil, fmt.Errorf("el equipo respondió HTTP %d a la búsqueda", code)
		}
		var res cmSearchResult
		if err := xml.Unmarshal(data, &res); err != nil {
			return nil, err
		}
		for _, it := range res.Items {
			s, e := daySeconds(it.Start, day), daySeconds(it.End, day)
			if e > s {
				segs = append(segs, Segment{s, e})
			}
		}
		pos += len(res.Items)
		if res.Status != "MORE" || len(res.Items) == 0 {
			break
		}
	}
	return mergeSegments(segs), nil
}

// daySeconds converts a device timestamp to seconds within `day`, clipped to
// [0, 86400]. Hikvision writes local device time, often with a bogus "Z", so
// the zone suffix is ignored.
func daySeconds(ts string, day time.Time) int {
	if len(ts) < 19 {
		return 0
	}
	t, err := time.Parse("2006-01-02T15:04:05", ts[:19])
	if err != nil {
		return 0
	}
	sec := int(t.Sub(day).Seconds())
	return max(0, min(86400, sec))
}

func mergeSegments(s []Segment) []Segment {
	sort.Slice(s, func(i, j int) bool { return s[i].Start < s[j].Start })
	var out []Segment
	for _, seg := range s {
		if n := len(out); n > 0 && seg.Start <= out[n-1].End+2 {
			out[n-1].End = max(out[n-1].End, seg.End)
			continue
		}
		out = append(out, seg)
	}
	return out
}

func uuid() string {
	b := randHex(16)
	return b[0:8] + "-" + b[8:12] + "-" + b[12:16] + "-" + b[16:20] + "-" + b[20:32]
}

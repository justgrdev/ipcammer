package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"time"
)

// rtspProxy sits between go2rtc and a recorder for RTSP playback. Hikvision
// recorders ignore the start time in the URL and play from the beginning of
// the file that contains it (which can start hours earlier); they only honour
// it when PLAY carries "Range: clock=...". go2rtc can't send that header, so it
// connects here instead and this proxy forwards everything, adding the
// credentials and the Range.
type rtspProxy struct {
	port int

	mu      sync.Mutex
	targets map[string]*proxyTarget
	order   []string // oldest first, to cap the map
}

type proxyTarget struct {
	host       string // host:port of the recorder
	path       string // e.g. /Streaming/tracks/301
	query      string // starttime=...&endtime=...
	user, pass string
	clock      string // 20261201T020000Z
}

func startRTSPProxy() (*rtspProxy, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &rtspProxy{port: ln.Addr().(*net.TCPAddr).Port, targets: map[string]*proxyTarget{}}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go p.serve(c)
		}
	}()
	return p, nil
}

// add registers a playback and returns the URL go2rtc should open.
func (p *rtspProxy) add(t *proxyTarget) string {
	tok := randHex(12)
	p.mu.Lock()
	p.targets[tok] = t
	p.order = append(p.order, tok)
	if len(p.order) > 64 {
		delete(p.targets, p.order[0])
		p.order = p.order[1:]
	}
	p.mu.Unlock()
	return fmt.Sprintf("rtsp://127.0.0.1:%d/pb/%s", p.port, tok)
}

type rtspMsg struct {
	first string // request or status line
	hdr   textproto.MIMEHeader
	body  []byte
}

// readMsg reads one RTSP message; interleaved binary frames ($) are passed to
// onFrame instead.
func readMsg(br *bufio.Reader, tp *textproto.Reader, onFrame func([]byte) error) (*rtspMsg, error) {
	for {
		b, err := br.Peek(1)
		if err != nil {
			return nil, err
		}
		if b[0] == '$' {
			h := make([]byte, 4)
			if _, err := io.ReadFull(br, h); err != nil {
				return nil, err
			}
			frame := make([]byte, 4+int(binary.BigEndian.Uint16(h[2:])))
			copy(frame, h)
			if _, err := io.ReadFull(br, frame[4:]); err != nil {
				return nil, err
			}
			if err := onFrame(frame); err != nil {
				return nil, err
			}
			continue
		}
		line, err := tp.ReadLine()
		if err != nil {
			return nil, err
		}
		if line == "" {
			continue
		}
		hdr, err := tp.ReadMIMEHeader()
		if err != nil {
			return nil, err
		}
		m := &rtspMsg{first: line, hdr: hdr}
		if n, _ := strconv.Atoi(hdr.Get("Content-Length")); n > 0 && n < 1<<20 {
			m.body = make([]byte, n)
			if _, err := io.ReadFull(br, m.body); err != nil {
				return nil, err
			}
		}
		return m, nil
	}
}

// rtspNames undoes Go's MIME canonicalization for RTSP headers whose standard
// spelling differs: some recorders reject "Cseq" with 400 Bad Request.
var rtspNames = map[string]string{
	"Cseq":             "CSeq",
	"Www-Authenticate": "WWW-Authenticate",
	"Rtp-Info":         "RTP-Info",
}

func (m *rtspMsg) bytes() []byte {
	var sb strings.Builder
	sb.WriteString(m.first + "\r\n")
	if v := m.hdr.Get("CSeq"); v != "" { // first, as every RTSP client does
		sb.WriteString("CSeq: " + v + "\r\n")
	}
	for k, vs := range m.hdr {
		if k == "Cseq" {
			continue
		}
		if name, ok := rtspNames[k]; ok {
			k = name
		}
		for _, v := range vs {
			sb.WriteString(k + ": " + v + "\r\n")
		}
	}
	sb.WriteString("\r\n")
	return append([]byte(sb.String()), m.body...)
}

func (p *rtspProxy) serve(client net.Conn) {
	defer client.Close()
	cbr := bufio.NewReaderSize(client, 1<<16)
	ctp := textproto.NewReader(cbr)

	var dvr net.Conn
	var dbr *bufio.Reader
	var t *proxyTarget
	var clientMu sync.Mutex // responses and media frames both go to the client
	writeClient := func(b []byte) error {
		clientMu.Lock()
		defer clientMu.Unlock()
		_ = client.SetWriteDeadline(time.Now().Add(10 * time.Second))
		_, err := client.Write(b)
		return err
	}
	responses := make(chan *rtspMsg, 4)
	var chal []string
	seq := 0
	prefix := fmt.Sprintf("rtsp://127.0.0.1:%d/pb/", p.port)

	for {
		req, err := readMsg(cbr, ctp, func(f []byte) error {
			if dvr == nil {
				return errors.New("media before setup")
			}
			_, err := dvr.Write(f) // RTCP receiver reports
			return err
		})
		if err != nil {
			break
		}
		parts := strings.SplitN(req.first, " ", 3)
		if len(parts) != 3 {
			break
		}
		method, uri := parts[0], parts[1]

		if t == nil { // first request names the playback
			rest, ok := strings.CutPrefix(uri, prefix)
			tok, _, _ := strings.Cut(rest, "/")
			p.mu.Lock()
			t = p.targets[tok]
			p.mu.Unlock()
			if !ok || t == nil {
				_ = writeClient([]byte("RTSP/1.0 404 Not Found\r\nCSeq: " + req.hdr.Get("CSeq") + "\r\n\r\n"))
				return
			}
			if dvr, err = net.DialTimeout("tcp", t.host, 8*time.Second); err != nil {
				_ = writeClient([]byte("RTSP/1.0 503 Service Unavailable\r\nCSeq: " + req.hdr.Get("CSeq") + "\r\n\r\n"))
				return
			}
			defer dvr.Close()
			dbr = bufio.NewReaderSize(dvr, 1<<16)
			go func() { // recorder -> client: media straight through, responses to the request loop
				defer close(responses)
				dtp := textproto.NewReader(dbr)
				for {
					m, err := readMsg(dbr, dtp, writeClient)
					if err != nil {
						return
					}
					responses <- m
				}
			}()
		}

		// Point the request at the recorder: /pb/<tok>[/trackID=1] -> path[/trackID=1]?query
		if rest, ok := strings.CutPrefix(uri, prefix); ok {
			_, sub, _ := strings.Cut(rest, "/")
			uri = "rtsp://" + t.host + t.path
			if sub != "" {
				uri += "/" + sub
			}
			if t.query != "" {
				uri += "?" + t.query
			}
		}
		clientCSeq := req.hdr.Get("CSeq")
		req.hdr.Del("Authorization")
		if method == "PLAY" {
			req.hdr.Set("Range", "clock="+t.clock+"-")
		}

		var resp *rtspMsg
		for attempt := 0; attempt < 2; attempt++ {
			seq++
			req.first = method + " " + uri + " RTSP/1.0"
			req.hdr.Set("CSeq", strconv.Itoa(seq))
			if chal != nil {
				a, err := authHeader(chal, method, uri, t.user, t.pass)
				if err != nil {
					return
				}
				req.hdr.Set("Authorization", a)
			}
			_ = dvr.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err := dvr.Write(req.bytes()); err != nil {
				return
			}
			var ok bool
			select {
			case resp, ok = <-responses:
			case <-time.After(15 * time.Second):
			}
			if !ok || resp == nil {
				return
			}
			if strings.Contains(resp.first, " 401 ") && chal == nil {
				chal = resp.hdr.Values("WWW-Authenticate")
				continue
			}
			break
		}
		resp.hdr.Set("CSeq", clientCSeq)
		resp.hdr.Del("WWW-Authenticate")
		if err := writeClient(resp.bytes()); err != nil {
			return
		}
		if method == "TEARDOWN" {
			return
		}
	}
	if t != nil {
		log.Printf("rtsp playback proxy: %s closed", t.host)
	}
}

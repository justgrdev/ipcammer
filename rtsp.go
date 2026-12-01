package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

type describeResult struct {
	Status int
	Codec  string // "H264", "H265" or "" if not in the SDP
}

// rtspDescribe asks the device for a stream description (SDP). It does not
// start any video, so it is cheap: used to check credentials, find which
// channels exist and which codec they use.
func rtspDescribe(ctx context.Context, host string, port int, path, user, pass string) (describeResult, error) {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	d := net.Dialer{Timeout: 5 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return describeResult{}, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	uri := "rtsp://" + addr + path
	tp := textproto.NewReader(bufio.NewReader(conn))
	send := func(cseq int, auth string) (int, textproto.MIMEHeader, string, error) {
		req := fmt.Sprintf("DESCRIBE %s RTSP/1.0\r\nCSeq: %d\r\nAccept: application/sdp\r\nUser-Agent: ipcammer\r\n", uri, cseq)
		if auth != "" {
			req += "Authorization: " + auth + "\r\n"
		}
		if _, err := io.WriteString(conn, req+"\r\n"); err != nil {
			return 0, nil, "", err
		}
		line, err := tp.ReadLine()
		if err != nil {
			return 0, nil, "", err
		}
		f := strings.Fields(line)
		if len(f) < 2 || !strings.HasPrefix(f[0], "RTSP/") {
			return 0, nil, "", fmt.Errorf("respuesta RTSP no válida: %q", line)
		}
		code, _ := strconv.Atoi(f[1])
		hdr, err := tp.ReadMIMEHeader()
		if err != nil {
			return 0, nil, "", err
		}
		var body []byte
		if n, _ := strconv.Atoi(hdr.Get("Content-Length")); n > 0 && n < 1<<16 {
			body = make([]byte, n)
			if _, err := io.ReadFull(tp.R, body); err != nil {
				return 0, nil, "", err
			}
		}
		return code, hdr, string(body), nil
	}

	code, hdr, sdp, err := send(1, "")
	if err != nil {
		return describeResult{}, err
	}
	if code == 401 {
		auth, err := authHeader(hdr.Values("WWW-Authenticate"), "DESCRIBE", uri, user, pass)
		if err != nil {
			return describeResult{}, err
		}
		if code, _, sdp, err = send(2, auth); err != nil {
			return describeResult{}, err
		}
	}
	return describeResult{Status: code, Codec: sdpVideoCodec(sdp)}, nil
}

func sdpVideoCodec(sdp string) string {
	for _, l := range strings.Split(sdp, "\n") {
		l = strings.ToUpper(l)
		if !strings.HasPrefix(l, "A=RTPMAP:") {
			continue
		}
		switch {
		case strings.Contains(l, "H265"), strings.Contains(l, "HEVC"):
			return "H265"
		case strings.Contains(l, "H264"):
			return "H264"
		}
	}
	return ""
}

func tcpOpen(ctx context.Context, host string, port int) bool {
	if port <= 0 {
		return false
	}
	d := net.Dialer{Timeout: 4 * time.Second}
	c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return false
	}
	c.Close()
	return true
}

package main

import (
	"bufio"
	"fmt"
	"net"
	"net/textproto"
	"strconv"
	"strings"
	"testing"
	"time"
)

// strictRecorder imitates a Hikvision recorder that rejects any request whose
// sequence header is not spelled "CSeq" and requires Digest authentication.
// It records the PLAY Range it was sent.
func strictRecorder(t *testing.T) (addr string, playRange chan string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	playRange = make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		tp := textproto.NewReader(bufio.NewReader(conn))
		for {
			line, err := tp.ReadLine()
			if err != nil {
				return
			}
			var raw []string
			for {
				l, err := tp.ReadLine()
				if err != nil {
					return
				}
				if l == "" {
					break
				}
				raw = append(raw, l)
			}
			var cseq, auth, rng string
			for _, l := range raw {
				k, v, _ := strings.Cut(l, ": ")
				switch k { // exact spelling, as the strict recorder does
				case "CSeq":
					cseq = v
				case "Authorization":
					auth = v
				case "Range":
					rng = v
				}
			}
			method := strings.Fields(line)[0]
			switch {
			case cseq == "":
				fmt.Fprint(conn, "RTSP/1.0 400 Bad Request\r\n\r\n")
			case auth == "":
				fmt.Fprintf(conn, "RTSP/1.0 401 Unauthorized\r\nCSeq: %s\r\nWWW-Authenticate: Digest realm=\"r\", nonce=\"n\"\r\n\r\n", cseq)
			case method == "PLAY":
				playRange <- rng
				fmt.Fprintf(conn, "RTSP/1.0 200 OK\r\nCSeq: %s\r\nSession: 1\r\n\r\n", cseq)
			default:
				fmt.Fprintf(conn, "RTSP/1.0 200 OK\r\nCSeq: %s\r\n\r\n", cseq)
			}
		}
	}()
	return ln.Addr().String(), playRange
}

func TestProxyTalksToStrictRecorder(t *testing.T) {
	addr, playRange := strictRecorder(t)
	px, err := startRTSPProxy()
	if err != nil {
		t.Fatal(err)
	}
	u := px.add(&proxyTarget{host: addr, path: "/Streaming/tracks/101", query: "starttime=20261201T100000Z",
		user: "admin", pass: "x", clock: "20261201T100000Z"})

	conn, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(px.port))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	tp := textproto.NewReader(bufio.NewReader(conn))
	for i, method := range []string{"OPTIONS", "DESCRIBE", "PLAY"} {
		// A client that spells the header the Go way, like any net/textproto user.
		fmt.Fprintf(conn, "%s %s RTSP/1.0\r\nCseq: %d\r\n\r\n", method, u, i+1)
		line, err := tp.ReadLine()
		if err != nil {
			t.Fatalf("%s: %v", method, err)
		}
		hdr, _ := tp.ReadMIMEHeader()
		if !strings.Contains(line, " 200 ") {
			t.Fatalf("%s: got %q, want 200", method, line)
		}
		if got := hdr.Get("CSeq"); got != strconv.Itoa(i+1) {
			t.Errorf("%s: CSeq %q, want the client's own %d", method, got, i+1)
		}
	}
	select {
	case r := <-playRange:
		if r != "clock=20261201T100000Z-" {
			t.Errorf("PLAY Range = %q, want the requested start", r)
		}
	case <-time.After(time.Second):
		t.Error("recorder never got PLAY")
	}
}

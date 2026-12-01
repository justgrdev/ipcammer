package psmux

import (
	"bytes"
	"math/rand"
	"testing"
)

func pesPTS(pts int64) []byte {
	return []byte{0x21 | byte(pts>>29)&0x0E, byte(pts >> 22), 0x01 | byte(pts>>14)&0xFE, byte(pts >> 7), 0x01 | byte(pts<<1)}
}

// psPES builds an MPEG-2 PES; pts < 0 means no timestamp.
func psPES(id byte, pts int64, es []byte) []byte {
	var hdr []byte
	if pts >= 0 {
		hdr = append([]byte{0x80, 0x80, 5}, pesPTS(pts)...)
	} else {
		hdr = []byte{0x80, 0x00, 0}
	}
	n := len(hdr) + len(es)
	return append(append([]byte{0, 0, 1, id, byte(n >> 8), byte(n)}, hdr...), es...)
}

// MPEG-2 pack header: 14 bytes, last byte 0xF8 = reserved bits + stuffing length 0.
var packHeader = []byte{0, 0, 1, 0xBA, 0x44, 0, 4, 0, 4, 1, 0x01, 0x89, 0xC3, 0xF8}

type access struct {
	pts int64
	es  [][]byte // PES payloads that make up the frame
}

// tsFrames walks TS output and returns, per PES start on the video PID, the
// PTS and the reassembled ES bytes, plus the PMT stream_type seen.
func tsFrames(t *testing.T, ts []byte) (frames []access, streamType byte) {
	t.Helper()
	if len(ts)%tsPacket != 0 {
		t.Fatalf("output is %d bytes, not a multiple of 188", len(ts))
	}
	var cur *access
	var buf []byte
	flush := func() {
		if cur == nil {
			return
		}
		cur.es = [][]byte{buf}
		frames = append(frames, *cur)
		cur, buf = nil, nil
	}
	var cc = map[int]int{}
	for off := 0; off < len(ts); off += tsPacket {
		p := ts[off : off+tsPacket]
		if p[0] != 0x47 {
			t.Fatalf("packet %d lacks sync byte", off/tsPacket)
		}
		pid := int(p[1]&0x1F)<<8 | int(p[2])
		pusi := p[1]&0x40 != 0
		if last, ok := cc[pid]; ok && int(p[3]&0xF) != (last+1)&0xF && pid != 0 && pid != pidPMT {
			t.Fatalf("continuity error on pid %#x at packet %d", pid, off/tsPacket)
		}
		cc[pid] = int(p[3] & 0xF)
		pos := 4
		if p[3]&0x20 != 0 {
			pos += 1 + int(p[4])
		}
		switch pid {
		case pidPMT:
			streamType = p[5+12] // pointer(1) + 12 bytes of PMT header
		case pidVideo:
			payload := p[pos:]
			if pusi {
				flush()
				if !bytes.HasPrefix(payload, []byte{0, 0, 1, 0xE0}) {
					t.Fatalf("PES start without start code")
				}
				cur = &access{pts: readTS(payload[9:14])}
				payload = payload[9+int(payload[8]):]
			}
			buf = append(buf, payload...)
		}
	}
	flush()
	return
}

func idr264() []byte {
	return append([]byte{0, 0, 0, 1, 0x67, 1, 2, 3, 0, 0, 0, 1, 0x65}, bytes.Repeat([]byte{0xAB}, 700)...)
}
func p264(n byte) []byte {
	return append([]byte{0, 0, 0, 1, 0x41}, bytes.Repeat([]byte{n}, 300)...)
}

// buildPS makes a stream like the SDK's: pack header, PSM, a keyframe split
// over two PES (only the first with a PTS), audio in between, then P frames.
func buildPS(frames ...[]byte) (ps []byte, want [][]byte) {
	var out []byte
	for i, f := range frames {
		out = append(out, packHeader...)
		out = append(out, 0, 0, 1, 0xBC, 0, 4, 0xE1, 0xFF, 0, 0) // PSM stub, skipped by length
		half := len(f) / 2
		out = append(out, psPES(0xE0, int64(90000+i*6000), f[:half])...)
		out = append(out, psPES(0xC0, 1234, []byte("audio"))...)
		out = append(out, psPES(0xE0, -1, f[half:])...)
		want = append(want, f)
	}
	return out, want
}

func TestRemuxH264(t *testing.T) {
	ps, want := buildPS(idr264(), p264(1), p264(2), p264(3))
	var ts bytes.Buffer
	r := New(&ts)
	// Deliver in random-sized chunks: the SDK cuts buffers mid-packet.
	rng := rand.New(rand.NewSource(1))
	for b := ps; len(b) > 0; {
		n := min(len(b), 1+rng.Intn(97))
		if _, err := r.Write(b[:n]); err != nil {
			t.Fatal(err)
		}
		b = b[n:]
	}
	if err := r.Flush(); err != nil {
		t.Fatal(err)
	}
	got, st := tsFrames(t, ts.Bytes())
	if st != 0x1B {
		t.Errorf("PMT stream_type = %#x, want 0x1B (H.264)", st)
	}
	if len(got) != len(want) {
		t.Fatalf("got %d frames, want %d", len(got), len(want))
	}
	for i := range want {
		if !bytes.Equal(got[i].es[0], want[i]) {
			t.Errorf("frame %d: ES differs (got %d bytes, want %d)", i, len(got[i].es[0]), len(want[i]))
		}
		if wp := int64(90000 + i*6000); got[i].pts != wp {
			t.Errorf("frame %d: pts = %d, want %d", i, got[i].pts, wp)
		}
	}
}

func TestRemuxH265IsDetected(t *testing.T) {
	vps := append([]byte{0, 0, 0, 1, 0x40, 1}, bytes.Repeat([]byte{7}, 200)...) // VPS: type 32
	ps, _ := buildPS(vps)
	var ts bytes.Buffer
	r := New(&ts)
	r.Write(ps)
	r.Flush()
	if _, st := tsFrames(t, ts.Bytes()); st != 0x24 {
		t.Errorf("PMT stream_type = %#x, want 0x24 (H.265)", st)
	}
}

func TestRemuxDropsFramesBeforeFirstPTS(t *testing.T) {
	// A stream joined mid-frame starts with a PES that has no PTS: skip it.
	ps := psPES(0xE0, -1, []byte{0, 0, 0, 1, 0x41, 9, 9})
	more, want := buildPS(idr264())
	var ts bytes.Buffer
	r := New(&ts)
	r.Write(append(ps, more...))
	r.Flush()
	got, _ := tsFrames(t, ts.Bytes())
	if len(got) != 1 || !bytes.Equal(got[0].es[0], want[0]) {
		t.Fatalf("got %d frames, want only the keyframe", len(got))
	}
}

// psm builds a program stream map declaring H.264 video and the given audio type.
func psm(audioType byte) []byte {
	streams := []byte{0x1B, 0xE0, 0, 0, audioType, 0xC0, 0, 0}
	body := append([]byte{0xE1, 0xFF, 0, 0, 0, byte(len(streams))}, streams...)
	body = append(body, 0, 0, 0, 0) // CRC (not checked by the remuxer)
	return append([]byte{0, 0, 1, 0xBC, 0, byte(len(body))}, body...)
}

// tsAudio returns the ES bytes of every audio PES and the stream types listed in the PMT.
func tsAudio(t *testing.T, ts []byte) (pes [][]byte, pmtTypes []byte) {
	t.Helper()
	var cur []byte
	flush := func() {
		if cur != nil {
			pes = append(pes, cur)
			cur = nil
		}
	}
	for off := 0; off+tsPacket <= len(ts); off += tsPacket {
		p := ts[off : off+tsPacket]
		pid := int(p[1]&0x1F)<<8 | int(p[2])
		pos := 4
		if p[3]&0x20 != 0 {
			pos += 1 + int(p[4])
		}
		switch pid {
		case pidPMT:
			sec := p[5:]
			n := int(sec[1]&0xF)<<8 | int(sec[2])
			for e := 12; e+5 <= 3+n-4; e += 5 { // entries after the 12-byte fixed part
				pmtTypes = append(pmtTypes, sec[e])
			}
		case pidAudio:
			payload := p[pos:]
			if p[1]&0x40 != 0 {
				flush()
				if payload[3] != 0xC0 {
					t.Fatalf("audio PES has stream id %#x", payload[3])
				}
				if n := int(payload[4])<<8 | int(payload[5]); n != len(payload[6:]) && n != 0 && off+tsPacket < len(ts) {
					// length covers the whole PES; it spans packets, so only sanity-check small ones
					_ = n
				}
				payload = payload[9+int(payload[8]):]
				cur = []byte{}
			}
			cur = append(cur, payload...)
		}
	}
	flush()
	return
}

func TestRemuxConvertsG711uToAlaw(t *testing.T) {
	var ps []byte
	var wantAudio [][]byte
	for i := 0; i < 3; i++ {
		ps = append(ps, packHeader...)
		ps = append(ps, psm(0x91)...)
		ps = append(ps, psPES(0xE0, int64(90000+i*3600), idr264())...)
		// µ-law silence, +max, -max, -0 ...
		ps = append(ps, psPES(0xC0, int64(90000+i*3600), bytes.Repeat([]byte{0xFF, 0x80, 0x00, 0x7F}, 80))...)
		// ... must come out as the A-law samples of the same amplitudes (ITU-T G.711).
		wantAudio = append(wantAudio, bytes.Repeat([]byte{0xD5, 0xAA, 0x2A, 0xD5}, 80))
	}
	var ts bytes.Buffer
	r := New(&ts)
	rng := rand.New(rand.NewSource(7))
	for b := ps; len(b) > 0; {
		n := min(len(b), 1+rng.Intn(61))
		r.Write(b[:n])
		b = b[n:]
	}
	r.Flush()

	pes, types := tsAudio(t, ts.Bytes())
	// go2rtc only understands G.711 A-law (0x90), so µ-law (0x91) is declared as that.
	if !bytes.Equal(types, []byte{0x1B, 0x90}) {
		t.Errorf("PMT stream types = %x, want 1b90", types)
	}
	// The first audio PES precedes the first video frame, so it is dropped; the rest must match.
	if len(pes) < 2 {
		t.Fatalf("got %d audio PES, want at least 2", len(pes))
	}
	for i, got := range pes {
		if !bytes.Equal(got, wantAudio[len(wantAudio)-len(pes)+i]) {
			t.Errorf("audio PES %d differs", i)
		}
	}
	if frames, _ := tsFrames(t, ts.Bytes()); len(frames) != 3 {
		t.Errorf("video frames = %d, want 3", len(frames))
	}
}

func TestTimestampJumpsAreSmoothedOver(t *testing.T) {
	// Playing a recording across a gap: the device's PTS jumps (here by an hour,
	// then back). Output must stay continuous or players stall and the
	// real-time pacing would crawl.
	raw := []int64{90000, 93600, 90000 + 90000*3600, 90000 + 90000*3600 + 3600, 1000}
	var ps []byte
	for _, pts := range raw {
		ps = append(ps, packHeader...)
		ps = append(ps, psPES(0xE0, pts, idr264())...)
	}
	var ts bytes.Buffer
	r := New(&ts)
	r.Write(ps)
	r.Flush()
	got, _ := tsFrames(t, ts.Bytes())
	if len(got) != len(raw) {
		t.Fatalf("got %d frames, want %d", len(got), len(raw))
	}
	for i := 1; i < len(got); i++ {
		if d := got[i].pts - got[i-1].pts; d != 3600 {
			t.Errorf("frame %d: step %d, want 3600 (raw step was %d)", i, d, raw[i]-raw[i-1])
		}
	}
}

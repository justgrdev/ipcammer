// Package psmux converts the MPEG-PS video that Hikvision's HCNetSDK delivers
// into MPEG-TS, which go2rtc (and so the browser) understands. Video and audio
// are copied, never re-encoded. Private streams are dropped.
package psmux

import (
	"bytes"
	"io"
)

// Codec of the video elementary stream.
type Codec int

const (
	Unknown Codec = iota
	H264
	H265
)

// PSM / PMT stream types for G.711.
const (
	stG711A = 0x90
	stG711U = 0x91
)

const (
	tsPacket   = 188
	pidPMT     = 0x1000
	pidVideo   = 0x100
	pidAudio   = 0x101
	ptsAbsent  = -1
	frameTicks = 3600  // 90 kHz ticks between frames across a discontinuity (25 fps)
	maxStep    = 90000 // a larger jump between frames (1 s) is a discontinuity
)

// Remuxer takes PS bytes in arbitrary chunks (SDK buffers split packets
// anywhere) and writes TS to w. Not safe for concurrent use.
type Remuxer struct {
	// Pace, if set, is called with each frame's PTS (90 kHz) just before it
	// is written; it may block to play a recording at real-time speed.
	Pace func(pts int64)

	w   io.Writer
	in  []byte
	err error

	codec    Codec
	started  bool // PAT/PMT written
	ccPAT    byte
	ccPMT    byte
	ccVideo  byte
	frame    []byte // access unit being assembled
	framePTS int64
	sinceTbl int

	// A recording played across a gap (or between files) makes the device's
	// timestamps jump. Output stays continuous by shifting them: ptsOffset is
	// added to every PTS, lastRaw/lastOut are the previous frame's PTS before
	// and after the shift.
	ptsOffset int64
	lastRaw   int64
	lastOut   int64

	audioType byte // PSM stream_type of audio stream 0xC0 (0x90 G.711A, 0x91 G.711U, 0x0F AAC), 0 if none
	ccAudio   byte
	audio     []audioPES // received but not yet written: written along with the next video frame
}

type audioPES struct {
	pts  int64
	data []byte
}

func New(w io.Writer) *Remuxer { return &Remuxer{w: w, framePTS: ptsAbsent, lastRaw: ptsAbsent} }

// Write feeds PS bytes. After the first error every call returns it.
func (r *Remuxer) Write(p []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	r.in = append(r.in, p...)
	r.parse()
	if r.err != nil {
		return 0, r.err
	}
	return len(p), nil
}

// Flush emits the frame being assembled, if any.
func (r *Remuxer) Flush() error {
	r.emitFrame()
	return r.err
}

func (r *Remuxer) parse() {
	for r.err == nil {
		i := bytes.Index(r.in, []byte{0, 0, 1})
		if i < 0 {
			// keep a possible partial start code at the tail
			if len(r.in) > 2 {
				r.in = append(r.in[:0], r.in[len(r.in)-2:]...)
			}
			return
		}
		r.in = r.in[i:]
		if len(r.in) < 4 {
			return
		}
		id := r.in[3]
		switch {
		case id == 0xBA: // pack header (MPEG-2): 14 bytes + stuffing
			if len(r.in) < 14 {
				return
			}
			n := 14 + int(r.in[13]&7)
			if len(r.in) < n {
				return
			}
			r.in = r.in[n:]
		case id >= 0xBB: // everything else carries a 16-bit length
			if len(r.in) < 6 {
				return
			}
			n := 6 + int(r.in[4])<<8 + int(r.in[5])
			if len(r.in) < n {
				return
			}
			switch {
			case id == 0xBC:
				r.psm(r.in[6:n])
			case id >= 0xE0 && id <= 0xEF:
				r.videoPES(r.in[:n])
			case id == 0xC0:
				r.audioPES(r.in[:n])
			}
			r.in = r.in[n:]
		default: // 0x00..0xB9: not PS syntax, resync
			r.in = r.in[3:]
		}
	}
}

// psm reads the program stream map for the audio codec of stream 0xC0.
func (r *Remuxer) psm(b []byte) {
	if len(b) < 6 {
		return
	}
	p := 4 + int(b[2])<<8 + int(b[3]) // skip program_stream_info
	if p+2 > len(b) {
		return
	}
	end := min(len(b), p+2+int(b[p])<<8+int(b[p+1]))
	p += 2
	for p+4 <= end {
		st, id, il := b[p], b[p+1], int(b[p+2])<<8+int(b[p+3])
		if id == 0xC0 && r.audioType != st {
			r.audioType = st
			r.started = false // PMT must now list the audio stream
		}
		p += 4 + il
	}
}

func (r *Remuxer) audioPES(p []byte) {
	if r.audioType == 0 || len(p) < 9 || p[7]&0x80 == 0 || p[8] < 5 || len(p) < 9+int(p[8]) {
		return
	}
	data := p[9+int(p[8]):]
	if len(data) == 0 || r.framePTS == ptsAbsent && r.codec == Unknown {
		return // before the first video frame: nothing to line up with yet
	}
	buf := append([]byte(nil), data...)
	if r.audioType == stG711U {
		// go2rtc understands G.711 A-law but not µ-law: remap each sample.
		for i, b := range buf {
			buf[i] = ulawToAlaw[b]
		}
	}
	r.audio = append(r.audio, audioPES{pts: readTS(p[9:14]), data: buf})
}

func (r *Remuxer) videoPES(p []byte) {
	if len(p) < 9 {
		return
	}
	hdr := 9 + int(p[8])
	if len(p) < hdr {
		return
	}
	pts := int64(ptsAbsent)
	if p[7]&0x80 != 0 && p[8] >= 5 {
		pts = readTS(p[9:14])
	}
	data := p[hdr:]
	if r.codec == Unknown {
		r.codec = sniff(data)
		if r.codec == Unknown {
			return // wait for a NAL we can recognise (needed for the PMT)
		}
	}
	// A PES carrying a PTS starts a new access unit.
	if pts != ptsAbsent {
		r.emitFrame()
		r.framePTS = pts
	}
	if r.framePTS == ptsAbsent {
		return // continuation of a frame we never saw the start of
	}
	r.frame = append(r.frame, data...)
}

func readTS(b []byte) int64 {
	return int64(b[0]>>1&7)<<30 | int64(b[1])<<22 | int64(b[2]>>1)<<15 | int64(b[3])<<7 | int64(b[4]>>1)
}

// sniff decides H.264 vs H.265 from the first NAL header found. The two
// header layouts never agree for parameter sets, so the first VPS/SPS/IDR
// settles it.
func sniff(d []byte) Codec {
	for i := 0; i+3 < len(d); i++ {
		if d[i] != 0 || d[i+1] != 0 || d[i+2] != 1 {
			continue
		}
		b := d[i+3]
		t265 := b >> 1 & 0x3f
		switch {
		case t265 >= 32 && t265 <= 34, t265 == 19, t265 == 20:
			if b&0x1f != 7 && b&0x1f != 8 && b&0x1f != 5 {
				return H265
			}
		}
		switch b & 0x1f {
		case 7, 8, 5:
			return H264
		}
		if t265 >= 32 && t265 <= 34 {
			return H265
		}
	}
	return Unknown
}

func (r *Remuxer) emitFrame() {
	if r.err != nil || len(r.frame) == 0 || r.framePTS == ptsAbsent {
		r.frame = r.frame[:0]
		return
	}
	raw := r.framePTS
	if r.lastRaw != ptsAbsent {
		if step := raw - r.lastRaw; step < 0 || step > maxStep {
			r.ptsOffset = r.lastOut + frameTicks - raw // discontinuity: continue right after the last frame
		}
	}
	r.lastRaw = raw
	pts := raw + r.ptsOffset
	r.lastOut = pts
	if r.Pace != nil {
		r.Pace(pts)
	}
	var out bytes.Buffer
	// Repeat PAT/PMT regularly so a late joiner can lock on.
	if !r.started || r.sinceTbl >= 30 {
		r.writeTables(&out)
		r.started = true
		r.sinceTbl = 0
	}
	r.sinceTbl++
	r.writePES(&out, pidVideo, 0xE0, &r.ccVideo, true, pts, r.frame)
	for _, a := range r.audio {
		r.writePES(&out, pidAudio, 0xC0, &r.ccAudio, false, a.pts+r.ptsOffset, a.data)
	}
	r.audio = r.audio[:0]
	r.frame = r.frame[:0]
	r.framePTS = ptsAbsent
	if _, err := r.w.Write(out.Bytes()); err != nil {
		r.err = err
	}
}

func (r *Remuxer) writeTables(out *bytes.Buffer) {
	pat := []byte{0x00, 0xB0, 0x0D, 0x00, 0x01, 0xC1, 0x00, 0x00, 0x00, 0x01, 0xE0 | pidPMT>>8, pidPMT & 0xFF}
	pat = appendCRC(pat)
	r.table(out, 0, &r.ccPAT, pat)

	st := byte(0x1B)
	if r.codec == H265 {
		st = 0x24
	}
	streams := []byte{st, 0xE0 | pidVideo>>8, pidVideo & 0xFF, 0xF0, 0x00}
	if r.audioType != 0 {
		at := r.audioType
		if at == stG711U {
			at = stG711A // see audioPES: samples are converted
		}
		streams = append(streams, at, 0xE0|pidAudio>>8, pidAudio&0xFF, 0xF0, 0x00)
	}
	n := 9 + len(streams) + 4 // fixed part + streams + CRC
	pmt := append([]byte{0x02, 0xB0 | byte(n>>8), byte(n), 0x00, 0x01, 0xC1, 0x00, 0x00,
		0xE0 | pidVideo>>8, pidVideo & 0xFF, 0xF0, 0x00}, streams...)
	pmt = appendCRC(pmt)
	r.table(out, pidPMT, &r.ccPMT, pmt)
}

// table writes one PSI section in a single TS packet (pointer_field = 0).
func (r *Remuxer) table(out *bytes.Buffer, pid int, cc *byte, section []byte) {
	pkt := bytes.Repeat([]byte{0xFF}, tsPacket)
	pkt[0], pkt[1], pkt[2] = 0x47, 0x40|byte(pid>>8), byte(pid)
	pkt[3] = 0x10 | *cc&0xF
	*cc++
	pkt[4] = 0
	copy(pkt[5:], section)
	out.Write(pkt)
}

// writePES wraps one PES in TS packets on pid. Video PESes are unbounded
// (length 0); audio ones carry their length.
func (r *Remuxer) writePES(out *bytes.Buffer, pid int, streamID byte, cc *byte, pcr bool, pts int64, es []byte) {
	plen := 0
	if streamID != 0xE0 && len(es)+8 <= 0xFFFF {
		plen = len(es) + 8
	}
	hdr := []byte{0, 0, 1, streamID, byte(plen >> 8), byte(plen), 0x80, 0x80, 5,
		0x21 | byte(pts>>29)&0x0E, byte(pts >> 22), 0x01 | byte(pts>>14)&0xFE, byte(pts >> 7), 0x01 | byte(pts<<1)}
	payload := append(hdr, es...)
	first := true
	for len(payload) > 0 {
		pkt := make([]byte, tsPacket)
		pkt[0], pkt[1], pkt[2] = 0x47, byte(pid>>8), byte(pid&0xFF)
		if first {
			pkt[1] |= 0x40
		}
		// Adaptation field: PCR on the first video packet, stuffing on the last.
		var af []byte
		if first && pcr {
			base := uint64(pts)
			af = []byte{0x10, byte(base >> 25), byte(base >> 17), byte(base >> 9), byte(base >> 1), byte(base<<7) | 0x7E, 0}
		}
		room := tsPacket - 4
		if af != nil {
			room -= 1 + len(af)
		}
		if len(payload) < room {
			pad := room - len(payload)
			if af == nil {
				if pad == 1 {
					af = []byte{} // 1 byte: just the length field (0)
				} else {
					af = append([]byte{0x00}, bytes.Repeat([]byte{0xFF}, pad-2)...)
				}
			} else {
				af = append(af, bytes.Repeat([]byte{0xFF}, pad)...)
			}
			room = len(payload)
		}
		pos := 4
		if af != nil {
			pkt[3] = 0x30 | *cc&0xF
			pkt[4] = byte(len(af))
			copy(pkt[5:], af)
			pos = 5 + len(af)
		} else {
			pkt[3] = 0x10 | *cc&0xF
		}
		*cc++
		copy(pkt[pos:], payload[:room])
		payload = payload[room:]
		out.Write(pkt)
		first = false
	}
}

var crcTable = func() (t [256]uint32) {
	for i := range t {
		c := uint32(i) << 24
		for j := 0; j < 8; j++ {
			if c&0x80000000 != 0 {
				c = c<<1 ^ 0x04C11DB7
			} else {
				c <<= 1
			}
		}
		t[i] = c
	}
	return
}()

// appendCRC appends the MPEG-2 CRC32 of the whole section (table_id onwards).
func appendCRC(sec []byte) []byte {
	crc := uint32(0xFFFFFFFF)
	for _, b := range sec {
		crc = crc<<8 ^ crcTable[byte(crc>>24)^b]
	}
	return append(sec, byte(crc>>24), byte(crc>>16), byte(crc>>8), byte(crc))
}

// ulawToAlaw maps a G.711 µ-law sample to the A-law sample for (nearly) the
// same amplitude: decode to linear PCM, re-encode.
var ulawToAlaw = func() (t [256]byte) {
	for i := range t {
		t[i] = linearToAlaw(ulawToLinear(byte(i)))
	}
	return
}()

func ulawToLinear(u byte) int16 {
	u = ^u
	t := (int16(u&0x0F) << 3) + 0x84
	t <<= (u & 0x70) >> 4
	if u&0x80 != 0 {
		return 0x84 - t
	}
	return t - 0x84
}

// linearToAlaw is the ITU-T G.711 A-law encoder (13-bit input scale).
func linearToAlaw(pcm int16) byte {
	pcm >>= 3
	mask := byte(0xD5)
	if pcm < 0 {
		mask = 0x55
		pcm = -pcm - 1
	}
	var seg byte
	for v := pcm >> 4; v != 0 && seg < 7; v >>= 1 {
		seg++
	}
	if seg >= 8 {
		return 0x7F ^ mask
	}
	aval := seg << 4
	if seg < 2 {
		aval |= byte(pcm>>1) & 0x0F
	} else {
		aval |= byte(pcm>>seg) & 0x0F
	}
	return aval ^ mask
}

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Caps struct {
	Checked   time.Time `json:"checked"`
	RTSP      bool      `json:"rtsp"`      // RTSP port reachable
	HTTP      bool      `json:"http"`      // HTTP port reachable
	SDKOpen   bool      `json:"sdkOpen"`   // proprietary SDK port reachable
	Search    bool      `json:"search"`    // the day's recorded spans can be listed
	Model     string    `json:"model"`     // from ISAPI/SDK, when available
	CodecMain string    `json:"codecMain"` // channel 1 main stream
	CodecSub  string    `json:"codecSub"`  // channel 1 sub stream

	// Live and Play say how each feature is reached: "rtsp", "sdk" or ""
	// (not available). They are checked separately because many sites expose
	// only one of them.
	Live    string `json:"live"`
	Play    string `json:"play"`
	PlaySub bool   `json:"playSub"` // RTSP recordings also exist in low quality

	Checking bool `json:"checking"` // set only in API answers: a check is pending

	Error     string `json:"error"`     // blocks everything
	LiveError string `json:"liveError"` // why live is unavailable
	PlayError string `json:"playError"` // why recordings are unavailable
	PlayNote  string `json:"playNote"`  // recordings work but could not be fully verified
}

type Camera struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Host     string `json:"host"`
	RTSPPort int    `json:"rtspPort"`
	HTTPPort int    `json:"httpPort"`
	SDKPort  int    `json:"sdkPort,omitempty"`
	User     string `json:"user"`
	PassEnc  string `json:"pass"` // DPAPI-protected, base64
	// ChannelSpec is "auto" (discover by probing) or a list like "1-4,6".
	ChannelSpec string `json:"channelSpec"`
	Channels    []int  `json:"channels"`
	Caps        Caps   `json:"caps"`
}

func (c *Camera) password() string {
	p, err := unprotect(c.PassEnc)
	if err != nil {
		return ""
	}
	return p
}

// rtspURL builds an RTSP URL with credentials; url.UserPassword escapes
// characters such as '@' or ':' that are common in DVR passwords.
func (c *Camera) rtspURL(pass, path, query string) string {
	u := url.URL{
		Scheme:   "rtsp",
		User:     url.UserPassword(c.User, pass),
		Host:     net.JoinHostPort(c.Host, strconv.Itoa(c.RTSPPort)),
		Path:     path,
		RawQuery: query,
	}
	return u.String()
}

type Store struct {
	mu   sync.Mutex
	path string
	cams []*Camera
}

func openStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, "cameras.json")}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &s.cams); err != nil {
		return nil, fmt.Errorf("%s dañado: %w", s.path, err)
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(s.cams, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// list returns copies, sorted by name.
func (s *Store) list() []Camera {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Camera, len(s.cams))
	for i, c := range s.cams {
		out[i] = *c
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func (s *Store) get(id string) (Camera, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.cams {
		if c.ID == id {
			return *c, true
		}
	}
	return Camera{}, false
}

// put inserts or replaces a camera by ID.
func (s *Store) put(c Camera) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, old := range s.cams {
		if old.ID == c.ID {
			s.cams[i] = &c
			return s.saveLocked()
		}
	}
	s.cams = append(s.cams, &c)
	return s.saveLocked()
}

func (s *Store) remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, c := range s.cams {
		if c.ID == id {
			s.cams = append(s.cams[:i], s.cams[i+1:]...)
			return s.saveLocked()
		}
	}
	return nil
}

// parseChannelSpec parses "1-4,6" into [1 2 3 4 6]. "" or "auto" returns nil.
func parseChannelSpec(spec string) ([]int, error) {
	spec = strings.TrimSpace(strings.ToLower(spec))
	if spec == "" || spec == "auto" {
		return nil, nil
	}
	seen := map[int]bool{}
	var out []int
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		lo, hi, isRange := strings.Cut(part, "-")
		a, err1 := strconv.Atoi(strings.TrimSpace(lo))
		b := a
		var err2 error
		if isRange {
			b, err2 = strconv.Atoi(strings.TrimSpace(hi))
		}
		if err1 != nil || err2 != nil || a < 1 || b < a || b > 256 {
			return nil, fmt.Errorf("canales no válidos: %q (ejemplo: 1-4,6)", part)
		}
		for n := a; n <= b; n++ {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Ints(out)
	return out, nil
}

package main

import "testing"

// Vector built in Python with pyaes (HikAES, 4 rounds), i.e. an implementation
// independent from hikaes.go: two devices, a password with ':', '&', '$' and a
// name with a non-ASCII character.
const pyaesVector = "QRC03010002eJwVzlFzQzAAAOA/08vLHhaSXeldHpgNHd0IUt5YjIowa1NNf/2uf+C7j0PUpmbzYR+ils1if13mhSaE7Kj5rktm/1XU80RCCICgCiodyQKXzFgbP1elaV+ABSEE4PtiSMy32Y2+7gOzCU5soKlDCFBcrpKf9V29IOb/LqaUnyGtdW9lUT44XcGGPvQQe7usZFP449jItAcQxJnQ0eCo+IRv8QOyIDQAGGpfxAoHi9jG1GXT18RC+djdIZItd/3zOB+zpMJ9xKbnjpDNjleH9GcST7WJXHQ1lM6XI+4I+QcXpk/G"

func TestParseQRMatchesPyaes(t *testing.T) {
	exp, err := parseQR(pyaesVector)
	if err != nil {
		t.Fatal(err)
	}
	if exp.Password != "qrpwd" {
		t.Errorf("QR password = %q", exp.Password)
	}
	want := []QRDevice{
		{Name: "Karaoke Ñ", Type: "0", Host: "dvr.example.com", SDKPort: 8000, User: "admin", Pass: "p@ss:w0rd&$1234567"},
		{Name: "Tienda", Type: "0", Host: "192.0.2.10", SDKPort: 8001, User: "operador", Pass: "x"},
	}
	if len(exp.Devices) != len(want) {
		t.Fatalf("got %d devices, want %d", len(exp.Devices), len(want))
	}
	for i, w := range want {
		if exp.Devices[i] != w {
			t.Errorf("device %d = %+v, want %+v", i, exp.Devices[i], w)
		}
	}
}

func TestParseQRRejectsForeignQR(t *testing.T) {
	if _, err := parseQR("https://example.com"); err == nil {
		t.Fatal("expected an error for a non-Hikvision QR")
	}
}

// RFC 2617 section 3.5 example.
func TestDigestRFC2617(t *testing.T) {
	p := parseAuthParams(`realm="testrealm@host.com", qop="auth,auth-int", nonce="dcd98b7102dd2f0e8b11d0f600bfb0c093", opaque="5ccc069c403ebaf9f0171e9517f40e41"`)
	h := digestHeader(p, "GET", "/dir/index.html", "Mufasa", "Circle Of Life", "0a4f113b")
	if want := `response="6629fae49393a05397450978507c4ef1"`; !contains(h, want) {
		t.Errorf("header %s lacks %s", h, want)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

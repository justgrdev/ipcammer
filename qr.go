package main

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

const qrHeader = "QRC03010002"

type QRDevice struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Host    string `json:"host"`
	SDKPort int    `json:"sdkPort"`
	User    string `json:"user"`
	Pass    string `json:"pass"`
}

type QRExport struct {
	Password string     `json:"password"`
	Created  string     `json:"created"`
	Devices  []QRDevice `json:"devices"`
	Warnings []string   `json:"warnings,omitempty"`
}

// parseQR decodes the text of a Hik-Connect / iVMS / Safire device export QR:
// header + base64(zlib("encPassword:dev$dev$...:encTimestamp")), where each
// device is "b64Name&type&b64Host&port&&encUser&encPass".
func parseQR(data string) (*QRExport, error) {
	data = strings.TrimPrefix(strings.TrimSpace(data), qrHeader)
	raw, err := b64decode(data)
	if err != nil {
		return nil, fmt.Errorf("el QR no es base64 válido: %w", err)
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("el QR no tiene el formato de exportación de Hikvision: %w", err)
	}
	plain, err := io.ReadAll(io.LimitReader(zr, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("no se pudo descomprimir el QR: %w", err)
	}
	parts := strings.Split(string(plain), ":")
	if len(parts) < 2 {
		return nil, errors.New("el QR no contiene dispositivos")
	}

	exp := &QRExport{}
	exp.Password, _ = hikDecryptB64(parts[0])
	if len(parts) >= 3 {
		if ts, err := hikDecryptB64(parts[2]); err == nil {
			if sec, err := strconv.ParseInt(strings.TrimSpace(ts), 10, 64); err == nil {
				exp.Created = time.Unix(sec, 0).Format("2006-01-02 15:04")
			}
		}
	}

	for i, dev := range strings.Split(parts[1], "$") {
		if dev == "" {
			continue
		}
		f := strings.Split(dev, "&")
		if len(f) != 7 {
			exp.Warnings = append(exp.Warnings, fmt.Sprintf("dispositivo %d: %d campos (se esperaban 7)", i+1, len(f)))
			continue
		}
		name, _ := b64decode(f[0])
		host, _ := b64decode(f[2])
		port, _ := strconv.Atoi(f[3])
		user, err1 := hikDecryptB64(f[5])
		pass, err2 := hikDecryptB64(f[6])
		if err1 != nil || err2 != nil {
			exp.Warnings = append(exp.Warnings, fmt.Sprintf("dispositivo %d: credenciales ilegibles", i+1))
			continue
		}
		exp.Devices = append(exp.Devices, QRDevice{
			Name: string(name), Type: f[1], Host: string(host), SDKPort: port, User: user, Pass: pass,
		})
	}
	if len(exp.Devices) == 0 {
		return nil, errors.New("el QR no contiene dispositivos legibles")
	}
	return exp, nil
}

// readQRImage finds a QR code in an image (PNG, JPEG, GIF, BMP, WebP).
func readQRImage(r io.Reader) (string, error) {
	img, _, err := image.Decode(r)
	if err != nil {
		return "", fmt.Errorf("imagen no válida: %w", err)
	}
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", err
	}
	hints := map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER: true}
	res, err := qrcode.NewQRCodeReader().Decode(bmp, hints)
	if err != nil {
		return "", errors.New("no se encontró ningún QR en la imagen")
	}
	return res.GetText(), nil
}

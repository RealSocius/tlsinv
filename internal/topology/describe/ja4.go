// Package describe turns raw values from the sensors into readable ones: JA4
// fingerprints and process names.
package describe

import (
	"strconv"
	"strings"

	"github.com/RealSocius/tlsinv/internal/topology/model"
)

var protocolNames = map[byte]string{'t': "TCP", 'q': "QUIC", 'd': "DTLS"}

var tlsVersions = map[string]string{
	"13": "1.3",
	"12": "1.2",
	"11": "1.1",
	"10": "1.0",
	"s3": "SSL 3",
	"d1": "DTLS 1.0",
	"d2": "DTLS 1.2",
	"d3": "DTLS 1.3",
}

var alpnNames = map[string]string{"00": "none", "h2": "HTTP/2", "h1": "HTTP/1.1", "h3": "HTTP/3"}

// ParseJA4 decodes JA4_a into a fingerprint; a malformed value decodes to zero fields.
func ParseJA4(ja4 string) model.Fingerprint {
	parts := strings.Split(ja4, "_")
	ja4a := parts[0]
	if len(ja4a) != 10 {
		return model.Fingerprint{}
	}

	fingerprint := model.Fingerprint{Protocol: protocolNames[ja4a[0]], TLS: tlsVersions[ja4a[1:3]], SNI: ja4a[3] == 'd'}
	fingerprint.Ciphers, _ = strconv.Atoi(ja4a[4:6])
	fingerprint.Extensions, _ = strconv.Atoi(ja4a[6:8])
	fingerprint.ALPN = alpnNames[ja4a[8:10]]
	if fingerprint.ALPN == "" {
		fingerprint.ALPN = ja4a[8:10]
	}
	if len(parts) > 1 {
		fingerprint.CipherHash = parts[1]
	}

	return fingerprint
}

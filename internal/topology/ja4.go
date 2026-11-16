package topology

import (
	"strconv"
	"strings"
)

// Fingerprint is the readable part of a JA4: JA4_a spells out the
// ClientHello, while JA4_b (cipher suites) and JA4_c (extensions and signature
// algorithms) are hashes. Equal JA4_b usually means the same TLS library.
type Fingerprint struct {
	Protocol   string `json:"protocol"`
	TLS        string `json:"tls"`
	SNI        bool   `json:"sni"`
	Ciphers    int    `json:"ciphers"`
	Extensions int    `json:"extensions"`
	ALPN       string `json:"alpn"`
	CipherHash string `json:"cipher_hash"`
}

var tlsVersions = map[string]string{"13": "1.3", "12": "1.2", "11": "1.1", "10": "1.0", "s3": "SSL 3", "d1": "DTLS 1.0", "d2": "DTLS 1.2", "d3": "DTLS 1.3"}

var alpnNames = map[string]string{"00": "none", "h2": "HTTP/2", "h1": "HTTP/1.1", "h3": "HTTP/3"}

// ParseJA4 decodes JA4_a, e.g. t13d3112h2: TCP, TLS 1.3, SNI sent, 31 cipher
// suites, 12 extensions, ALPN h2. A malformed value decodes to zero fields.
func ParseJA4(ja4 string) Fingerprint {
	parts := strings.Split(ja4, "_")
	a := parts[0]
	if len(a) != 10 {
		return Fingerprint{}
	}
	f := Fingerprint{Protocol: map[byte]string{'t': "TCP", 'q': "QUIC", 'd': "DTLS"}[a[0]], TLS: tlsVersions[a[1:3]], SNI: a[3] == 'd'}
	f.Ciphers, _ = strconv.Atoi(a[4:6])
	f.Extensions, _ = strconv.Atoi(a[6:8])
	f.ALPN = alpnNames[a[8:10]]
	if f.ALPN == "" {
		f.ALPN = a[8:10]
	}
	if len(parts) > 1 {
		f.CipherHash = parts[1]
	}
	return f
}

func (f Fingerprint) String() string {
	if f.TLS == "" {
		return "unparsed"
	}
	return "TLS " + f.TLS + " · " + strconv.Itoa(f.Ciphers) + " ciphers · " + strconv.Itoa(f.Extensions) + " ext · ALPN " + f.ALPN
}

// processHints explain process names that do not say what they are. The
// oracle reports the kernel's comm, which for apt's transports is just the
// method name.
var processHints = map[string]string{
	"https": "apt https transport",
	"http":  "apt http transport",
}

// DescribeProcess returns a process name with its hint, if it has one.
func DescribeProcess(comm string) string {
	if hint, ok := processHints[comm]; ok {
		return comm + " (" + hint + ")"
	}
	return comm
}

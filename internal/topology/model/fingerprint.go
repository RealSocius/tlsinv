package model

import "strconv"

// Fingerprint is the readable part of a JA4.
//
// Parts:
//   - JA4_a: spells out the ClientHello, decoded into the fields.
//   - JA4_b: hash of the cipher suites; equal JA4_b usually means the same TLS library.
//   - JA4_c: hash of extensions and signature algorithms, not kept.
//
// CipherHash is JA4_b.
type Fingerprint struct {
	Protocol   string `json:"protocol"`
	TLS        string `json:"tls"`
	SNI        bool   `json:"sni"`
	Ciphers    int    `json:"ciphers"`
	Extensions int    `json:"extensions"`
	ALPN       string `json:"alpn"`
	CipherHash string `json:"cipher_hash"`
}

// String reads like "TLS 1.3 · 31 ciphers · 12 ext · ALPN HTTP/2".
func (fingerprint Fingerprint) String() string {
	if fingerprint.TLS == "" {
		return "unparsed"
	}

	return "TLS " + fingerprint.TLS + " · " + strconv.Itoa(fingerprint.Ciphers) + " ciphers · " + strconv.Itoa(fingerprint.Extensions) + " ext · ALPN " + fingerprint.ALPN
}

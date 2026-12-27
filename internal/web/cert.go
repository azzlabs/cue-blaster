package web

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Certificato autogenerato dell'interfaccia web (vedi
// specs/09-network.md#server-and-security): ECDSA P-256, 10 anni, con i nomi
// localhost, il nome del computer e gli indirizzi locali.

const (
	certFile     = "web-cert.pem"
	keyFile      = "web-key.pem"
	certValidity = 10 * 365 * 24 * time.Hour
)

// loadOrCreateCert legge il certificato in dir; lo (ri)genera se manca, se
// scade entro 30 giorni o se un indirizzo locale non è tra i suoi nomi.
func loadOrCreateCert(dir string, ips []string) (tls.Certificate, error) {
	certPath, keyPath := filepath.Join(dir, certFile), filepath.Join(dir, keyFile)
	if c, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil {
		if leaf, err := x509.ParseCertificate(c.Certificate[0]); err == nil && certCovers(leaf, ips) &&
			time.Until(leaf.NotAfter) > 30*24*time.Hour {
			c.Leaf = leaf
			return c, nil
		}
	}
	certPEM, keyPEM, err := generateCert(ips)
	if err != nil {
		return tls.Certificate{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return tls.Certificate{}, err
	}
	c, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return tls.Certificate{}, err
	}
	c.Leaf, _ = x509.ParseCertificate(c.Certificate[0])
	return c, nil
}

// certCovers dice se il certificato ha tra i suoi nomi tutti gli indirizzi.
func certCovers(leaf *x509.Certificate, ips []string) bool {
	for _, ip := range ips {
		if !slices.ContainsFunc(leaf.IPAddresses, func(a net.IP) bool { return a.String() == ip }) {
			return false
		}
	}
	return true
}

func generateCert(ips []string) (certPEM, keyPEM []byte, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, nil, err
	}
	names := []string{"localhost"}
	if h, err := os.Hostname(); err == nil && h != "" {
		h = strings.TrimSuffix(h, ".")
		names = append(names, h)
		if !strings.HasSuffix(h, ".local") {
			names = append(names, h+".local")
		}
	}
	addrs := []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
	for _, ip := range ips {
		if a := net.ParseIP(ip); a != nil {
			addrs = append(addrs, a)
		}
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "Cue Blaster", Organization: []string{"Cue Blaster"}},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(certValidity),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              names,
		IPAddresses:           addrs,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	kder, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder}), nil
}

// Fingerprint è l'impronta SHA-256 di un certificato (AB:CD:…).
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}

// LocalAddresses restituisce gli indirizzi IPv4 locali (non di loopback).
func LocalAddresses() []string {
	var out []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
			out = append(out, n.IP.String())
		}
	}
	return out
}

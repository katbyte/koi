package httpc

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Certificate is how a client checks the certificate a server shows. At most one field is set; the zero value is the system's authorities alone.
type Certificate struct {
	// Fingerprint is the SHA-256 fingerprint of the server's own certificate, as its dashboard shows it: only a server showing that certificate is
	// spoken to, whatever name is on it. It fits the certificate a server makes itself when it is installed, as Proxmox's do.
	Fingerprint string
	// CAFile is a PEM file of authorities to trust beside the system's own, for a server given a certificate with its own name on it.
	CAFile string
	// SkipCheck takes whatever certificate the server shows, so nothing says it is the server that answers.
	SkipCheck bool
}

// TLS is the TLS setting that checks a server's certificate as c says, for Options.TLS. A fingerprint that does not read, a file that holds no
// certificate, and more than one way set are each an error.
func (c Certificate) TLS() (*tls.Config, error) {
	ways := 0
	for _, set := range []bool{c.Fingerprint != "", c.CAFile != "", c.SkipCheck} {
		if set {
			ways++
		}
	}
	if ways > 1 {
		return nil, errors.New("a fingerprint, a file of authorities and not checking the certificate are three ways of doing one thing: give one of them")
	}

	config := &tls.Config{MinVersion: tls.VersionTLS12}

	switch {
	case c.Fingerprint != "":
		want, err := ParseFingerprint(c.Fingerprint)
		if err != nil {
			return nil, err
		}

		// the name and the authority are not what is checked: the certificate itself is, in VerifyConnection, which is called all the same
		config.InsecureSkipVerify = true //nolint:gosec // G402: the certificate is held to its fingerprint in VerifyConnection
		config.VerifyConnection = func(cs tls.ConnectionState) error { return matches(cs, want) }
	case c.CAFile != "":
		pool, err := x509.SystemCertPool()
		if err != nil {
			pool = x509.NewCertPool()
		}

		text, err := os.ReadFile(c.CAFile)
		if err != nil {
			return nil, fmt.Errorf("reading the authorities to trust: %w", err)
		}
		if !pool.AppendCertsFromPEM(text) {
			return nil, fmt.Errorf("%s holds no certificate", c.CAFile)
		}
		config.RootCAs = pool
	case c.SkipCheck:
		config.InsecureSkipVerify = true //nolint:gosec // G402: asked for, and the caller's to say so where it starts
	}

	return config, nil
}

// matches says whether the certificate a server showed is the one with the fingerprint wanted.
func matches(cs tls.ConnectionState, want []byte) error {
	if len(cs.PeerCertificates) == 0 {
		return errors.New("the server showed no certificate")
	}

	got := sha256.Sum256(cs.PeerCertificates[0].Raw)
	if !bytes.Equal(got[:], want) {
		return fmt.Errorf("the server's certificate has the fingerprint %s and not %s: it is another server, or its certificate was made again", Fingerprint(got[:]), Fingerprint(want))
	}

	return nil
}

// ParseFingerprint reads a SHA-256 fingerprint as a server shows it, pairs of hex digits with colons between, or as the 64 digits alone.
func ParseFingerprint(text string) ([]byte, error) {
	digits := strings.NewReplacer(":", "", " ", "").Replace(strings.TrimSpace(text))

	b, err := hex.DecodeString(digits)
	if err != nil || len(b) != sha256.Size {
		return nil, fmt.Errorf("a fingerprint is 32 pairs of hex digits, AB:CD:... as the server's dashboard shows it, and not %q", text)
	}

	return b, nil
}

// Fingerprint is a fingerprint written as a server shows it: pairs of capital hex digits with colons between.
func Fingerprint(b []byte) string {
	pairs := make([]string, len(b))
	for i, v := range b {
		pairs[i] = fmt.Sprintf("%02X", v)
	}

	return strings.Join(pairs, ":")
}

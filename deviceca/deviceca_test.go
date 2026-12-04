package deviceca

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"testing"
)

func parsePEMCert(t *testing.T, b []byte) *x509.Certificate {
	t.Helper()
	block, _ := pem.Decode(b)
	if block == nil || block.Type != "CERTIFICATE" {
		t.Fatal("invalid PEM certificate block")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

func loadCert(t *testing.T, path string) *x509.Certificate {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return parsePEMCert(t, b)
}

func TestVerify(t *testing.T) {
	for _, tc := range []struct {
		name string
		path string
		alg  x509.SignatureAlgorithm
	}{
		// Test certificates are copied from MicroMDM's pkg/crypto/testdata.

		// Extracted from /Library/Keychains/apsd.keychain.
		// Added to MicroMDM in https://github.com/micromdm/micromdm/pull/855
		{"sha1", "testdata/appleca_signed.pem", x509.SHA1WithRSA},
		// From an Apple TV 4th gen PKCS#7 signature during ABM enrollment.
		// Added to MicroMDM in https://github.com/micromdm/micromdm/pull/989
		{"sha256", "testdata/appleca_signed_newer.pem", x509.SHA256WithRSA},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cert := loadCert(t, tc.path)
			if cert.SignatureAlgorithm != tc.alg {
				t.Fatalf("testdata signature algorithm: have %s, want %s", cert.SignatureAlgorithm, tc.alg)
			}
			if err := Verify(cert); err != nil {
				t.Errorf("expected valid signature: %v", err)
			}
		})
	}
}

func TestVerifyInvalid(t *testing.T) {
	// the CA cert is signed by its parent, not by itself
	ca := parsePEMCert(t, caPEM)
	if err := Verify(ca); !errors.Is(err, rsa.ErrVerification) {
		t.Errorf("CA cert: have %v, want %v", err, rsa.ErrVerification)
	}

	// cert not signed by the Apple iPhone Device CA (self-signed), generated with:
	// openssl req -x509 -newkey rsa:2048 -sha256 -nodes -keyout /dev/null \
	//   -subj "/CN=deviceca test self-signed" -days 3650 -out self_signed.pem
	cert := loadCert(t, "testdata/self_signed.pem")
	if err := Verify(cert); !errors.Is(err, rsa.ErrVerification) {
		t.Errorf("self-signed cert: have %v, want %v", err, rsa.ErrVerification)
	}

	// tampered signature
	cert = loadCert(t, "testdata/appleca_signed_newer.pem")
	cert.Signature = append([]byte(nil), cert.Signature...)
	cert.Signature[0] ^= 0xff
	if err := Verify(cert); !errors.Is(err, rsa.ErrVerification) {
		t.Errorf("tampered signature: have %v, want %v", err, rsa.ErrVerification)
	}

	// unsupported algorithm
	cert = loadCert(t, "testdata/appleca_signed_newer.pem")
	cert.SignatureAlgorithm = x509.ECDSAWithSHA256
	if err := Verify(cert); !errors.Is(err, x509.ErrUnsupportedAlgorithm) {
		t.Errorf("unsupported algorithm: have %v, want %v", err, x509.ErrUnsupportedAlgorithm)
	}

	if err := Verify(nil); err == nil {
		t.Error("nil certificate: expected error")
	}
}

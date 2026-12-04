// Package deviceca verifies certificates issued by Apple's iPhone Device CA.
//
// Apple devices present certificates signed by this CA when they sign
// requests. In particular, Apple uses it for the PKCS#7 signature over the
// MachineInfo data a device sends when it fetches an enrollment profile,
// and for the signed device attributes returned during
// Over-the-Air Profile Delivery. Checking a signer against this CA helps
// establish that a request came from genuine Apple hardware.
//
// See:
// https://github.com/apple/device-management/blob/release/other/machineinfo.yaml
// https://developer.apple.com/library/archive/documentation/NetworkingInternet/Conceptual/iPhoneOTAConfiguration/profile-service/profile-service.html
package deviceca

import (
	"crypto"
	"crypto/rsa"
	_ "crypto/sha1"
	_ "crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/pem"
	"errors"
	"fmt"
)

// caPEM is the "Apple iPhone Device CA" certificate.
// It expired in 2014 but Apple still uses it to sign device certificates.
//
//go:embed AppleiPhoneDeviceCA.pem
var caPEM []byte

var caPublicKey = mustParseRSAPublicKey(caPEM)

func mustParseRSAPublicKey(certPEM []byte) *rsa.PublicKey {
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		panic("deviceca: invalid embedded PEM block")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		panic(fmt.Sprintf("deviceca: parsing embedded certificate: %v", err))
	}
	key, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		panic("deviceca: embedded certificate does not have an RSA public key")
	}
	return key
}

// Verify checks that cert was signed by Apple's iPhone Device CA.
// A nil error means the signature is valid.
//
// Verify checks only the signature. It does not build a chain or check
// validity periods: the CA itself expired in 2014, and Apple's
// Over-the-Air Profile Delivery guide says the validity dates of
// certificates signed by it should be ignored.
//
// The signature is checked by hand because Go's x509 package no longer
// accepts SHA-1 signatures, which older Apple device certificates use.
//
// See https://developer.apple.com/library/archive/documentation/NetworkingInternet/Conceptual/iPhoneOTAConfiguration/profile-service/profile-service.html
func Verify(cert *x509.Certificate) error {
	if cert == nil {
		return errors.New("deviceca: nil certificate")
	}

	var hashType crypto.Hash
	switch cert.SignatureAlgorithm {
	case x509.SHA1WithRSA:
		hashType = crypto.SHA1
	case x509.SHA256WithRSA:
		hashType = crypto.SHA256
	default:
		return fmt.Errorf("deviceca: %w: %s", x509.ErrUnsupportedAlgorithm, cert.SignatureAlgorithm)
	}

	h := hashType.New()
	h.Write(cert.RawTBSCertificate)

	if err := rsa.VerifyPKCS1v15(caPublicKey, hashType, h.Sum(nil), cert.Signature); err != nil {
		return fmt.Errorf("deviceca: %w", err)
	}
	return nil
}

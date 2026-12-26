package tls

import (
	"bytes"
	"crypto/x509"
	"testing"
)

func TestRealityServerCertMldsa65(t *testing.T) {
	der, at := realityServerCertMldsa65()
	if at < 0 {
		t.Fatal("no room for the signature")
	}
	der = append([]byte{}, der...)
	signature := bytes.Repeat([]byte{7}, mldsa65SignatureSize)
	copy(der[at:], signature)
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	if len(cert.Extensions) != 1 || !bytes.Equal(cert.Extensions[0].Value, signature) {
		t.Fatal("the signature is not the value of the first extension, where Xray looks for it")
	}
}

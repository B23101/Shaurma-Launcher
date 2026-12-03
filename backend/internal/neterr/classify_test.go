package neterr

import (
	"crypto/x509"
	"fmt"
	"net"
	"testing"
	"time"
)

func TestConnRefusedIsRecognised(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	_, err = net.DialTimeout("tcp", addr, 2*time.Second)
	if err == nil {
		t.Skip("port unexpectedly open")
	}
	if !isConnRefused(err) || !IsNetwork(err) {
		t.Fatalf("refused connection not recognised: %v", err)
	}
}

func TestCertificateIsRecognised(t *testing.T) {
	err := fmt.Errorf("get: %w", x509.UnknownAuthorityError{})
	if !isCertificate(err) {
		t.Fatal("x509 error not recognised")
	}
	if isCertificate(fmt.Errorf("certificate in some text")) {
		t.Fatal("plain text must not match")
	}
}

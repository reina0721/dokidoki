// Package engine implements vendor-neutral ActivityPub / ATProto domain logic,
// RSA-2048 keypair generation, domain defederation policy evaluation, and activity queuing.
package engine

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
)

const rsaKeyBits = 2048

// GenerateRSAKeyPairPEM creates a fresh RSA-2048 keypair encoded as PKIX public PEM
// and PKCS8 private PEM for ActivityPub HTTP Signatures.
func GenerateRSAKeyPairPEM(rng io.Reader) (publicPEM, privatePEM string, err error) {
	if rng == nil {
		rng = rand.Reader
	}
	priv, err := rsa.GenerateKey(rng, rsaKeyBits)
	if err != nil {
		return "", "", err
	}
	privBytes, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return "", "", err
	}
	pubBytes, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		return "", "", err
	}
	privBlock := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privBytes})
	pubBlock := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubBytes})
	return string(pubBlock), string(privBlock), nil
}

// ParseRSAPrivateKeyPEM decodes a PKCS8 or PKCS1 RSA private key from PEM.
func ParseRSAPrivateKeyPEM(rawPEM string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(rawPEM))
	if block == nil {
		return nil, errors.New("invalid private key pem")
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("private key is not RSA")
		}
		return rsaKey, nil
	}
	return x509.ParsePKCS1PrivateKey(block.Bytes)
}

// ParseRSAPublicKeyPEM decodes a PKIX or PKCS1 RSA public key from PEM.
func ParseRSAPublicKeyPEM(rawPEM string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(rawPEM))
	if block == nil {
		return nil, errors.New("invalid public key pem")
	}
	if key, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		rsaKey, ok := key.(*rsa.PublicKey)
		if !ok {
			return nil, errors.New("public key is not RSA")
		}
		return rsaKey, nil
	}
	return x509.ParsePKCS1PublicKey(block.Bytes)
}

package utils

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/ProtonMail/gopenpgp/v2/crypto"
)

const FedoraSigningKeyURL string = "https://fedoraproject.org/fedora.gpg"

func VerifyGPGSignature(targetFilePath, signatureFilePath string) error {
	targetData, err := os.ReadFile(targetFilePath)
	if err != nil {
		return fmt.Errorf("failed to read file '%s': %w", targetFilePath, err)
	}

	signatureData, err := os.ReadFile(signatureFilePath)
	if err != nil {
		return fmt.Errorf("failed to read signature file '%s': %w", signatureFilePath, err)
	}

	fedoraKeyData, err := GetFedoraGPGKeys()
	if err != nil {
		return fmt.Errorf("failed to retrieve Fedora GPG signing keys: %w", err)
	}
	defer func() {
		closeErr := fedoraKeyData.Close()
		if closeErr != nil {
			fmt.Fprintf(os.Stderr, "failed to close fedora signing key: %v\n", closeErr)
		}
	}()

	keyBytes, err := io.ReadAll(fedoraKeyData)
	if err != nil {
		return fmt.Errorf("failed to read Fedora GPG signing keys: %w", err)
	}

	key, err := crypto.NewKey(keyBytes)
	if err != nil {
		return fmt.Errorf("failed to parse Fedora GPG signing keys: %w", err)
	}

	keyRing, err := crypto.NewKeyRing(key)
	if err != nil {
		return fmt.Errorf("failed to create key ring from Fedora GPG signing keys: %w", err)
	}

	err = keyRing.VerifyDetached(crypto.NewPlainMessage(targetData), crypto.NewPGPSignature(signatureData), crypto.GetUnixTime())
	if err != nil {
		return fmt.Errorf("failed to verify file signature: %w", err)
	}

	return nil
}

func GetFedoraGPGKeys() (io.ReadCloser, error) {
	resp, err := http.Get(FedoraSigningKeyURL)
	if err != nil {
		return nil, fmt.Errorf("failed to GET '%s': %w", FedoraSigningKeyURL, err)
	}

	return resp.Body, nil
}

// VerifyAndExtractSignedMessage verifies an OpenPGP signed message (e.g. a file produced
// by `gpg --sign`/`gpg --output foo.gpg --sign foo.txt`, as opposed to a *detached*
// signature) against the provided armored public key(s) and returns the verified
// plaintext contents on success.
//
// Callers should pass one or more pinned, embedded public keys (see e.g.
// RedHatReleaseKey2ArmoredPublicKey) rather than a key fetched over the network at
// verification time. Doing so ensures integrity does not rely solely on the transport
// (e.g. HTTPS to a mirror/CDN) used to fetch the signed message, protecting against a
// network-adjacent or proxying attacker who tampers with content in transit.
func VerifyAndExtractSignedMessage(signedFilePath string, armoredPublicKeys ...string) ([]byte, error) {
	if len(armoredPublicKeys) == 0 {
		return nil, errors.New("no public keys provided for signature verification")
	}

	signedData, err := os.ReadFile(signedFilePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file '%s': %w", signedFilePath, err)
	}

	// Create a key ring from all provided public keys
	var publicKeyRing *crypto.KeyRing
	for i, armoredKey := range armoredPublicKeys {
		key, err := crypto.NewKeyFromArmored(armoredKey)
		if err != nil {
			return nil, fmt.Errorf("failed to parse pinned public key: %w", err)
		}

		if i == 0 {
			publicKeyRing, err = crypto.NewKeyRing(key)
			if err != nil {
				return nil, fmt.Errorf("failed to create key ring: %w", err)
			}
		} else {
			err = publicKeyRing.AddKey(key)
			if err != nil {
				return nil, fmt.Errorf("failed to add key to key ring: %w", err)
			}
		}
	}

	// Decrypt and verify the signed message using DecryptStream for better verification control
	messageReader := bytes.NewReader(signedData)

	// Create an empty keyring for decryption (message is not encrypted, only signed)
	emptyKeyRing, err := crypto.NewKeyRing(nil)
	if err != nil {
		// If we can't create an empty keyring, try decrypting with the verify keyring
		emptyKeyRing = nil
	}

	var plainMessageReader *crypto.PlainMessageReader
	if emptyKeyRing != nil {
		plainMessageReader, err = emptyKeyRing.DecryptStream(messageReader, publicKeyRing, crypto.GetUnixTime())
	} else {
		// Fallback: use publicKeyRing for both decrypt and verify
		plainMessageReader, err = publicKeyRing.DecryptStream(messageReader, publicKeyRing, crypto.GetUnixTime())
	}

	if err != nil {
		return nil, fmt.Errorf("failed to decrypt/verify signed message '%s': %w", signedFilePath, err)
	}

	// Read the plaintext
	plaintext, err := io.ReadAll(plainMessageReader)
	if err != nil {
		return nil, fmt.Errorf("failed to read plaintext from '%s': %w", signedFilePath, err)
	}

	// Verify the signature
	err = plainMessageReader.VerifySignature()
	if err != nil {
		return nil, fmt.Errorf("signature verification failed for '%s': %w", signedFilePath, err)
	}

	return plaintext, nil
}

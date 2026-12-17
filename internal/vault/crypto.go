package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/google/uuid"
)

const (
	keySize   = 32
	nonceSize = 12
	kekInfo   = "onm vault kek v1"
	kekIDInfo = "onm vault kek id v1"
	dekLabel  = "onm vault dek v1"
)

// Key is a key-encryption key derived from a master key. Its ID is recorded on
// every entry it wraps; it reveals nothing about the key.
type Key struct {
	id  string
	kek []byte
}

// ID returns the KEK id, for example "v1-3f9a…".
func (k *Key) ID() string { return k.id }

// DeriveKey derives the KEK and its id from master key material of at least
// 32 bytes. The caller may zero master afterwards.
func DeriveKey(master []byte) (*Key, error) {
	if len(master) < keySize {
		return nil, fmt.Errorf("vault: master key has %d bytes, at least %d are required", len(master), keySize)
	}
	kek, err := hkdf.Key(sha256.New, master, nil, kekInfo, keySize)
	if err != nil {
		return nil, err
	}
	id, err := hkdf.Key(sha256.New, master, nil, kekIDInfo, 8)
	if err != nil {
		return nil, err
	}
	return &Key{id: "v1-" + hex.EncodeToString(id), kek: kek}, nil
}

// Destroy zeroes the KEK, best effort.
func (k *Key) Destroy() { Zero(k.kek) }

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// secretAAD binds a ciphertext to its row: id ‖ purpose ‖ 0x00 ‖ version.
func secretAAD(id uuid.UUID, purpose Purpose, version int32) []byte {
	aad := make([]byte, 0, 16+len(purpose)+5)
	aad = append(aad, id[:]...)
	aad = append(aad, purpose...)
	aad = append(aad, 0)
	return binary.BigEndian.AppendUint32(aad, uint32(version))
}

// dekAAD binds a wrapped DEK to its row and KEK.
func dekAAD(id uuid.UUID, kekID string) []byte {
	aad := append([]byte(dekLabel), id[:]...)
	return append(aad, kekID...)
}

// seal encrypts plaintext for entry e (ID, Purpose and Version set) under a
// fresh DEK wrapped with k, filling the key material of e.
func seal(rand io.Reader, k *Key, e *Entry, plaintext []byte) error {
	dek := make([]byte, keySize)
	defer Zero(dek)
	if _, err := io.ReadFull(rand, dek); err != nil {
		return err
	}
	nonce := make([]byte, nonceSize)
	if _, err := io.ReadFull(rand, nonce); err != nil {
		return err
	}
	aead, err := newGCM(dek)
	if err != nil {
		return err
	}
	wrapped, err := wrap(rand, k, e.ID, dek)
	if err != nil {
		return err
	}
	e.Provider, e.Algorithm, e.KEKID = ProviderLocal, AlgorithmAESGCM, k.id
	e.Nonce, e.WrappedDEK = nonce, wrapped
	e.Ciphertext = aead.Seal(nil, nonce, plaintext, secretAAD(e.ID, e.Purpose, e.Version))
	return nil
}

func wrap(rand io.Reader, k *Key, id uuid.UUID, dek []byte) ([]byte, error) {
	aead, err := newGCM(k.kek)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, nonceSize, nonceSize+keySize+aead.Overhead())
	if _, err := io.ReadFull(rand, nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, dek, dekAAD(id, k.id)), nil
}

func unwrap(k *Key, e Entry) ([]byte, error) {
	aead, err := newGCM(k.kek)
	if err != nil {
		return nil, err
	}
	if len(e.WrappedDEK) < nonceSize {
		return nil, ErrDecrypt
	}
	dek, err := aead.Open(nil, e.WrappedDEK[:nonceSize], e.WrappedDEK[nonceSize:], dekAAD(e.ID, e.KEKID))
	if err != nil || len(dek) != keySize {
		Zero(dek)
		return nil, ErrDecrypt
	}
	return dek, nil
}

// open decrypts e with k, which must be the key named by e.KEKID.
func open(k *Key, e Entry) ([]byte, error) {
	if e.Provider != ProviderLocal {
		return nil, ErrExternal
	}
	if e.Algorithm != AlgorithmAESGCM {
		return nil, fmt.Errorf("vault: unsupported algorithm %q", e.Algorithm)
	}
	dek, err := unwrap(k, e)
	if err != nil {
		return nil, err
	}
	defer Zero(dek)
	aead, err := newGCM(dek)
	if err != nil {
		return nil, err
	}
	if len(e.Nonce) != nonceSize {
		return nil, ErrDecrypt
	}
	plain, err := aead.Open(nil, e.Nonce, e.Ciphertext, secretAAD(e.ID, e.Purpose, e.Version))
	if err != nil {
		return nil, ErrDecrypt
	}
	return plain, nil
}

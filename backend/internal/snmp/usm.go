package snmp

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // SNMPv3 USM SHA-1 is the RFC 3414/4186 profile
	"crypto/subtle"
	"encoding/binary"
)

// Credentials are SNMPv3 USM secrets. They are held only in memory and are
// zeroized by Close; protected transport and storage of target credentials is
// a separate queued item (ADR-041).
type Credentials struct {
	UserName       string `json:"-"`
	AuthPassphrase string `json:"-"`
	PrivPassphrase string `json:"-"`
}

// Zeroize clears owned passphrase references. Go immutable strings and runtime
// copies cannot be guaranteed overwritten. The runtime client also clears its
// owned writable localized-key buffers. Idempotent.
func (c *Credentials) Zeroize() {
	c.AuthPassphrase = ""
	c.PrivPassphrase = ""
}

func zeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

const authParamLen = 12 // HMAC-SHA1-96
const privSaltLen = 8
const aesKeyLen = 16

// passphraseToKey computes the RFC 3414 Ku: SHA-1 over the passphrase
// repeated cyclically to exactly 1 MiB.
func passphraseToKey(passphrase string) []byte {
	if len(passphrase) == 0 {
		return nil
	}
	h := sha1.New() //nolint:gosec
	const block = 64
	buf := make([]byte, block)
	pi := 0
	for written := 0; written < 1<<20; written += block {
		for i := 0; i < block; i++ {
			buf[i] = passphrase[pi%len(passphrase)]
			pi++
		}
		h.Write(buf)
	}
	zeroBytes(buf)
	return h.Sum(nil)
}

// localizeKey computes the RFC 3414/4186 Kul = H(Ku || engineID || Ku).
func localizeKey(ku, engineID []byte) []byte {
	h := sha1.New() //nolint:gosec
	h.Write(ku)
	h.Write(engineID)
	h.Write(ku)
	return h.Sum(nil)
}

// authDigest computes the HMAC-SHA1-96 of the message with the localized key.
func authDigest(key, message []byte) []byte {
	mac := hmac.New(sha1.New, key) //nolint:gosec
	mac.Write(message)
	return mac.Sum(nil)[:authParamLen]
}

func authVerify(key, message, signature []byte) bool {
	if len(signature) != authParamLen {
		return false
	}
	want := authDigest(key, message)
	return subtle.ConstantTimeCompare(want, signature) == 1
}

// aesIV builds the RFC 3826 §3.1.1.1 IV: boots || time || salt.
func aesIV(boots, time int64, salt []byte) [aesKeyLen]byte {
	var iv [aesKeyLen]byte
	binary.BigEndian.PutUint32(iv[:], uint32(boots))
	binary.BigEndian.PutUint32(iv[4:], uint32(time))
	copy(iv[8:], salt)
	return iv
}

func privEncryptAES128(key []byte, boots, time int64, salt, plaintext []byte) ([]byte, error) {
	if len(key) < aesKeyLen || len(salt) != privSaltLen {
		return nil, ErrAuth
	}
	block, err := aes.NewCipher(key[:aesKeyLen])
	if err != nil {
		return nil, err
	}
	iv := aesIV(boots, time, salt)
	out := make([]byte, len(plaintext))
	cipher.NewCFBEncrypter(block, iv[:]).XORKeyStream(out, plaintext)
	return out, nil
}

func privDecryptAES128(key []byte, boots, time int64, salt, ciphertext []byte) ([]byte, error) {
	if len(key) < aesKeyLen || len(salt) != privSaltLen {
		return nil, ErrAuth
	}
	block, err := aes.NewCipher(key[:aesKeyLen])
	if err != nil {
		return nil, err
	}
	iv := aesIV(boots, time, salt)
	out := make([]byte, len(ciphertext))
	cipher.NewCFBDecrypter(block, iv[:]).XORKeyStream(out, ciphertext)
	return out, nil
}

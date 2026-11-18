package snmp

import (
	"bytes"
	"testing"
)

func TestUSMPassphraseAndLocalization(t *testing.T) {
	ku := passphraseToKey("authkey-passphrase")
	if len(ku) != sha1Len {
		t.Fatalf("ku length %d", len(ku))
	}
	ku2 := passphraseToKey("authkey-passphrase")
	if !bytes.Equal(ku, ku2) {
		t.Fatal("ku derivation is not deterministic")
	}
	if !bytes.Equal(passphraseToKey("another-passphrase-here"), passphraseToKey("another-passphrase-here")) {
		t.Fatal("ku derivation unstable")
	}
	engine := []byte{0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x02}
	kul := localizeKey(ku, engine)
	kulOther := localizeKey(ku, []byte("different-engine-id"))
	if len(kul) != sha1Len {
		t.Fatalf("kul length %d", len(kul))
	}
	if bytes.Equal(kul, kulOther) {
		t.Fatal("localization ignored engine id")
	}
	if bytes.Equal(kul, ku) {
		t.Fatal("localized key equals ku")
	}
}

const sha1Len = 20

func TestUSMAuthTamperRejection(t *testing.T) {
	key := localizeKey(passphraseToKey("authkey-passphrase"), []byte("eng-1"))
	msg := []byte("snmp message bytes for authentication coverage")
	sig := authDigest(key, msg)
	if len(sig) != authParamLen {
		t.Fatalf("signature length %d", len(sig))
	}
	if !authVerify(key, msg, sig) {
		t.Fatal("valid signature rejected")
	}
	tampered := append([]byte(nil), msg...)
	tampered[3] ^= 0x01
	if authVerify(key, tampered, sig) {
		t.Fatal("tampered message accepted")
	}
	badSig := append([]byte(nil), sig...)
	badSig[0] ^= 0x80
	if authVerify(key, msg, badSig) {
		t.Fatal("tampered signature accepted")
	}
}

func TestUSMPrivacyRoundTrip(t *testing.T) {
	key := localizeKey(passphraseToKey("privkey-passphrase"), []byte("eng-1"))
	salt := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	plain := []byte("scoped pdu payload that must never leave the manager unencrypted")
	crypted, err := privEncryptAES128(key, 7, 42, salt, plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(crypted, plain) {
		t.Fatal("ciphertext contains plaintext")
	}
	back, err := privDecryptAES128(key, 7, 42, salt, crypted)
	if err != nil || !bytes.Equal(back, plain) {
		t.Fatalf("round trip failed: %v", err)
	}
	// wrong time derives a different IV: decryption must not produce plaintext
	wrong, err := privDecryptAES128(key, 7, 43, salt, crypted)
	if err == nil && bytes.Equal(wrong, plain) {
		t.Fatal("decryption with wrong engine time produced plaintext")
	}
	if _, err := privEncryptAES128(key[:8], 7, 42, salt, plain); err == nil {
		t.Fatal("short key accepted")
	}
	if _, err := privEncryptAES128(key, 7, 42, salt[:4], plain); err == nil {
		t.Fatal("short salt accepted")
	}
}

func TestFindAuthFieldAndZero(t *testing.T) {
	creds := &Credentials{UserName: "mon-user", AuthPassphrase: "authkey-passphrase", PrivPassphrase: "privkey-passphrase"}
	defer creds.Zeroize()
	engine := []byte("engine-id-01")
	authKey := localizeKey(passphraseToKey(creds.AuthPassphrase), engine)
	privKey := localizeKey(passphraseToKey(creds.PrivPassphrase), engine)

	pdu, err := Get(mustOID("1.3.6.1.2.1.1.1.0")).encodePDU(9)
	if err != nil {
		t.Fatal(err)
	}
	scoped := encodeScoped(engine, nil, pdu)
	salt := []byte{9, 9, 9, 9, 9, 9, 9, 9}
	crypted, err := privEncryptAES128(privKey, 3, 77, salt, scoped)
	if err != nil {
		t.Fatal(err)
	}
	usm := encodeUSM(usmFields{engineID: engine, boots: 3, time: 77, userName: []byte(creds.UserName),
		authParam: make([]byte, authParamLen), privParam: salt})
	packet := encodeV3(5, msgFlagAuth|msgFlagPriv|msgFlagReportable, usm, appendTLV(nil, tagOctetString, crypted))

	off := findAuthField(packet)
	if off < 0 {
		t.Fatal("auth field not located")
	}
	digest := authDigest(authKey, packet)
	copy(packet[off:off+authParamLen], digest)

	zeroed := zeroAuthParams(packet)
	if bytes.Equal(zeroed[off:off+authParamLen], digest) {
		t.Fatal("auth parameters not zeroed")
	}
	if !authVerify(authKey, zeroed, packet[off:off+authParamLen]) {
		t.Fatal("verification over zeroed message failed")
	}
	// tampering outside the auth field must invalidate the digest
	tampered := append([]byte(nil), packet...)
	tampered[len(tampered)-1] ^= 0x01
	if authVerify(authKey, zeroAuthParams(tampered), tampered[off:off+authParamLen]) {
		t.Fatal("tampered packet verified")
	}
}

func TestZeroizeClearsPassphrases(t *testing.T) {
	c := &Credentials{UserName: "u", AuthPassphrase: "authkey-passphrase", PrivPassphrase: "privkey-passphrase"}
	c.Zeroize()
	if c.AuthPassphrase != "" || c.PrivPassphrase != "" {
		t.Fatal("passphrases not cleared")
	}
}

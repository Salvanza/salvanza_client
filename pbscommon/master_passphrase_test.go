package pbscommon

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/asn1"
	"encoding/pem"
	"testing"
)

func TestCheckMasterPassphrase(t *testing.T) {
	ok := []string{
		"copper lantern river moss", // words
		"bookkeeper12",              // 12, letters repeated inside
		"Mississippi1!",             // 13
		"Ab3$efghij",                // 10, all four kinds
		"Zx9 pq Rt7k",               // 11, a space is a symbol
		"ÄbcdéfgH1!",                // letters beyond ASCII
		"1234567890ab",              // a run inside, not the whole
	}
	for _, p := range ok {
		if err := CheckMasterPassphrase([]byte(p)); err != nil {
			t.Errorf("%q refused: %v", p, err)
		}
	}
	bad := []string{
		"",
		"Ab3$efghi",    // 9
		"abcdefgh1!",   // 10, no capital
		"ABCDEFGH1!",   // 10, no small letter
		"Abcdefghi!",   // 10, no number
		"Abcdefghi1",   // 10, no symbol
		"aaaaaaaaaaaa", // one character
		"111111111111", // one character
		"abcdefghijkl", // a run
		"LKJIHGFEDCBA", // a run down
		"0123456789:;", // a run
		"Password1234", // common, case ignored
		"QWERTYUIOP12", // common
		"\xff\xfe\xfd\xfc\xfb\xfa\xf9\xf8\xf7\xf6\xf5\xf4", // not text
	}
	for _, p := range bad {
		if err := CheckMasterPassphrase([]byte(p)); err == nil {
			t.Errorf("%q accepted", p)
		}
	}
}

// A master private key made under the old rule (a 5 character passphrase,
// 2048 rounds, as OpenSSL and earlier versions wrote) is still read: the rule
// is for new keys only.
func TestOldMasterPrivateKeyStillRead(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	enc, err := encryptPKCS8Rounds(der, []byte("short"), 2048)
	if err != nil {
		t.Fatal(err)
	}
	old := pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: enc})
	k, err := ParseMasterPrivateKey(old, []byte("short"))
	if err != nil || k.N.Cmp(key.N) != 0 {
		t.Fatalf("an old master private key could not be read: %v", err)
	}
}

// A master private key is written with 600,000 PBKDF2 rounds, and read back.
func TestMasterPrivateKeyRounds(t *testing.T) {
	// Not really a key, the wrapping is what counts; but a DER SEQUENCE, as
	// what decrypts must be one.
	der, err := asn1.Marshal(struct{ S string }{"not really a key"})
	if err != nil {
		t.Fatal(err)
	}
	enc, err := encryptPKCS8(der, []byte("pass-for-the-test"))
	if err != nil {
		t.Fatal(err)
	}
	var info encryptedPrivateKeyInfo
	if _, err := asn1.Unmarshal(enc, &info); err != nil {
		t.Fatal(err)
	}
	var p pbes2Params
	if _, err := asn1.Unmarshal(info.Algo.Parameters.FullBytes, &p); err != nil {
		t.Fatal(err)
	}
	var kp pbkdf2Params
	if _, err := asn1.Unmarshal(p.KDF.Parameters.FullBytes, &kp); err != nil {
		t.Fatal(err)
	}
	if kp.Iter != 600_000 || len(kp.Salt) != 16 || !kp.PRF.Algorithm.Equal(oidHMACSHA256) {
		t.Fatalf("rounds %d, salt %d bytes, PRF %v", kp.Iter, len(kp.Salt), kp.PRF.Algorithm)
	}
	plain, err := decryptPKCS8(enc, []byte("pass-for-the-test"))
	if err != nil || !bytes.Equal(plain, der) {
		t.Fatalf("read back %q, %v", plain, err)
	}
}

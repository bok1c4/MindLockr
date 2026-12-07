package tests

import (
	"testing"

	hybdec "MindLockr/server/cryptography/decryption/hyb_dec"
	symmetricdecryption "MindLockr/server/cryptography/decryption/symmetric_decryption"
	hybenc "MindLockr/server/cryptography/encryption/hyb_enc"
	symmetricencryption "MindLockr/server/cryptography/encryption/symmetric_encryption"
	pgpgen "MindLockr/server/cryptography/pgp/pgp_gen"
)

// Keys are generated fresh for each run, so no key material is kept in the repository.
// GenECC does not write anything to disk.

const (
	keyPassphrase = "test-key-passphrase"
	msgPassphrase = "test-message-passphrase"
	plainText     = "hello from the MindLockr tests"
)

func genKeyPair(t *testing.T, name string) pgpgen.ReturnType {
	t.Helper()
	keys, err := (&pgpgen.PgpKeysGen{}).GenECC(pgpgen.RequestData{
		Name:       name,
		Email:      name + "@example.invalid",
		Curve:      "curve25519",
		Passphrase: keyPassphrase,
	})
	if err != nil {
		t.Fatalf("key generation failed: %v", err)
	}
	return keys
}

func encryptAndSign(t *testing.T, sender, recipient pgpgen.ReturnType) string {
	t.Helper()
	msg, err := (&hybenc.HybEnc{}).EncryptAndSign(hybenc.RequestData{
		Data:              plainText,
		Passphrase:        msgPassphrase,
		PrivKeyPassphrase: keyPassphrase,
		PubKey:            recipient.PubKey,
		PrivKey:           sender.PrivKey,
	})
	if err != nil {
		t.Fatalf("EncryptAndSign failed: %v", err)
	}
	return msg
}

func TestDecryptAndValidate(t *testing.T) {
	sender := genKeyPair(t, "sender")
	recipient := genKeyPair(t, "recipient")
	msg := encryptAndSign(t, sender, recipient)

	result, err := (&hybdec.HybDec{}).DecryptAndValidate(hybdec.RequestData{
		PgpMessage:        msg,
		PrivKey:           recipient.PrivKey,
		PrivKeyPassphrase: keyPassphrase,
		PubKey:            sender.PubKey,
	})
	if err != nil {
		t.Fatalf("DecryptAndValidate failed: %v", err)
	}
	if !result.Valid {
		t.Fatal("expected a valid signature")
	}
	if result.Data != plainText {
		t.Fatalf("got %q, want %q", result.Data, plainText)
	}
}

func TestDecryptAndValidateWrongSigner(t *testing.T) {
	sender := genKeyPair(t, "sender")
	recipient := genKeyPair(t, "recipient")
	other := genKeyPair(t, "other")
	msg := encryptAndSign(t, sender, recipient)

	result, err := (&hybdec.HybDec{}).DecryptAndValidate(hybdec.RequestData{
		PgpMessage:        msg,
		PrivKey:           recipient.PrivKey,
		PrivKeyPassphrase: keyPassphrase,
		PubKey:            other.PubKey,
	})
	if err == nil || result.Valid {
		t.Fatal("expected signature verification to fail for the wrong public key")
	}
}

func TestDecryptWithoutValidation(t *testing.T) {
	sender := genKeyPair(t, "sender")
	recipient := genKeyPair(t, "recipient")
	msg := encryptAndSign(t, sender, recipient)

	result, err := (&hybdec.HybDec{}).Decrypt(hybdec.RequestData{
		PgpMessage:        msg,
		PrivKey:           recipient.PrivKey,
		PrivKeyPassphrase: keyPassphrase,
	})
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if result.Data != plainText {
		t.Fatalf("got %q, want %q", result.Data, plainText)
	}
}

func TestSymmetricRoundTrip(t *testing.T) {
	armored, err := (&symmetricencryption.Cryptography{}).EncryptAES(symmetricencryption.RequestData{
		Data:       plainText,
		Passphrase: msgPassphrase,
	})
	if err != nil {
		t.Fatalf("EncryptAES failed: %v", err)
	}

	dec := &symmetricdecryption.Cryptography{}
	got, err := dec.DecryptAES(symmetricdecryption.DataToDecrypt{EncryptedData: armored, Passphrase: msgPassphrase})
	if err != nil {
		t.Fatalf("DecryptAES failed: %v", err)
	}
	if got != plainText {
		t.Fatalf("got %q, want %q", got, plainText)
	}

	if _, err := dec.DecryptAES(symmetricdecryption.DataToDecrypt{EncryptedData: armored, Passphrase: "wrong"}); err == nil {
		t.Fatal("expected decryption with the wrong passphrase to fail")
	}
}

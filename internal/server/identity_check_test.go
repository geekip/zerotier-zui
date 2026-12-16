package server

import (
	"crypto/ecdh"
	"crypto/ed25519"
	"encoding/hex"
	"strings"
	"testing"
)

func TestValidPrivateIdentity(t *testing.T) {
	// The addresses for these deterministic test keys were computed by go-ztidentity
	// v1.0.0. ZeroTier One 1.16.2's idtool also validated the first identity.
	makeIdentity := func(counter byte, address string) string {
		var private [64]byte
		for i := range private {
			private[i] = byte(i)
		}
		private[50] = counter
		x, err := ecdh.X25519().NewPrivateKey(private[:32])
		if err != nil {
			t.Fatal(err)
		}
		public := append(x.PublicKey().Bytes(), ed25519.NewKeyFromSeed(private[32:])[32:]...)
		return address + ":0:" + hex.EncodeToString(public) + ":" + hex.EncodeToString(private[:])
	}
	valid := makeIdentity(15, "86efce6c48")
	if !validPrivateIdentity(valid) {
		t.Fatal("rejected valid ZeroTier identity")
	}
	for _, offset := range []int{0, 13, 77, 144, 207} { // address, public keys, private keys
		b := []byte(valid)
		if b[offset] == '0' {
			b[offset] = '1'
		} else {
			b[offset] = '0'
		}
		if validPrivateIdentity(string(b)) {
			t.Errorf("accepted altered hex digit at %d", offset)
		}
	}
	if validPrivateIdentity(makeIdentity(0, "323e771b69")) {
		t.Error("accepted matching address and keys without sufficient proof of work")
	}
	if validPrivateIdentity(valid[:strings.LastIndexByte(valid, ':')]) {
		t.Error("accepted a public identity without private keys")
	}
}

package server

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"strings"

	"golang.org/x/crypto/salsa20/salsa"
)

func validPrivateIdentity(identity string) bool {
	end := strings.LastIndexByte(identity, ':')
	if end < 0 || len(identity[end+1:]) != 128 {
		return false
	}
	wire, err := publicRootIdentity(identity[:end])
	if err != nil {
		return false
	}
	private, err := hex.DecodeString(identity[end+1:])
	if err != nil {
		return false
	}
	public := wire[6:70] // Five-byte node address, key type, then the two public keys.
	agreement, err := ecdh.X25519().NewPrivateKey(private[:32])
	if err != nil || !bytes.Equal(agreement.PublicKey().Bytes(), public[:32]) {
		return false
	}
	signing := ed25519.NewKeyFromSeed(private[32:])
	if !bytes.Equal(signing[ed25519.SeedSize:], public[32:]) {
		return false
	}
	digest := identityAddressHash(public)
	return digest[0] < 17 && bytes.Equal(digest[59:], wire[:5])
}

// Identity proof of work. Adapted from ZeroTier's go-ztidentity v1.0.0:
// https://github.com/zerotier/go-ztidentity/blob/v1.0.0/identity.go
// Copyright (c) 2021, ZeroTier, Inc. BSD-3-Clause.
func identityAddressHash(public []byte) [64]byte {
	digest := sha512.Sum512(public)
	key := [32]byte(digest[:32])
	var counter [16]byte
	copy(counter[:8], digest[32:40])
	memory := make([]byte, 2*1024*1024)
	salsa.XORKeyStream(memory[:64], memory[:64], &counter, &key)
	block := uint64(1)
	for i := 64; i < len(memory); i += 64 {
		binary.LittleEndian.PutUint64(counter[8:], block)
		salsa.XORKeyStream(memory[i:i+64], memory[i-64:i], &counter, &key)
		block++
	}
	for i := 0; i < len(memory); i += 16 {
		d := (binary.BigEndian.Uint64(memory[i:]) % 8) * 8
		m := (binary.BigEndian.Uint64(memory[i+8:]) % uint64(len(memory)/8)) * 8
		saved := [8]byte(memory[m : m+8])
		copy(memory[m:m+8], digest[d:d+8])
		copy(digest[d:d+8], saved[:])
		binary.LittleEndian.PutUint64(counter[8:], block)
		salsa.XORKeyStream(digest[:], digest[:], &counter, &key)
		block++
	}
	return digest
}

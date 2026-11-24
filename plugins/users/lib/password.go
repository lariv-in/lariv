package lib

import (
	"crypto/rand"
	"crypto/subtle"

	"golang.org/x/crypto/scrypt"
)

const (
	scryptN      = 32768
	scryptR      = 8
	scryptP      = 1
	scryptKeyLen = 32
	saltLen      = 256
)

func hashPassword(password, salt []byte) ([]byte, error) {
	return scrypt.Key(password, salt, scryptN, scryptR, scryptP, scryptKeyLen)
}

func checkPassword(hash, salt []byte, plain string) bool {
	if plain == "" || len(hash) == 0 || len(salt) == 0 {
		return false
	}
	got, err := hashPassword([]byte(plain), salt)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, hash) == 1
}

func newPassword(plain string) (hash []byte, salt []byte, err error) {
	salt = make([]byte, saltLen)
	if _, err = rand.Read(salt); err != nil {
		return nil, nil, err
	}
	hash, err = hashPassword([]byte(plain), salt)
	if err != nil {
		return nil, nil, err
	}
	return hash, salt, nil
}

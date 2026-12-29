package auth

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestHashPasswordAndCheckPassword(t *testing.T) {
	password := "correct horse battery staple"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if hash == password {
		t.Fatal("HashPassword() returned the plaintext password")
	}
	if !CheckPassword(password, hash) {
		t.Fatal("CheckPassword() rejected the matching password")
	}
	if CheckPassword("incorrect password", hash) {
		t.Fatal("CheckPassword() accepted a different password")
	}

	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		t.Fatalf("bcrypt.Cost() error = %v", err)
	}
	if cost != bcrypt.DefaultCost {
		t.Errorf("bcrypt cost = %d, want default cost %d", cost, bcrypt.DefaultCost)
	}
}

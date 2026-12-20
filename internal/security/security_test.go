package security

import "testing"

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := VerifyPassword("correct horse battery staple", hash)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected match")
	}
	ok, _ = VerifyPassword("wrong", hash)
	if ok {
		t.Fatal("expected mismatch")
	}
}

func TestAPIKey(t *testing.T) {
	plain, prefix, hash, err := NewAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if len(plain) < 20 {
		t.Fatal("too short")
	}
	if prefix == "" || hash == "" {
		t.Fatal("missing prefix/hash")
	}
	if HashToken(plain) != hash {
		t.Fatal("hash mismatch")
	}
}

package security

import "testing"

func TestPasswordHashRoundTrip(t *testing.T) {
	encoded, err := HashPassword("contoh kata sandi yang kuat")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(encoded, "contoh kata sandi yang kuat") {
		t.Fatal("expected password hash to verify")
	}
	if VerifyPassword(encoded, "kata sandi yang salah") {
		t.Fatal("wrong password verified")
	}
}

func TestVerifyRejectsMalformedHash(t *testing.T) {
	for _, encoded := range []string{"", "not-a-hash", "$argon2id$v=19$m=1,t=1,p=1$YQ$YQ", "$argon2id$v=19$m=999999,t=1,p=1$YQ$YQ"} {
		if VerifyPassword(encoded, "anything") {
			t.Fatalf("malformed hash accepted: %q", encoded)
		}
	}
}

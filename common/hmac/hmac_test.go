package hmac

import (
	"testing"
)

func TestSignVerifyRoundTrip(t *testing.T) {
	secret := "ms_test_secret"
	body := []byte(`{"pay_id":"P1"}`)
	sts := BuildOutgoingStringToSign("1700000000", body)

	sig := SignString(secret, sts)
	if !VerifyString(secret, sts, sig) {
		t.Fatal("round-trip verify failed")
	}
	if !VerifyString(secret, sts, "  "+sig+"  ") {
		t.Fatal("trim/uppercase-insensitive verify failed")
	}
}

func TestVerifyTamperFail(t *testing.T) {
	secret := "ms_test_secret"
	sts := "1700000000\nPOST\n/api/v1/payments\nabc"
	sig := SignString(secret, sts)

	if VerifyString("wrong_secret", sts, sig) {
		t.Fatal("verify passed with wrong secret")
	}
	if VerifyString(secret, sts+"x", sig) {
		t.Fatal("verify passed with tampered payload")
	}
	if VerifyString(secret, sts, sig[:len(sig)-1]+"0") {
		t.Fatal("verify passed with tampered sig")
	}
}

func TestBuildIncomingStringToSign(t *testing.T) {
	body := []byte(`{"amount":"1.5"}`)
	want := "1700000000\nPOST\n/api/v1/payments\n" + BodyHash(body)
	if got := BuildIncomingStringToSign("1700000000", "post", "/api/v1/payments", body); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestNonceKey(t *testing.T) {
	if got := NonceKey(42, "abc"); got != "cpay:nonce:42:abc" {
		t.Fatalf("got %q", got)
	}
}

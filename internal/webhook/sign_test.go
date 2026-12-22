package webhook

import "testing"

func TestSignature(t *testing.T) {
	b := []byte("order")
	sig := Sign("secret", b)
	if !Verify("secret", b, sig) || Verify("other", b, sig) || Verify("secret", append(b, ' '), sig) || Verify("", b, Sign("", b)) {
		t.Fatal("incorrect signature validation")
	}
}

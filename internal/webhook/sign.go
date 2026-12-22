package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
)

func Sign(key string, data []byte) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write(data)
	return hex.EncodeToString(mac.Sum(nil))
}
func Verify(key string, data []byte, sig string) bool {
	return key != "" && hmac.Equal([]byte(Sign(key, data)), []byte(sig))
}

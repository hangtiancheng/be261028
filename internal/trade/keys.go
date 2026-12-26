package trade

import (
	"crypto/rand"
	"math/big"
)

// randomNumeric returns an n-digit identifier for a team or order.
func randomNumeric(n int) string {
	if n <= 0 {
		return ""
	}
	const digits = "0123456789"
	buf := make([]byte, n)
	max := big.NewInt(int64(len(digits)))
	for i := 0; i < n; i++ {
		idx, err := rand.Int(rand.Reader, max)
		if err != nil {
			// Extremely unlikely; fall back to a zero digit.
			buf[i] = '0'
			continue
		}
		buf[i] = digits[idx.Int64()]
	}
	return string(buf)
}

package types

import (
	"crypto/md5"
	"math"
	"math/big"
)

// CrowdTagOffset maps a user ID to a Redis bitmap offset using MD5 modulo 2³¹−1.
func CrowdTagOffset(userID string) int64 {
	sum := md5.Sum([]byte(userID))
	n := new(big.Int).SetBytes(sum[:])
	mod := new(big.Int).Mod(n, big.NewInt(math.MaxInt32))
	return mod.Int64()
}

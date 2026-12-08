package trade

import (
	"crypto/rand"
	"math/big"
	"strconv"
)

// Redis keys for team stock, refund deduplication and notification locks.
const (
	teamStockKeyPrefix   = "be261028_team_stock_key_"
	refundLockKeyPrefix  = "be261028_refund_lock_"
	notifyJobExecLockKey = "be261028_notify_job_exec"
)

func GenerateTeamStockKey(activityId int64, teamId string) string {
	return teamStockKeyPrefix + strconv.FormatInt(activityId, 10) + "_" + teamId
}

func GenerateRecoveryTeamStockKey(activityId int64, teamId string) string {
	return GenerateTeamStockKey(activityId, teamId) + "_recovery"
}

func refundLockKey(orderId string) string {
	return refundLockKeyPrefix + orderId
}

// NotifyJobExecLockKey is the distributed lock guarding the scheduled notify job.
func NotifyJobExecLockKey() string { return notifyJobExecLockKey }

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

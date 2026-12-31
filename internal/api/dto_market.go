package api

import (
	"fmt"
	"time"

	"github.com/hangtiancheng/be261028/internal/types"
)

type GoodsMarketRequestDTO struct {
	UserId  string `json:"userId"`
	Source  string `json:"source"`
	Channel string `json:"channel"`
	GoodsId string `json:"goodsId"`
}

type GoodsMarketResponseDTO struct {
	Goods         *Goods         `json:"goods"`
	TeamList      []*Team        `json:"teamList"`
	TeamStatistic *TeamStatistic `json:"teamStatistic"`
}

// Goods contains the product and trial prices for the storefront.
type Goods struct {
	CanJoin        bool        `json:"canJoin"`
	GoodsName      string      `json:"goodsName"`
	GoodsId        string      `json:"goodsId"`
	ActivityId     string      `json:"activityId"`
	OriginalPrice  types.Money `json:"originalPrice"`
	DeductionPrice types.Money `json:"deductionPrice"`
	PayPrice       types.Money `json:"payPrice"`
}

type Team struct {
	LockedPrice        *types.Money   `json:"lockedPrice,omitempty"`
	Paid               bool           `json:"paid,omitempty"`
	UserId             string         `json:"userId"`
	TeamId             string         `json:"teamId"`
	ActivityId         int64          `json:"activityId"`
	TargetCount        int            `json:"targetCount"`
	CompleteCount      int            `json:"completeCount"`
	LockCount          int            `json:"lockCount"`
	ValidStartTime     types.JSONTime `json:"validStartTime"`
	ValidEndTime       types.JSONTime `json:"validEndTime"`
	ValidTimeCountdown string         `json:"validTimeCountdown"`
	OutTradeNo         string         `json:"outTradeNo"`
}

type TeamStatistic struct {
	AllTeamCount         int `json:"allTeamCount"`
	AllTeamCompleteCount int `json:"allTeamCompleteCount"`
	AllTeamUserCount     int `json:"allTeamUserCount"`
}

// DifferenceDateTime2Str formats a countdown as HH:MM:SS with a day prefix for
// windows of at least 24 hours. It also handles missing and expired windows.
func DifferenceDateTime2Str(validStartTime, validEndTime time.Time) string {
	if validStartTime.IsZero() || validEndTime.IsZero() {
		return "Invalid time"
	}
	diff := validEndTime.Sub(validStartTime)
	if diff < 0 {
		return "Ended"
	}
	totalSeconds := int64(diff.Seconds())
	days := totalSeconds / 86400
	seconds := totalSeconds % 60
	minutes := (totalSeconds / 60) % 60
	hours := (totalSeconds / 3600) % 24
	if days > 0 {
		return fmt.Sprintf("%dd %02d:%02d:%02d", days, hours, minutes, seconds)
	}
	return fmt.Sprintf("%02d:%02d:%02d", hours, minutes, seconds)
}

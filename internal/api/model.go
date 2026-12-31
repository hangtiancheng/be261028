package api

import (
	"strings"

	"github.com/hangtiancheng/be261028/internal/types"
)

// These pricing and eligibility models are shared by the activity and trade services.

// MarketProductEntity identifies the product to quote. Without an explicit activity
// ID, the activity is resolved from the source, channel and goods ID.
type MarketProductEntity struct {
	ActivityId *int64 `json:"activityId,omitempty"`
	UserId     string `json:"userId"`
	GoodsId    string `json:"goodsId"`
	Source     string `json:"source"`
	Channel    string `json:"channel"`
}

type SkuVO struct {
	GoodsId       string      `json:"goodsId"`
	GoodsName     string      `json:"goodsName"`
	OriginalPrice types.Money `json:"originalPrice"`
}

type GroupBuyDiscount struct {
	DiscountName       string               `json:"discountName"`
	DiscountDesc       string               `json:"discountDesc"`
	DiscountType       types.DiscountType   `json:"discountType"`
	DiscountMethod     types.DiscountMethod `json:"discountMethod"`
	DiscountExpression string               `json:"discountExpression"`
	TagId              string               `json:"tagId"`
}

type GroupBuyActivityDiscountVO struct {
	Revision         int64             `json:"revision"`
	ActivityRow      int64             `json:"activityRow"`
	ActivityId       int64             `json:"activityId"`
	ActivityName     string            `json:"activityName"`
	Source           string            `json:"source"`
	Channel          string            `json:"channel"`
	GoodsId          string            `json:"goodsId"`
	GroupBuyDiscount *GroupBuyDiscount `json:"groupBuyDiscount"`
	GroupType        int               `json:"groupType"`
	TakeLimitCount   int               `json:"takeLimitCount"`
	Target           int               `json:"target"`
	ValidTime        int               `json:"validTime"`
	Status           int               `json:"status"`
	StartTime        types.JSONTime    `json:"startTime"`
	EndTime          types.JSONTime    `json:"endTime"`
	TagId            string            `json:"tagId"`
	TagScope         string            `json:"tagScope"`
}

// IsVisible reports whether the activity is visible to users outside its crowd tag.
func (v *GroupBuyActivityDiscountVO) IsVisible() bool {
	if types.IsBlank(v.TagScope) {
		return true
	}
	return !hasTagScopeSegment(v.TagScope, "1")
}

// IsEnable reports whether users outside the crowd tag may participate.
func (v *GroupBuyActivityDiscountVO) IsEnable() bool {
	if types.IsBlank(v.TagScope) {
		return true
	}
	return !hasTagScopeSegment(v.TagScope, "2")
}

// hasTagScopeSegment reports whether the comma-separated tagScope contains the
// given segment.
func hasTagScopeSegment(tagScope, segment string) bool {
	for s := range strings.SplitSeq(tagScope, ",") {
		if strings.TrimSpace(s) == segment {
			return true
		}
	}
	return false
}

type TrialBalanceEntity struct {
	GoodsId                    string                      `json:"goodsId"`
	GoodsName                  string                      `json:"goodsName"`
	OriginalPrice              types.Money                 `json:"originalPrice"`
	DeductionPrice             types.Money                 `json:"deductionPrice"`
	PayPrice                   types.Money                 `json:"payPrice"`
	TargetCount                int                         `json:"targetCount"`
	StartTime                  types.JSONTime              `json:"startTime"`
	EndTime                    types.JSONTime              `json:"endTime"`
	IsVisible                  bool                        `json:"isVisible"`
	IsEnable                   bool                        `json:"isEnable"`
	GroupBuyActivityDiscountVO *GroupBuyActivityDiscountVO `json:"groupBuyActivityDiscountVO"`
}

type TeamStatisticVO struct {
	AllTeamCount         int `json:"allTeamCount"`
	AllTeamCompleteCount int `json:"allTeamCompleteCount"`
	AllTeamUserCount     int `json:"allTeamUserCount"`
}

type UserGroupBuyOrderDetailEntity struct {
	LockedPrice    *types.Money   `json:"lockedPrice,omitempty"`
	Paid           bool           `json:"paid,omitempty"`
	UserId         string         `json:"userId"`
	TeamId         string         `json:"teamId"`
	ActivityId     int64          `json:"activityId"`
	TargetCount    int            `json:"targetCount"`
	CompleteCount  int            `json:"completeCount"`
	LockCount      int            `json:"lockCount"`
	ValidStartTime types.JSONTime `json:"validStartTime"`
	ValidEndTime   types.JSONTime `json:"validEndTime"`
	OutTradeNo     string         `json:"outTradeNo"`
}

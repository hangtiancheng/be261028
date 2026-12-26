// Package activity implements activity administration, pricing, and crowd eligibility.
package activity

import (
	"time"

	"github.com/hangtiancheng/be261028/internal/types"
	"github.com/shopspring/decimal"
)

type SCSkuActivityVO struct {
	Revision, ActivityRow int64
	Source                string
	Channel               string
	ActivityId            int64
	GoodsId               string
}

// ActivityManageEntity contains an activity and its related discount and SKU.
type ActivityManageEntity struct {
	ActivityId     int64
	ActivityName   string
	DiscountId     string
	GroupType      int
	TakeLimitCount int
	Target         int
	ValidTime      int
	Status         int
	StartTime      time.Time
	EndTime        time.Time
	DiscountInfo   *DiscountInfo
	SkuInfo        *SkuInfo
	CreateTime     time.Time
	UpdateTime     time.Time
}

type DiscountInfo struct {
	DiscountId         string
	DiscountName       string
	DiscountDesc       string
	DiscountType       int
	DiscountMethod     types.DiscountMethod
	DiscountExpression string
	TagId              string
}

type SkuInfo struct {
	GoodsId       string
	GoodsName     string
	Source        string
	Channel       string
	OriginalPrice decimal.Decimal
}

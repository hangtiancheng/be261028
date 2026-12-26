package api

import (
	"github.com/hangtiancheng/be261028/internal/types"
)

// ActivityManageRequestDTO describes an activity and its required discount and SKU.
type ActivityManageRequestDTO struct {
	ActivityId     int64          `json:"activityId"`
	ActivityName   string         `json:"activityName"`
	DiscountId     string         `json:"discountId"`
	GroupType      int            `json:"groupType"`
	TakeLimitCount int            `json:"takeLimitCount"`
	Target         int            `json:"target"`
	ValidTime      int            `json:"validTime"`
	Status         int            `json:"status"`
	StartTime      types.JSONTime `json:"startTime"`
	EndTime        types.JSONTime `json:"endTime"`
	DiscountInfo   *DiscountInfo  `json:"discountInfo,omitempty"`
	SkuInfo        *SkuInfo       `json:"skuInfo,omitempty"`
}

type DiscountInfo struct {
	DiscountId         string               `json:"discountId"`
	DiscountName       string               `json:"discountName"`
	DiscountDesc       string               `json:"discountDesc"`
	DiscountType       int                  `json:"discountType"`
	DiscountMethod     types.DiscountMethod `json:"discountMethod"`
	DiscountExpression string               `json:"discountExpression"`
	TagId              string               `json:"tagId"`
}

type SkuInfo struct {
	GoodsId       string      `json:"goodsId"`
	GoodsName     string      `json:"goodsName"`
	Source        string      `json:"source"`
	Channel       string      `json:"channel"`
	OriginalPrice types.Money `json:"originalPrice"`
}

// ActivityManageResponseDTO reports the saved activity and operation outcome.
type ActivityManageResponseDTO struct {
	ActivityId     int64          `json:"activityId"`
	ActivityName   string         `json:"activityName"`
	DiscountId     string         `json:"discountId"`
	GroupType      int            `json:"groupType"`
	TakeLimitCount int            `json:"takeLimitCount"`
	Target         int            `json:"target"`
	ValidTime      int            `json:"validTime"`
	Status         int            `json:"status"`
	StartTime      types.JSONTime `json:"startTime"`
	EndTime        types.JSONTime `json:"endTime"`
	CreateTime     types.JSONTime `json:"createTime"`
	UpdateTime     types.JSONTime `json:"updateTime"`
	DiscountInfo   *DiscountInfo  `json:"discountInfo,omitempty"`
	SkuInfo        *SkuInfo       `json:"skuInfo,omitempty"`
	Success        bool           `json:"success"`
	ErrorMessage   string         `json:"errorMessage,omitempty"`
}

package api

import (
	"github.com/hangtiancheng/be261028/internal/types"
)

type NotifyConfigVO struct {
	NotifyType types.NotifyType `json:"notifyType"`
	NotifyUrl  string           `json:"notifyUrl,omitempty"`
}

type LockMarketPayOrderRequestDTO struct {
	UserId         string          `json:"userId"`
	TeamId         string          `json:"teamId"`
	ActivityId     int64           `json:"activityId"`
	GoodsId        string          `json:"goodsId"`
	Source         string          `json:"source"`
	Channel        string          `json:"channel"`
	OutTradeNo     string          `json:"outTradeNo"`
	NotifyConfigVO *NotifyConfigVO `json:"notifyConfigVO"`
}

type LockMarketPayOrderResponseDTO struct {
	TeamId           string      `json:"teamId"`
	OrderId          string      `json:"orderId"`
	OriginalPrice    types.Money `json:"originalPrice"`
	DeductionPrice   types.Money `json:"deductionPrice"`
	PayPrice         types.Money `json:"payPrice"`
	TradeOrderStatus int         `json:"tradeOrderStatus"`
}

type SettlementMarketPayOrderRequestDTO struct {
	Source       string         `json:"source"`
	Channel      string         `json:"channel"`
	UserId       string         `json:"userId"`
	OutTradeNo   string         `json:"outTradeNo"`
	OutTradeTime types.JSONTime `json:"outTradeTime"`
}

type SettlementMarketPayOrderResponseDTO struct {
	UserId     string `json:"userId"`
	TeamId     string `json:"teamId"`
	ActivityId int64  `json:"activityId"`
	OutTradeNo string `json:"outTradeNo"`
}

type RefundMarketPayOrderRequestDTO struct {
	UserId     string `json:"userId"`
	OutTradeNo string `json:"outTradeNo"`
	Source     string `json:"source"`
	Channel    string `json:"channel"`
}

type RefundMarketPayOrderResponseDTO struct {
	UserId  string `json:"userId"`
	OrderId string `json:"orderId"`
	TeamId  string `json:"teamId"`
	Code    string `json:"code"`
	Info    string `json:"info"`
}

// NotifyRequestDTO is the payload sent to HTTP callback endpoints.
type NotifyRequestDTO struct {
	Result         string   `json:"result"`
	TeamId         string   `json:"teamId"`
	OutTradeNoList []string `json:"outTradeNoList"`
}

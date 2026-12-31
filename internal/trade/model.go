// Package trade handles order locking, settlement, refunds and notification tasks.
package trade

import (
	"time"

	"github.com/hangtiancheng/be261028/internal/types"
	"github.com/shopspring/decimal"
)

type NotifyConfigVO struct {
	NotifyType types.NotifyType
	NotifyUrl  string
}

type UserEntity struct {
	UserId string
}

// MarketPayOrderEntity includes the activity ID needed for repeat settlement replies.
type MarketPayOrderEntity struct {
	Source, Channel, GoodsId string
	CreatedAt                time.Time
	TeamId                   string
	OrderId                  string
	ActivityId               int64
	OriginalPrice            decimal.Decimal
	DeductionPrice           decimal.Decimal
	PayPrice                 decimal.Decimal
	TradeOrderStatus         types.TradeOrderStatus
}

type GroupBuyActivityEntity struct {
	ActivityId     int64
	ActivityName   string
	DiscountId     string
	GroupType      int
	TakeLimitCount int
	Target         int
	ValidTime      int
	Status         types.ActivityStatus
	StartTime      time.Time
	EndTime        time.Time
	TagId          string
	TagScope       string
}

type GroupBuyTeamEntity struct {
	TeamId         string
	ActivityId     int64
	TargetCount    int
	CompleteCount  int
	LockCount      int
	Status         types.GroupBuyOrderStatus
	ValidStartTime time.Time
	ValidEndTime   time.Time
	NotifyUrl      string
	NotifyConfigVO *NotifyConfigVO
}

// NotifyTaskEntity represents a callback task whose status is tracked by row ID.
type NotifyTaskEntity struct {
	Id            int64
	TeamId        string
	NotifyType    types.NotifyType
	KafkaTopic    string
	NotifyUrl     string
	NotifyCount   int
	ParameterJson string
}

func (n *NotifyTaskEntity) LockKey() string {
	return "be261028_notify_job_lock_key_" + n.TeamId
}

type PayActivityEntity struct {
	ActivityRow, Revision int64
	TeamId                string
	ActivityId            int64
	ActivityName          string
	StartTime             time.Time
	EndTime               time.Time
	ValidTime             int
	TargetCount           int
}

type PayDiscountEntity struct {
	Source         string
	Channel        string
	GoodsId        string
	GoodsName      string
	OriginalPrice  decimal.Decimal
	DeductionPrice decimal.Decimal
	PayPrice       decimal.Decimal
	OutTradeNo     string
	NotifyConfigVO *NotifyConfigVO
}

type GroupBuyOrderAggregate struct {
	UserEntity         *UserEntity
	PayActivityEntity  *PayActivityEntity
	PayDiscountEntity  *PayDiscountEntity
	UserTakeOrderCount int
}

type TradePaySuccessEntity struct {
	Source       string
	Channel      string
	UserId       string
	OutTradeNo   string
	OutTradeTime time.Time
}

type TradePaySettlementEntity struct {
	Source     string
	Channel    string
	UserId     string
	TeamId     string
	ActivityId int64
	OutTradeNo string
}

type GroupBuyTeamSettlementAggregate struct {
	UserEntity            *UserEntity
	GroupBuyTeamEntity    *GroupBuyTeamEntity
	TradePaySuccessEntity *TradePaySuccessEntity
}

type TradeLockRuleCommandEntity struct {
	UserId     string
	ActivityId int64
	TeamId     string
}

type TradeLockRuleFilterBackEntity struct {
	UserTakeOrderCount int
}

type TradeSettlementRuleCommandEntity struct {
	Source       string
	Channel      string
	UserId       string
	OutTradeNo   string
	OutTradeTime time.Time
}

// TradeSettlementRuleFilterBackEntity carries the inputs for settlement.
// AlreadySettled identifies a repeat callback that can return success immediately.
type TradeSettlementRuleFilterBackEntity struct {
	TeamId         string
	ActivityId     int64
	TargetCount    int
	CompleteCount  int
	LockCount      int
	Status         types.GroupBuyOrderStatus
	ValidStartTime time.Time
	ValidEndTime   time.Time
	NotifyConfigVO *NotifyConfigVO
	AlreadySettled bool
}

type TradeRefundCommandEntity struct {
	UserId     string
	OutTradeNo string
	Source     string
	Channel    string
}

type TradeRefundBehaviorEntity struct {
	UserId   string
	OrderId  string
	TeamId   string
	Behavior types.RefundBehavior
}

// TeamRefundSuccess describes a committed refund and capacity change.
type TeamRefundSuccess struct {
	Type       string `json:"type"`
	UserId     string `json:"userId"`
	TeamId     string `json:"teamId"`
	ActivityId int64  `json:"activityId"`
	OrderId    string `json:"orderId"`
}

// TeamSuccessMessage is the Kafka and HTTP notification payload for a formed team.
type TeamSuccessMessage struct {
	Result         string   `json:"result"`
	TeamId         string   `json:"teamId"`
	OutTradeNoList []string `json:"outTradeNoList"`
}

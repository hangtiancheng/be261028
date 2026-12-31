package types

import "fmt"

type ActivityStatus int

const (
	ActivityStatusCreate    ActivityStatus = 0 // created
	ActivityStatusEffective ActivityStatus = 1 // effective
	ActivityStatusOverdue   ActivityStatus = 2 // overdue
	ActivityStatusAbandoned ActivityStatus = 3 // abandoned
)

func (s ActivityStatus) Info() string {
	switch s {
	case ActivityStatusCreate:
		return "Created"
	case ActivityStatusEffective:
		return "Effective"
	case ActivityStatusOverdue:
		return "Overdue"
	case ActivityStatusAbandoned:
		return "Abandoned"
	}
	return "Unknown"
}

// ActivityStatusOf maps a stored code to an activity status.
func ActivityStatusOf(code int) ActivityStatus {
	switch ActivityStatus(code) {
	case ActivityStatusCreate, ActivityStatusEffective, ActivityStatusOverdue, ActivityStatusAbandoned:
		return ActivityStatus(code)
	}
	return ActivityStatusCreate
}

type GroupBuyOrderStatus int

const (
	GroupBuyOrderProgress GroupBuyOrderStatus = 0 // in progress
	GroupBuyOrderComplete GroupBuyOrderStatus = 1 // complete
	GroupBuyOrderFail     GroupBuyOrderStatus = 2 // failed
	// GroupBuyOrderCompleteWithRefund is stored as status 3 and treated as a formed team in domain decisions.
	GroupBuyOrderCompleteWithRefund GroupBuyOrderStatus = 3
)

func (s GroupBuyOrderStatus) Info() string {
	switch s {
	case GroupBuyOrderProgress:
		return "In progress"
	case GroupBuyOrderComplete, GroupBuyOrderCompleteWithRefund:
		return "Completed"
	case GroupBuyOrderFail:
		return "Failed"
	}
	return "Unknown"
}

// GroupBuyOrderStatusOf maps a raw db code to a GroupBuyOrderStatus. Code 3
// (completed with refund) is normalised to Complete; unknown codes fall back to
// Progress.
func GroupBuyOrderStatusOf(code int) GroupBuyOrderStatus {
	switch GroupBuyOrderStatus(code) {
	case GroupBuyOrderProgress:
		return GroupBuyOrderProgress
	case GroupBuyOrderComplete, GroupBuyOrderCompleteWithRefund:
		return GroupBuyOrderComplete
	case GroupBuyOrderFail:
		return GroupBuyOrderFail
	}
	return GroupBuyOrderProgress
}

type TradeOrderStatus int

const (
	TradeOrderCreate   TradeOrderStatus = 0 // initial create / locked
	TradeOrderComplete TradeOrderStatus = 1 // consumption complete
	TradeOrderClose    TradeOrderStatus = 2 // closed by timeout or refund
)

func (s TradeOrderStatus) Info() string {
	switch s {
	case TradeOrderCreate:
		return "Created"
	case TradeOrderComplete:
		return "Completed"
	case TradeOrderClose:
		return "Closed"
	}
	return "Created"
}

// TradeOrderStatusOf maps a stored order status to its domain value.
func TradeOrderStatusOf(code int) TradeOrderStatus {
	switch TradeOrderStatus(code) {
	case TradeOrderCreate, TradeOrderComplete, TradeOrderClose:
		return TradeOrderStatus(code)
	}
	return TradeOrderCreate
}

// NotifyType selects HTTP callbacks or Kafka delivery.
type NotifyType string

const (
	NotifyTypeHTTP  NotifyType = "HTTP"
	NotifyTypeKafka NotifyType = "KAFKA"
)

func (t NotifyType) Info() string {
	switch t {
	case NotifyTypeHTTP:
		return "HTTP callback"
	case NotifyTypeKafka:
		return "Kafka notification"
	}
	return ""
}

// NotifyTaskResult records the outcome of a notification attempt.
type NotifyTaskResult string

const (
	NotifyTaskSuccess NotifyTaskResult = "success"
	NotifyTaskError   NotifyTaskResult = "error"
	NotifyTaskPending NotifyTaskResult = ""
)

type DiscountType int

const (
	DiscountTypeBase DiscountType = 0 // base discount
	DiscountTypeTag  DiscountType = 1 // crowd tag
)

func (d DiscountType) Info() string {
	switch d {
	case DiscountTypeBase:
		return "Base discount"
	case DiscountTypeTag:
		return "Crowd tag"
	}
	return "Unknown"
}

// DiscountTypeOf maps a raw code, defaulting to Base for unknown values.
func DiscountTypeOf(code int) DiscountType {
	switch DiscountType(code) {
	case DiscountTypeBase, DiscountTypeTag:
		return DiscountType(code)
	}
	return DiscountTypeBase
}

type TaskNotifyCategory string

const (
	TaskNotifyTradeSettlement                  TaskNotifyCategory = "trade_settlement"
	TaskNotifyTradeRefundUnpaidOrder           TaskNotifyCategory = "unpaid_order_refund"
	TaskNotifyTradeRefundPaidOrderInOpenTeam   TaskNotifyCategory = "paid_order_refund_open_team"
	TaskNotifyTradeRefundPaidOrderInFormedTeam TaskNotifyCategory = "paid_order_refund_formed_team"
)

func (c TaskNotifyCategory) Info() string {
	switch c {
	case TaskNotifyTradeSettlement:
		return "Trade settlement"
	case TaskNotifyTradeRefundUnpaidOrder:
		return "Trade refund - unpaid, team not formed"
	case TaskNotifyTradeRefundPaidOrderInOpenTeam:
		return "Trade refund - paid, team not formed"
	case TaskNotifyTradeRefundPaidOrderInFormedTeam:
		return "Trade refund - paid, team formed"
	}
	return ""
}

type RefundBehavior string

const (
	RefundBehaviorSuccess RefundBehavior = "success"
	RefundBehaviorRepeat  RefundBehavior = "repeat"
	RefundBehaviorFail    RefundBehavior = "fail"
)

func (b RefundBehavior) Info() string {
	switch b {
	case RefundBehaviorSuccess:
		return "Success"
	case RefundBehaviorRepeat:
		return "Repeat"
	case RefundBehaviorFail:
		return "Fail"
	}
	return ""
}

type RefundType string

const (
	RefundTypeUnpaidUnlock RefundType = "unpaid_unlock"
	RefundTypePaidUnformed RefundType = "paid_unformed"
	RefundTypePaidFormed   RefundType = "paid_formed"
)

func (r RefundType) Info() string {
	switch r {
	case RefundTypeUnpaidUnlock:
		return "Unpaid, team not formed"
	case RefundTypePaidUnformed:
		return "Paid, team not formed"
	case RefundTypePaidFormed:
		return "Paid, team formed"
	}
	return ""
}

func (r RefundType) Matches(team GroupBuyOrderStatus, order TradeOrderStatus) bool {
	switch r {
	case RefundTypeUnpaidUnlock:
		return team == GroupBuyOrderProgress && order == TradeOrderCreate
	case RefundTypePaidUnformed:
		return team == GroupBuyOrderProgress && order == TradeOrderComplete
	case RefundTypePaidFormed:
		// Both "complete" and "complete with refund" are handled this way.
		return (team == GroupBuyOrderComplete || team == GroupBuyOrderCompleteWithRefund) && order == TradeOrderComplete
	}
	return false
}

// GetRefundStrategy selects a refund type for the team and order statuses.
func GetRefundStrategy(team GroupBuyOrderStatus, order TradeOrderStatus) (RefundType, error) {
	for _, rt := range [...]RefundType{RefundTypeUnpaidUnlock, RefundTypePaidUnformed, RefundTypePaidFormed} {
		if rt.Matches(team, order) {
			return rt, nil
		}
	}
	return "", fmt.Errorf("unsupported refund status combination: groupBuyOrderStatus=%d, tradeOrderStatus=%d", team, order)
}

// GetRefundTypeByCode validates the refund type received in a Kafka event.
func GetRefundTypeByCode(code string) (RefundType, error) {
	switch RefundType(code) {
	case RefundTypeUnpaidUnlock, RefundTypePaidUnformed, RefundTypePaidFormed:
		return RefundType(code), nil
	}
	return "", fmt.Errorf("unknown refund type enum value: %s", code)
}

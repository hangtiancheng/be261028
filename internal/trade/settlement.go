package trade

import (
	"context"
	"log"

	"github.com/hangtiancheng/be261028/internal/types"
)

type settlementDynamicContext struct {
	marketPayOrderEntity *MarketPayOrderEntity
	groupBuyTeamEntity   *GroupBuyTeamEntity
}

// settlementFilter is one link of the settlement rule chain.
type settlementFilter func(ctx context.Context, cmd *TradeSettlementRuleCommandEntity, dc *settlementDynamicContext) (*TradeSettlementRuleFilterBackEntity, error)

// SettlementRuleChain checks channel access, order status and the team payment window.
type SettlementRuleChain struct {
	repo *TradeRepository
}

// NewSettlementRuleChain wires the chain.
func NewSettlementRuleChain(repo *TradeRepository) *SettlementRuleChain {
	return &SettlementRuleChain{repo: repo}
}

// Apply runs the chain.
func (c *SettlementRuleChain) Apply(ctx context.Context, cmd *TradeSettlementRuleCommandEntity) (*TradeSettlementRuleFilterBackEntity, error) {
	dc := &settlementDynamicContext{}
	for _, f := range []settlementFilter{c.scRule, c.outTradeNoRule, c.settableRule, c.endRule} {
		back, err := f(ctx, cmd, dc)
		if err != nil {
			return nil, err
		}
		if back != nil {
			return back, nil
		}
	}
	return nil, nil
}

func (c *SettlementRuleChain) scRule(ctx context.Context, cmd *TradeSettlementRuleCommandEntity, dc *settlementDynamicContext) (*TradeSettlementRuleFilterBackEntity, error) {
	log.Printf("[trade] settlement rule filter - SC channel blacklist check userId:%s outTradeNo:%s", cmd.UserId, cmd.OutTradeNo)
	if c.repo.IsSCBlackIntercept(cmd.Source, cmd.Channel) {
		log.Printf("[trade] intercepted by SC channel blacklist source:%s channel:%s", cmd.Source, cmd.Channel)
		return nil, types.NewAppError(types.ResponseE0105)
	}
	return nil, nil
}

// outTradeNoRule loads the order and returns success immediately for a duplicate settlement.
func (c *SettlementRuleChain) outTradeNoRule(ctx context.Context, cmd *TradeSettlementRuleCommandEntity, dc *settlementDynamicContext) (*TradeSettlementRuleFilterBackEntity, error) {
	log.Printf("[trade] settlement rule filter - outTradeNo check userId:%s outTradeNo:%s", cmd.UserId, cmd.OutTradeNo)
	order, err := c.repo.QueryMarketPayOrderEntityByOutTradeNo(ctx, cmd.UserId, cmd.OutTradeNo)
	if err != nil {
		return nil, err
	}
	if order == nil || order.Source != cmd.Source || order.Channel != cmd.Channel || order.TradeOrderStatus == types.TradeOrderClose {
		log.Printf("[trade] unknown outTradeNo or already refunded, settlement skipped userId:%s outTradeNo:%s", cmd.UserId, cmd.OutTradeNo)
		return nil, types.NewAppError(types.ResponseE0104)
	}
	if order.TradeOrderStatus == types.TradeOrderComplete {
		log.Printf("[trade] outTradeNo already settled, returning idempotently userId:%s outTradeNo:%s teamId:%s", cmd.UserId, cmd.OutTradeNo, order.TeamId)
		return &TradeSettlementRuleFilterBackEntity{
			TeamId:         order.TeamId,
			ActivityId:     order.ActivityId,
			AlreadySettled: true,
		}, nil
	}
	dc.marketPayOrderEntity = order
	return nil, nil
}

// settableRule checks that payment occurred within the team window.
func (c *SettlementRuleChain) settableRule(ctx context.Context, cmd *TradeSettlementRuleCommandEntity, dc *settlementDynamicContext) (*TradeSettlementRuleFilterBackEntity, error) {
	log.Printf("[trade] settlement rule filter - valid-time check userId:%s outTradeNo:%s", cmd.UserId, cmd.OutTradeNo)
	team, err := c.repo.QueryGroupBuyTeamByTeamId(ctx, dc.marketPayOrderEntity.TeamId)
	if err != nil {
		return nil, err
	}
	// The external trade time (when the user finished paying) must fall within the
	// group-buy validity window.
	if cmd.OutTradeTime.Before(team.ValidStartTime) || cmd.OutTradeTime.Before(dc.marketPayOrderEntity.CreatedAt) || cmd.OutTradeTime.After(types.Now()) || !cmd.OutTradeTime.Before(team.ValidEndTime) {
		log.Printf("[trade] order trade time is outside the group-buy validity window")
		return nil, types.NewAppError(types.ResponseE0106)
	}
	dc.groupBuyTeamEntity = team
	return nil, nil
}

func (c *SettlementRuleChain) endRule(ctx context.Context, cmd *TradeSettlementRuleCommandEntity, dc *settlementDynamicContext) (*TradeSettlementRuleFilterBackEntity, error) {
	log.Printf("[trade] settlement rule filter - end node userId:%s outTradeNo:%s", cmd.UserId, cmd.OutTradeNo)
	team := dc.groupBuyTeamEntity
	return &TradeSettlementRuleFilterBackEntity{
		TeamId:         team.TeamId,
		ActivityId:     team.ActivityId,
		TargetCount:    team.TargetCount,
		CompleteCount:  team.CompleteCount,
		LockCount:      team.LockCount,
		Status:         team.Status,
		ValidStartTime: team.ValidStartTime,
		ValidEndTime:   team.ValidEndTime,
		NotifyConfigVO: team.NotifyConfigVO,
	}, nil
}

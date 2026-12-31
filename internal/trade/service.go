package trade

import (
	"context"
	"log"
)

type TradeLockOrderService struct {
	repo      *TradeRepository
	lockChain *LockRuleChain
}

// NewTradeLockOrderService wires the service.
func NewTradeLockOrderService(repo *TradeRepository, lockChain *LockRuleChain) *TradeLockOrderService {
	return &TradeLockOrderService{repo: repo, lockChain: lockChain}
}

func (s *TradeLockOrderService) QueryNoPayMarketPayOrderByOutTradeNo(ctx context.Context, userId, outTradeNo string) (*MarketPayOrderEntity, error) {
	log.Printf("[trade] lock order - query unpaid marketing order userId:%s outTradeNo:%s", userId, outTradeNo)
	return s.repo.QueryMarketPayOrderEntityByOutTradeNo(ctx, userId, outTradeNo)
}

func (s *TradeLockOrderService) LockMarketPayOrder(ctx context.Context, user *UserEntity, payActivity *PayActivityEntity, payDiscount *PayDiscountEntity) (*MarketPayOrderEntity, error) {
	log.Printf("[trade] lock order - locking marketing discount pay order userId:%s activityId:%d goodsId:%s", user.UserId, payActivity.ActivityId, payDiscount.GoodsId)
	back, err := s.lockChain.Apply(ctx, &TradeLockRuleCommandEntity{
		UserId:     user.UserId,
		ActivityId: payActivity.ActivityId,
		TeamId:     payActivity.TeamId,
	})
	if err != nil {
		return nil, err
	}
	agg := &GroupBuyOrderAggregate{
		UserEntity:         user,
		PayActivityEntity:  payActivity,
		PayDiscountEntity:  payDiscount,
		UserTakeOrderCount: back.UserTakeOrderCount,
	}
	return s.repo.LockMarketPayOrder(ctx, agg)
}

type TradeSettlementOrderService struct {
	repo            *TradeRepository
	settlementChain *SettlementRuleChain
	task            *TradeTaskService
}

// NewTradeSettlementOrderService wires the service.
func NewTradeSettlementOrderService(repo *TradeRepository, chain *SettlementRuleChain, task *TradeTaskService) *TradeSettlementOrderService {
	return &TradeSettlementOrderService{repo: repo, settlementChain: chain, task: task}
}

func (s *TradeSettlementOrderService) SettlementMarketPayOrder(ctx context.Context, paySuccess *TradePaySuccessEntity) (*TradePaySettlementEntity, error) {
	log.Printf("[trade] settlement - settling pay order userId:%s outTradeNo:%s", paySuccess.UserId, paySuccess.OutTradeNo)
	// 1. Settlement rule filtering.
	back, err := s.settlementChain.Apply(ctx, &TradeSettlementRuleCommandEntity{
		Source:       paySuccess.Source,
		Channel:      paySuccess.Channel,
		UserId:       paySuccess.UserId,
		OutTradeNo:   paySuccess.OutTradeNo,
		OutTradeTime: paySuccess.OutTradeTime,
	})
	if err != nil {
		return nil, err
	}
	// Repeated settlements return the original result.
	if back.AlreadySettled {
		return &TradePaySettlementEntity{
			Source:     paySuccess.Source,
			Channel:    paySuccess.Channel,
			UserId:     paySuccess.UserId,
			TeamId:     back.TeamId,
			ActivityId: back.ActivityId,
			OutTradeNo: paySuccess.OutTradeNo,
		}, nil
	}
	// 2. Query team info.
	team := &GroupBuyTeamEntity{
		TeamId:         back.TeamId,
		ActivityId:     back.ActivityId,
		TargetCount:    back.TargetCount,
		CompleteCount:  back.CompleteCount,
		LockCount:      back.LockCount,
		Status:         back.Status,
		ValidStartTime: back.ValidStartTime,
		ValidEndTime:   back.ValidEndTime,
		NotifyConfigVO: back.NotifyConfigVO,
	}
	// 3. Build the aggregate.
	agg := &GroupBuyTeamSettlementAggregate{
		UserEntity:            &UserEntity{UserId: paySuccess.UserId},
		GroupBuyTeamEntity:    team,
		TradePaySuccessEntity: paySuccess,
	}
	// 4. Group-buy trade settlement.
	notifyTask, err := s.repo.SettlementMarketPayOrder(ctx, agg)
	if err != nil {
		return nil, err
	}
	s.task.Dispatch(notifyTask)
	// 5. Return the settlement result.
	return &TradePaySettlementEntity{
		Source:     paySuccess.Source,
		Channel:    paySuccess.Channel,
		UserId:     paySuccess.UserId,
		TeamId:     team.TeamId,
		ActivityId: team.ActivityId,
		OutTradeNo: paySuccess.OutTradeNo,
	}, nil
}

type TradeRefundOrderService struct {
	repo *TradeRepository
	task *TradeTaskService
}

func NewTradeRefundOrderService(repo *TradeRepository, task *TradeTaskService) *TradeRefundOrderService {
	return &TradeRefundOrderService{repo: repo, task: task}
}

func (s *TradeRefundOrderService) RefundOrder(ctx context.Context, cmd *TradeRefundCommandEntity) (*TradeRefundBehaviorEntity, error) {
	result, task, err := s.repo.RefundOrder(ctx, cmd)
	if err == nil {
		s.task.Dispatch(task)
	}
	return result, err
}

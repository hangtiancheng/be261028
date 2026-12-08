package trade

import (
	"context"
	"fmt"
	"log"

	"github.com/hangtiancheng/be261028/internal/types"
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

func (s *TradeLockOrderService) QueryGroupBuyProgress(ctx context.Context, teamId string) (*GroupBuyProgressVO, error) {
	log.Printf("[trade] lock order - query group-buy progress teamId:%s", teamId)
	return s.repo.QueryGroupBuyProgress(ctx, teamId)
}

// LockMarketPayOrder checks the lock rules, persists the order, and releases reserved stock on failure.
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
	entity, err := s.repo.LockMarketPayOrder(ctx, agg)
	if err != nil {
		// Record the failed-occupancy recovery.
		if recErr := s.repo.RecoveryTeamStock(ctx, back.RecoveryTeamStockKey, payActivity.ValidTime); recErr != nil {
			log.Printf("[trade] lock order - failed to restore team stock key:%s err:%v", back.RecoveryTeamStockKey, recErr)
		}
		return nil, err
	}
	return entity, nil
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
	// 5. Team callback handling (async; a scheduled job compensates for failures).
	if notifyTask != nil {
		task := s.task
		asyncExec(func() {
			result, err := task.ExecNotifyJobTask(context.Background(), notifyTask)
			if err != nil {
				log.Printf("[trade] settlement - notify team-completion callback failed result:%v err:%v", result, err)
				return
			}
			log.Printf("[trade] settlement - notify team-completion callback result:%v", result)
		})
	}
	// 6. Return the settlement result.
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
	refundChain *RefundRuleChain
	strategies  map[types.RefundType]RefundOrderStrategy
}

// NewTradeRefundOrderService wires the service.
func NewTradeRefundOrderService(refundChain *RefundRuleChain, strategies map[types.RefundType]RefundOrderStrategy) *TradeRefundOrderService {
	return &TradeRefundOrderService{refundChain: refundChain, strategies: strategies}
}

func (s *TradeRefundOrderService) RefundOrder(ctx context.Context, cmd *TradeRefundCommandEntity) (*TradeRefundBehaviorEntity, error) {
	log.Printf("[trade] reverse flow - refund userId:%s outTradeNo:%s", cmd.UserId, cmd.OutTradeNo)
	return s.refundChain.Apply(ctx, cmd)
}

// RestoreTeamLockStock handles Kafka refund events using the matching refund strategy.
func (s *TradeRefundOrderService) RestoreTeamLockStock(ctx context.Context, msg *TeamRefundSuccess) error {
	log.Printf("[trade] reverse flow - restoring lock stock userId:%s activityId:%d teamId:%s", msg.UserId, msg.ActivityId, msg.TeamId)
	refundType, err := types.GetRefundTypeByCode(msg.Type)
	if err != nil {
		return err
	}
	strategy := s.strategies[refundType]
	if strategy == nil {
		return fmt.Errorf("no refund strategy registered: %s", refundType)
	}
	return strategy.ReverseStock(ctx, msg)
}

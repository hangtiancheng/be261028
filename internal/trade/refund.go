package trade

import (
	"context"
	"fmt"
	"log"

	"github.com/hangtiancheng/be261028/internal/types"
)

// RefundOrderStrategy handles refunds and stock recovery for one refund type.
type RefundOrderStrategy interface {
	RefundOrder(ctx context.Context, order *TradeRefundOrderEntity) error
	ReverseStock(ctx context.Context, msg *TeamRefundSuccess) error
}

type baseRefundStrategy struct {
	repo *TradeRepository
	task *TradeTaskService
}

// sendRefundNotifyMessage dispatches a refund notification asynchronously.
func (b *baseRefundStrategy) sendRefundNotifyMessage(notifyTask *NotifyTaskEntity, refundType string) {
	if notifyTask == nil {
		return
	}
	asyncExec(func() {
		result, err := b.task.ExecNotifyJobTask(context.Background(), notifyTask)
		if err != nil {
			log.Printf("[trade] refund callback notify failed (%s) result:%v err:%v", refundType, result, err)
			return
		}
		log.Printf("[trade] refund callback notify (%s) result:%v", refundType, result)
	})
}

func (b *baseRefundStrategy) doReverseStock(ctx context.Context, msg *TeamRefundSuccess, refundType string) error {
	log.Printf("[trade] refund; restoring lock stock - %s userId:%s activityId:%d teamId:%s", refundType, msg.UserId, msg.ActivityId, msg.TeamId)
	recoveryTeamStockKey := GenerateRecoveryTeamStockKey(msg.ActivityId, msg.TeamId)
	return b.repo.RestoreRefundedTeamStock(ctx, recoveryTeamStockKey, msg.OrderId)
}

type RefundUnpaidOrderStrategy struct{ baseRefundStrategy }

// RefundOrder decrements the lock count and records the refund notify task.
func (s *RefundUnpaidOrderStrategy) RefundOrder(ctx context.Context, order *TradeRefundOrderEntity) error {
	log.Printf("[trade] refund; unpaid, team not formed userId:%s teamId:%s orderId:%s", order.UserId, order.TeamId, order.OrderId)
	notifyTask, err := s.repo.RefundUnpaidOrder(ctx, BuildRefundUnpaidOrderAggregate(order, -1))
	if err != nil {
		return err
	}
	s.sendRefundNotifyMessage(notifyTask, "unpaid, team not formed")
	return nil
}

// ReverseStock restores the lock stock (there was a lock record to recover).
func (s *RefundUnpaidOrderStrategy) ReverseStock(ctx context.Context, msg *TeamRefundSuccess) error {
	return s.doReverseStock(ctx, msg, "unpaid, team not formed, but a lock record exists; restoring lock stock")
}

type RefundPaidOrderInOpenTeamStrategy struct{ baseRefundStrategy }

// RefundOrder decrements lock and complete counts and records the refund notify task.
func (s *RefundPaidOrderInOpenTeamStrategy) RefundOrder(ctx context.Context, order *TradeRefundOrderEntity) error {
	log.Printf("[trade] refund; paid, team not formed userId:%s teamId:%s orderId:%s", order.UserId, order.TeamId, order.OrderId)
	notifyTask, err := s.repo.RefundPaidOrderInOpenTeam(ctx, BuildRefundPaidOrderInOpenTeamAggregate(order, -1, -1))
	if err != nil {
		return err
	}
	s.sendRefundNotifyMessage(notifyTask, "paid, team not formed")
	return nil
}

// ReverseStock restores the lock stock.
func (s *RefundPaidOrderInOpenTeamStrategy) ReverseStock(ctx context.Context, msg *TeamRefundSuccess) error {
	return s.doReverseStock(ctx, msg, "paid, team not formed, but a lock record exists; restoring lock stock")
}

type RefundPaidOrderInFormedTeamStrategy struct{ baseRefundStrategy }

// RefundOrder refunds a formed-team member; the last member failing the team marks
// the team failed, otherwise it stays complete-with-refund.
func (s *RefundPaidOrderInFormedTeamStrategy) RefundOrder(ctx context.Context, order *TradeRefundOrderEntity) error {
	log.Printf("[trade] refund; paid, team formed userId:%s teamId:%s orderId:%s", order.UserId, order.TeamId, order.OrderId)
	team, err := s.repo.QueryGroupBuyTeamByTeamId(ctx, order.TeamId)
	if err != nil {
		return err
	}
	// If the last member also refunds, mark the team failed.
	teamStatus := types.GroupBuyOrderComplete
	if team.CompleteCount == 1 {
		teamStatus = types.GroupBuyOrderFail
	}
	notifyTask, err := s.repo.RefundPaidOrderInFormedTeam(ctx, BuildRefundPaidOrderInFormedTeamAggregate(order, -1, -1, teamStatus))
	if err != nil {
		return err
	}
	s.sendRefundNotifyMessage(notifyTask, "paid, team formed")
	return nil
}

// ReverseStock is a no-op for formed teams (the team window has ended).
func (s *RefundPaidOrderInFormedTeamStrategy) ReverseStock(ctx context.Context, msg *TeamRefundSuccess) error {
	log.Printf("[trade] refund; paid, team formed; team window ended, no lock stock to restore userId:%s activityId:%d teamId:%s", msg.UserId, msg.ActivityId, msg.TeamId)
	return nil
}

// NewRefundStrategies registers handlers by refund type.
func NewRefundStrategies(repo *TradeRepository, task *TradeTaskService) map[types.RefundType]RefundOrderStrategy {
	base := baseRefundStrategy{repo: repo, task: task}
	return map[types.RefundType]RefundOrderStrategy{
		types.RefundTypeUnpaidUnlock: &RefundUnpaidOrderStrategy{base},
		types.RefundTypePaidUnformed: &RefundPaidOrderInOpenTeamStrategy{base},
		types.RefundTypePaidFormed:   &RefundPaidOrderInFormedTeamStrategy{base},
	}
}

// ---- refund rule chain ----

type refundDynamicContext struct {
	marketPayOrderEntity *MarketPayOrderEntity
	groupBuyTeamEntity   *GroupBuyTeamEntity
}

// refundFilter is one link of the refund rule chain. A non-nil behavior entity
// terminates the chain.
type refundFilter func(ctx context.Context, cmd *TradeRefundCommandEntity, dc *refundDynamicContext) (*TradeRefundBehaviorEntity, error)

// RefundRuleChain loads the order, checks for duplicates and dispatches the refund.
type RefundRuleChain struct {
	repo       *TradeRepository
	strategies map[types.RefundType]RefundOrderStrategy
}

// NewRefundRuleChain wires the chain.
func NewRefundRuleChain(repo *TradeRepository, strategies map[types.RefundType]RefundOrderStrategy) *RefundRuleChain {
	return &RefundRuleChain{repo: repo, strategies: strategies}
}

// Apply runs the chain.
func (c *RefundRuleChain) Apply(ctx context.Context, cmd *TradeRefundCommandEntity) (*TradeRefundBehaviorEntity, error) {
	dc := &refundDynamicContext{}
	for _, f := range []refundFilter{c.dataNode, c.uniqueRefundNode, c.refundOrderNode} {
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

// dataNode loads the order and its team before the duplicate-refund check.
func (c *RefundRuleChain) dataNode(ctx context.Context, cmd *TradeRefundCommandEntity, dc *refundDynamicContext) (*TradeRefundBehaviorEntity, error) {
	log.Printf("[trade] reverse flow - refund, data load node userId:%s outTradeNo:%s", cmd.UserId, cmd.OutTradeNo)
	order, err := c.repo.QueryMarketPayOrderEntityByOutTradeNo(ctx, cmd.UserId, cmd.OutTradeNo)
	if err != nil {
		return nil, err
	}
	if order == nil {
		log.Printf("[trade] unknown outTradeNo or already refunded, cannot refund userId:%s outTradeNo:%s", cmd.UserId, cmd.OutTradeNo)
		return nil, types.NewAppError(types.ResponseE0104)
	}
	team, err := c.repo.QueryGroupBuyTeamByTeamId(ctx, order.TeamId)
	if err != nil {
		return nil, err
	}
	dc.marketPayOrderEntity = order
	dc.groupBuyTeamEntity = team
	return nil, nil
}

// uniqueRefundNode returns the idempotent result for an already-refunded order.
func (c *RefundRuleChain) uniqueRefundNode(ctx context.Context, cmd *TradeRefundCommandEntity, dc *refundDynamicContext) (*TradeRefundBehaviorEntity, error) {
	log.Printf("[trade] reverse flow - refund, duplicate refund check userId:%s outTradeNo:%s", cmd.UserId, cmd.OutTradeNo)
	order := dc.marketPayOrderEntity
	if order.TradeOrderStatus == types.TradeOrderClose {
		log.Printf("[trade] reverse flow - refund (idempotent, duplicate) userId:%s outTradeNo:%s", cmd.UserId, cmd.OutTradeNo)
		return &TradeRefundBehaviorEntity{
			UserId:   cmd.UserId,
			OrderId:  order.OrderId,
			TeamId:   order.TeamId,
			Behavior: types.RefundBehaviorRepeat,
		}, nil
	}
	return nil, nil
}

// refundOrderNode selects a strategy from the team and order statuses.
func (c *RefundRuleChain) refundOrderNode(ctx context.Context, cmd *TradeRefundCommandEntity, dc *refundDynamicContext) (*TradeRefundBehaviorEntity, error) {
	log.Printf("[trade] reverse flow - refund, strategy dispatch userId:%s outTradeNo:%s", cmd.UserId, cmd.OutTradeNo)
	order := dc.marketPayOrderEntity
	team := dc.groupBuyTeamEntity
	refundType, err := types.GetRefundStrategy(team.Status, order.TradeOrderStatus)
	if err != nil {
		return nil, err
	}
	strategy := c.strategies[refundType]
	if strategy == nil {
		return nil, fmt.Errorf("no refund strategy registered: %s", refundType)
	}
	if err := strategy.RefundOrder(ctx, &TradeRefundOrderEntity{
		UserId:     cmd.UserId,
		OrderId:    order.OrderId,
		TeamId:     order.TeamId,
		ActivityId: team.ActivityId,
	}); err != nil {
		return nil, err
	}
	return &TradeRefundBehaviorEntity{
		UserId:   cmd.UserId,
		OrderId:  order.OrderId,
		TeamId:   order.TeamId,
		Behavior: types.RefundBehaviorSuccess,
	}, nil
}

// asyncExec starts a background task and logs recovered panics.
func asyncExec(fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[trade] async task panic: %v", r)
			}
		}()
		fn()
	}()
}

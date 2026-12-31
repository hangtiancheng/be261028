package trade

import (
	"context"
	"log"

	"github.com/hangtiancheng/be261028/internal/types"
)

type lockDynamicContext struct {
	groupBuyActivity   *GroupBuyActivityEntity
	userTakeOrderCount int
}

// lockFilter is one link of the lock rule chain. Returning a non-nil back entity
// terminates the chain; returning (nil, nil) continues to the next filter.
type lockFilter func(ctx context.Context, cmd *TradeLockRuleCommandEntity, dc *lockDynamicContext) (*TradeLockRuleFilterBackEntity, error)

// LockRuleChain checks activity availability, participation limits before the transactional capacity check.
type LockRuleChain struct {
	repo *TradeRepository
}

// NewLockRuleChain wires the chain.
func NewLockRuleChain(repo *TradeRepository) *LockRuleChain {
	return &LockRuleChain{repo: repo}
}

// Apply runs the chain.
func (c *LockRuleChain) Apply(ctx context.Context, cmd *TradeLockRuleCommandEntity) (*TradeLockRuleFilterBackEntity, error) {
	dc := &lockDynamicContext{}
	for _, f := range []lockFilter{c.activityUsability, c.userTakeLimit} {
		back, err := f(ctx, cmd, dc)
		if err != nil {
			return nil, err
		}
		if back != nil {
			return back, nil
		}
	}

	return &TradeLockRuleFilterBackEntity{UserTakeOrderCount: dc.userTakeOrderCount}, nil
}

// activityUsability checks the activity status and time window.
func (c *LockRuleChain) activityUsability(ctx context.Context, cmd *TradeLockRuleCommandEntity, dc *lockDynamicContext) (*TradeLockRuleFilterBackEntity, error) {
	log.Printf("[trade] lock rule filter - activity usability check userId:%s activityId:%d", cmd.UserId, cmd.ActivityId)
	activity, err := c.repo.QueryGroupBuyActivityEntityByActivityId(ctx, cmd.ActivityId)
	if err != nil {
		return nil, err
	}
	if activity.Status != types.ActivityStatusEffective {
		log.Printf("[trade] activity usability check failed, not in effective status activityId:%d", cmd.ActivityId)
		return nil, types.NewAppError(types.ResponseE0101)
	}
	now := types.Now()
	if now.Before(activity.StartTime) || !now.Before(activity.EndTime) {
		log.Printf("[trade] activity usability check failed, outside the join time window activityId:%d", cmd.ActivityId)
		return nil, types.NewAppError(types.ResponseE0102)
	}
	dc.groupBuyActivity = activity
	return nil, nil
}

func (c *LockRuleChain) userTakeLimit(ctx context.Context, cmd *TradeLockRuleCommandEntity, dc *lockDynamicContext) (*TradeLockRuleFilterBackEntity, error) {
	log.Printf("[trade] lock rule filter - user take-limit check userId:%s activityId:%d", cmd.UserId, cmd.ActivityId)
	activity := dc.groupBuyActivity
	count, err := c.repo.QueryOrderCountByActivityId(ctx, cmd.ActivityId, cmd.UserId)
	if err != nil {
		return nil, err
	}
	if count >= activity.TakeLimitCount {
		log.Printf("[trade] user take-limit check failed, participation limit reached activityId:%d", cmd.ActivityId)
		return nil, types.NewAppError(types.ResponseE0103)
	}
	dc.userTakeOrderCount = count
	return nil, nil
}

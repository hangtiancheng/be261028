package dao

import (
	"context"
	"time"

	"github.com/hangtiancheng/be261028/internal/types"
	"github.com/shopspring/decimal"

	"gorm.io/gorm"
)

// ---- group_buy_order ----

// InsertGroupBuyOrder creates a team in the in-progress state.
func (d *DAO) InsertGroupBuyOrder(ctx context.Context, tx *gorm.DB, o *GroupBuyOrder) error {
	o.Status = 0
	return checkAffected(tx.WithContext(ctx).Create(o), 1)
}

// UpdateAddLockCount reserves one slot if the team has room.
func (d *DAO) UpdateAddLockCount(ctx context.Context, tx *gorm.DB, teamId string, activityId int64, source, channel string, now time.Time) (int64, error) {
	res := tx.WithContext(ctx).Model(&GroupBuyOrder{}).
		Where("team_id=? AND activity_id=? AND source=? AND channel=? AND status=0 AND lock_count>0 AND lock_count < target_count AND valid_start_time<=? AND valid_end_time>?", teamId, activityId, source, channel, now, now).
		Updates(map[string]any{
			"lock_count":  gorm.Expr("lock_count + 1"),
			"update_time": gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}

func (d *DAO) UpdateAddCompleteCount(ctx context.Context, tx *gorm.DB, teamId string) (int64, error) {
	res := tx.WithContext(ctx).Model(&GroupBuyOrder{}).
		Where("team_id = ? AND status=0 AND complete_count < lock_count", teamId).
		Updates(map[string]any{
			"complete_count": gorm.Expr("complete_count + 1"),
			"update_time":    gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}

func (d *DAO) MarkTeamFormed(ctx context.Context, tx *gorm.DB, teamId string) (int64, error) {
	res := tx.WithContext(ctx).Model(&GroupBuyOrder{}).
		Where("team_id = ? AND status = 0", teamId).
		Updates(map[string]any{
			"status":      1,
			"update_time": gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}

func (d *DAO) QueryGroupBuyTeamByTeamId(ctx context.Context, tx *gorm.DB, teamId string) (*GroupBuyOrder, error) {
	var o GroupBuyOrder
	err := tx.WithContext(ctx).
		Select("team_id, activity_id, target_count, complete_count, lock_count, status, valid_start_time, valid_end_time, notify_type, notify_url").
		Where("team_id = ?", teamId).
		Take(&o).Error
	if err != nil {
		return nil, recordNotFound(err)
	}
	return &o, nil
}

// TeamStats aggregates in MySQL so historical teams never fill the application heap.
type TeamStats struct {
	Total  int
	Formed int
	Paid   int
}

func (d *DAO) TeamStatistics(ctx context.Context, tx *gorm.DB, activityID int64) (TeamStats, error) {
	var stats TeamStats
	err := tx.WithContext(ctx).Model(&GroupBuyOrder{}).
		Select("COUNT(*) AS total, COALESCE(SUM(status IN (1,3)),0) AS formed, COALESCE(SUM(complete_count),0) AS paid").
		Where("activity_id=?", activityID).Scan(&stats).Error
	return stats, err
}

// ReleaseUnpaidTeamSlot decrements the reserved slot count for an open team.
func (d *DAO) ReleaseUnpaidTeamSlot(ctx context.Context, tx *gorm.DB, teamId string, lockCountDelta int) (int64, error) {
	res := tx.WithContext(ctx).Model(&GroupBuyOrder{}).
		Where("team_id = ? AND status = 0", teamId).
		Updates(map[string]any{
			"lock_count":  gorm.Expr("lock_count + ?", lockCountDelta),
			"update_time": gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}

// ReleasePaidSlotInOpenTeam decrements both the reserved and paid counts.
func (d *DAO) ReleasePaidSlotInOpenTeam(ctx context.Context, tx *gorm.DB, teamId string, lockCountDelta, completeCountDelta int) (int64, error) {
	res := tx.WithContext(ctx).Model(&GroupBuyOrder{}).
		Where("team_id = ? AND status = 0", teamId).
		Updates(map[string]any{
			"lock_count":     gorm.Expr("lock_count + ?", lockCountDelta),
			"complete_count": gorm.Expr("complete_count + ?", completeCountDelta),
			"update_time":    gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}

// RecordRefundInFormedTeam updates the counts and marks the team complete with refunds.
func (d *DAO) RecordRefundInFormedTeam(ctx context.Context, tx *gorm.DB, teamId string, lockCountDelta, completeCountDelta int) (int64, error) {
	res := tx.WithContext(ctx).Model(&GroupBuyOrder{}).
		Where("team_id = ? AND (status = 1 OR status = 3) AND complete_count > 1", teamId).
		Updates(map[string]any{
			"lock_count":     gorm.Expr("lock_count + ?", lockCountDelta),
			"complete_count": gorm.Expr("complete_count + ?", completeCountDelta),
			"status":         3,
			"update_time":    gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}

// FailTeamAfterRefund marks the team failed when its last paid member refunds.
func (d *DAO) FailTeamAfterRefund(ctx context.Context, tx *gorm.DB, teamId string, lockCountDelta, completeCountDelta int) (int64, error) {
	res := tx.WithContext(ctx).Model(&GroupBuyOrder{}).
		Where("team_id = ? AND (status = 1 OR status = 3) AND complete_count = 1", teamId).
		Updates(map[string]any{
			"lock_count":     gorm.Expr("lock_count + ?", lockCountDelta),
			"complete_count": gorm.Expr("complete_count + ?", completeCountDelta),
			"status":         2,
			"update_time":    gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}

// ---- group_buy_order_list ----

func (d *DAO) InsertGroupBuyOrderList(ctx context.Context, tx *gorm.DB, o *GroupBuyOrderList) error {
	return checkAffected(tx.WithContext(ctx).Create(o), 1)
}

func (d *DAO) QueryGroupBuyOrderRecordByOutTradeNo(ctx context.Context, tx *gorm.DB, userId, outTradeNo string) (*GroupBuyOrderList, error) {
	var o GroupBuyOrderList
	err := tx.WithContext(ctx).
		Select("create_time, user_id, team_id, order_id, activity_id, start_time, end_time, goods_id, source, channel, original_price, deduction_price, pay_price, status").
		Where("out_trade_no = ? AND user_id = ?", outTradeNo, userId).
		Take(&o).Error
	if err != nil {
		return nil, recordNotFound(err)
	}
	return &o, nil
}

func (d *DAO) QueryOrderCountByActivityId(ctx context.Context, tx *gorm.DB, userId string, activityId int64) (int, error) {
	var count int64
	err := tx.WithContext(ctx).Model(&GroupBuyOrderList{}).
		Where("user_id = ? AND activity_id = ?", userId, activityId).
		Count(&count).Error
	if err != nil {
		return 0, err
	}
	return int(count), nil
}

// MarkOrderPaid transitions a locked order to paid exactly once.
func (d *DAO) MarkOrderPaid(ctx context.Context, tx *gorm.DB, userId, outTradeNo string, outTradeTime time.Time) (int64, error) {
	res := tx.WithContext(ctx).Model(&GroupBuyOrderList{}).
		Where("out_trade_no = ? AND user_id = ? AND status = 0", outTradeNo, userId).
		Updates(map[string]any{
			"status":         1,
			"out_trade_time": outTradeTime,
			"update_time":    gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}

func (d *DAO) QueryGroupBuyCompleteOrderOutTradeNoListByTeamId(ctx context.Context, tx *gorm.DB, teamId string) ([]string, error) {
	var list []string
	err := tx.WithContext(ctx).Model(&GroupBuyOrderList{}).
		Where("team_id = ? AND status = 1", teamId).
		Pluck("out_trade_no", &list).Error
	return list, err
}

// TeamPreview contains order details only for the requesting member.
type TeamPreview struct {
	GroupBuyOrder `gorm:"embedded"`
	UserId        string          `gorm:"column:user_id"`
	OutTradeNo    string          `gorm:"column:out_trade_no"`
	OrderStatus   int             `gorm:"column:order_status"`
	LockedPrice   decimal.Decimal `gorm:"column:locked_price"`
}

// TeamPreviews filters before limiting. Owners can resume payment even on a full team.
// The latest active member represents each public team, excluding teams already joined.
func (d *DAO) TeamPreviews(ctx context.Context, tx *gorm.DB, activityID int64, user string, owner bool, limit int) ([]TeamPreview, error) {
	if limit <= 0 {
		return nil, nil
	}
	var list []TeamPreview
	now := types.Now()
	query := tx.WithContext(ctx).Table("group_buy_order t").
		Joins("JOIN group_buy_order_list m ON m.team_id=t.team_id AND m.status IN (0,1)").
		Where("t.activity_id=? AND t.status=0 AND t.valid_start_time<=? AND t.valid_end_time>?", activityID, now, now)
	fields := "t.team_id,t.activity_id,t.target_count,t.complete_count,t.lock_count,t.valid_start_time,t.valid_end_time,m.user_id"
	if owner {
		query = query.Select(fields+",m.out_trade_no,m.status AS order_status,m.pay_price AS locked_price").Where("m.user_id=?", user)
	} else {
		query = query.Select(fields).
			Joins("JOIN sc_sku_activity sc ON sc.activity_id=t.activity_id AND sc.source=t.source AND sc.channel=t.channel").
			Where("t.lock_count<t.target_count AND t.lock_count>0").
			Where("NOT EXISTS (SELECT 1 FROM group_buy_order_list mine WHERE mine.team_id=t.team_id AND mine.user_id=? AND mine.status IN (0,1))", user).
			Where("m.id=(SELECT MAX(last_member.id) FROM group_buy_order_list last_member WHERE last_member.team_id=t.team_id AND last_member.status IN (0,1))")
	}
	err := query.Order("m.id DESC").Limit(limit).Scan(&list).Error
	return list, err
}

// CloseUnpaidOrder closes a pending order during a refund.
func (d *DAO) CloseUnpaidOrder(ctx context.Context, tx *gorm.DB, userId, orderId string) (int64, error) {
	return d.closeOrderForRefund(ctx, tx, userId, orderId, 0)
}

// ClosePaidOrder closes a paid order during a refund.
func (d *DAO) ClosePaidOrder(ctx context.Context, tx *gorm.DB, userId, orderId string) (int64, error) {
	return d.closeOrderForRefund(ctx, tx, userId, orderId, 1)
}

func (d *DAO) closeOrderForRefund(ctx context.Context, tx *gorm.DB, userId, orderId string, fromStatus int) (int64, error) {
	res := tx.WithContext(ctx).Model(&GroupBuyOrderList{}).
		Where("user_id = ? AND order_id = ? AND status = ?", userId, orderId, fromStatus).
		Updates(map[string]any{
			"status":      2,
			"update_time": gorm.Expr("now()"),
		})
	return res.RowsAffected, res.Error
}

// Each team can have multiple notification tasks. Update each task by its own ID.

// InsertNotifyTask saves a task and returns its ID.
func (d *DAO) InsertNotifyTask(ctx context.Context, tx *gorm.DB, t *NotifyTask) (int64, error) {
	if err := tx.WithContext(ctx).Create(t).Error; err != nil {
		return 0, err
	}
	return t.Id, nil
}

// QueryUnExecutedNotifyTaskList returns tasks that are pending or due for retry.
func (d *DAO) QueryUnExecutedNotifyTaskList(ctx context.Context, tx *gorm.DB, limit int) ([]*NotifyTask, error) {
	if limit <= 0 {
		limit = 50
	}
	var list []*NotifyTask
	err := tx.WithContext(ctx).
		Where("notify_status IN ?", []int{0, 2}).Order("update_time,id").
		Limit(limit).
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	return list, nil
}

// PendingAttempt rejects stale work picked up by another process.
func (d *DAO) PendingAttempt(ctx context.Context, tx *gorm.DB, id int64, attempt int) (bool, error) {
	var count int64
	err := tx.WithContext(ctx).Model(&NotifyTask{}).Where("id=? AND notify_count=? AND notify_status IN (0,2)", id, attempt).Count(&count).Error
	return count == 1, err
}

func (d *DAO) FinishAttempt(ctx context.Context, tx *gorm.DB, id int64, attempt, status int) error {
	res := tx.WithContext(ctx).Model(&NotifyTask{}).Where("id=? AND notify_count=? AND notify_status IN (0,2)", id, attempt).Updates(map[string]any{
		"notify_count": attempt + 1, "notify_status": status, "update_time": gorm.Expr("now()"),
	})
	return checkAffected(res, 1)
}

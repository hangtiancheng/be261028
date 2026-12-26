package trade

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/hangtiancheng/be261028/internal/dao"
	"github.com/hangtiancheng/be261028/internal/infra/dcc"
	"github.com/hangtiancheng/be261028/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// TradeRepository persists orders, authoritative team capacity and notification tasks.
type TradeRepository struct {
	db  *gorm.DB
	dao *dao.DAO

	dcc              *dcc.DCC
	topicTeamSuccess string
	topicTeamRefund  string
}

// NewTradeRepository wires persistence and the configured Kafka topics.
func NewTradeRepository(db *gorm.DB, d *dao.DAO, dc *dcc.DCC, topicTeamSuccess, topicTeamRefund string) *TradeRepository {
	return &TradeRepository{db: db, dao: d, dcc: dc, topicTeamSuccess: topicTeamSuccess, topicTeamRefund: topicTeamRefund}
}

func (r *TradeRepository) QueryMarketPayOrderEntityByOutTradeNo(ctx context.Context, userId, outTradeNo string) (*MarketPayOrderEntity, error) {
	po, err := r.dao.QueryGroupBuyOrderRecordByOutTradeNo(ctx, r.db, userId, outTradeNo)
	if errors.Is(err, dao.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &MarketPayOrderEntity{
		Source: po.Source, Channel: po.Channel, GoodsId: po.GoodsId, CreatedAt: po.CreateTime, TeamId: po.TeamId,
		OrderId:          po.OrderId,
		ActivityId:       po.ActivityId,
		OriginalPrice:    po.OriginalPrice,
		DeductionPrice:   po.DeductionPrice,
		PayPrice:         po.PayPrice,
		TradeOrderStatus: types.TradeOrderStatusOf(po.Status),
	}, nil
}

// LockMarketPayOrder writes the team and order in one transaction.
func (r *TradeRepository) LockMarketPayOrder(ctx context.Context, agg *GroupBuyOrderAggregate) (*MarketPayOrderEntity, error) {
	user := agg.UserEntity
	payActivity := agg.PayActivityEntity
	payDiscount := agg.PayDiscountEntity
	notifyConfig := payDiscount.NotifyConfigVO
	userTakeOrderCount := agg.UserTakeOrderCount

	tx := r.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}
	defer tx.Rollback() //nolint:errcheck

	// A shared lock prevents an edit or deletion between verifying the quote and commit.
	var current dao.GroupBuyActivity
	err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("id=? AND activity_id=? AND revision=? AND status=1", payActivity.ActivityRow, payActivity.ActivityId, payActivity.Revision).Take(&current).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, types.NewAppError(types.ResponseE0101)
	}
	if err != nil {
		return nil, err
	}
	currentDate := types.Now().Truncate(time.Second)
	if current.ValidTime <= 0 || current.ValidTime > int((1<<63-1)/time.Minute) {
		return nil, types.NewAppError(types.ResponseIllegalParam)
	}
	if currentDate.Before(current.StartTime) || !currentDate.Before(current.EndTime) {
		return nil, types.NewAppError(types.ResponseE0102)
	}
	teamId := payActivity.TeamId
	if types.IsBlank(teamId) {
		// First-time team creation: generate a teamId and insert the group-buy order.
		teamId = randomNumeric(8)
		validEndTime := currentDate.Add(time.Duration(current.ValidTime) * time.Minute)
		if validEndTime.After(current.EndTime) {
			validEndTime = current.EndTime
		}
		order := &dao.GroupBuyOrder{
			TeamId:         teamId,
			ActivityId:     payActivity.ActivityId,
			Source:         payDiscount.Source,
			Channel:        payDiscount.Channel,
			OriginalPrice:  payDiscount.OriginalPrice,
			DeductionPrice: payDiscount.DeductionPrice,
			PayPrice:       payDiscount.PayPrice,
			TargetCount:    payActivity.TargetCount,
			CompleteCount:  0,
			LockCount:      1,
			ValidStartTime: currentDate,
			ValidEndTime:   validEndTime,
			NotifyType:     notifyConfig.NotifyType,
			NotifyUrl:      nullStringIfHTTP(notifyConfig.NotifyType, notifyConfig.NotifyUrl),
		}
		err := r.dao.InsertGroupBuyOrder(ctx, tx, order)
		if err != nil && dao.IsDuplicateKey(err) {
			// Retry once with a new team ID if the generated ID collides.
			log.Printf("[trade] team creation teamId collision, regenerating and retrying oldTeamId:%s", teamId)
			teamId = randomNumeric(8)
			order.TeamId = teamId
			err = r.dao.InsertGroupBuyOrder(ctx, tx, order)
		}
		if err != nil {
			return nil, err
		}
	} else {
		// Joining an existing team: bump the lock count by 1; only allowed while not full.
		updated, err := r.dao.UpdateAddLockCount(ctx, tx, teamId, payActivity.ActivityId, payDiscount.Source, payDiscount.Channel, currentDate)
		if err != nil {
			return nil, err
		}
		if updated != 1 {
			return nil, types.NewAppError(types.ResponseE0005)
		}
		// The team update holds its row lock until commit, serializing joins.
		// The row may have been locked by another join until after expiry.
		team, err := r.dao.QueryGroupBuyTeamByTeamId(ctx, tx, teamId)
		if err != nil {
			return nil, err
		}
		currentDate = types.Now().Truncate(time.Second)
		if !currentDate.Before(team.ValidEndTime) || !currentDate.Before(current.EndTime) {
			return nil, types.NewAppError(types.ResponseE0102)
		}
		var members int64
		if err := tx.Model(&dao.GroupBuyOrderList{}).Where("team_id=? AND user_id=? AND status IN (0,1)", teamId, user.UserId).Count(&members).Error; err != nil {
			return nil, err
		}
		if members != 0 {
			return nil, types.NewAppError(types.ResponseIndexException)
		}
	}

	orderId := randomNumeric(12)
	bizId := strconv.FormatInt(payActivity.ActivityId, 10) + types.Underline + user.UserId +
		types.Underline + strconv.Itoa(userTakeOrderCount+1)
	orderList := &dao.GroupBuyOrderList{
		UserId:         user.UserId,
		TeamId:         teamId,
		OrderId:        orderId,
		ActivityId:     payActivity.ActivityId,
		StartTime:      payActivity.StartTime,
		EndTime:        payActivity.EndTime,
		GoodsId:        payDiscount.GoodsId,
		Source:         payDiscount.Source,
		Channel:        payDiscount.Channel,
		OriginalPrice:  payDiscount.OriginalPrice,
		DeductionPrice: payDiscount.DeductionPrice,
		PayPrice:       payDiscount.PayPrice,
		Status:         int(types.TradeOrderCreate),
		OutTradeNo:     payDiscount.OutTradeNo,
		BizId:          bizId, CreateTime: currentDate,
	}
	if err := r.dao.InsertGroupBuyOrderList(ctx, tx, orderList); err != nil {
		if dao.IsDuplicateKey(err) {
			return nil, types.NewAppError(types.ResponseIndexException)
		}
		return nil, err
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}
	return &MarketPayOrderEntity{
		TeamId:           teamId,
		OrderId:          orderId,
		ActivityId:       payActivity.ActivityId,
		OriginalPrice:    payDiscount.OriginalPrice,
		DeductionPrice:   payDiscount.DeductionPrice,
		PayPrice:         payDiscount.PayPrice,
		TradeOrderStatus: types.TradeOrderCreate,
	}, nil
}

// QueryGroupBuyActivityEntityByActivityId returns the activity settings used for locking.
func (r *TradeRepository) QueryGroupBuyActivityEntityByActivityId(ctx context.Context, activityId int64) (*GroupBuyActivityEntity, error) {
	po, err := r.dao.QueryGroupBuyActivityByActivityId(ctx, r.db, activityId)
	if errors.Is(err, dao.ErrNotFound) {
		return nil, fmt.Errorf("group-buy activity not found: %d", activityId)
	}
	if err != nil {
		return nil, err
	}
	return &GroupBuyActivityEntity{
		ActivityId:     po.ActivityId,
		ActivityName:   po.ActivityName,
		DiscountId:     po.DiscountId,
		GroupType:      po.GroupType,
		TakeLimitCount: po.TakeLimitCount,
		Target:         po.Target,
		ValidTime:      po.ValidTime,
		Status:         types.ActivityStatusOf(po.Status),
		StartTime:      po.StartTime,
		EndTime:        po.EndTime,
		TagId:          po.TagId.String,
		TagScope:       po.TagScope.String,
	}, nil
}

func (r *TradeRepository) QueryOrderCountByActivityId(ctx context.Context, activityId int64, userId string) (int, error) {
	return r.dao.QueryOrderCountByActivityId(ctx, r.db, userId, activityId)
}

// QueryGroupBuyTeamByTeamId loads team state and its notification configuration.
func (r *TradeRepository) QueryGroupBuyTeamByTeamId(ctx context.Context, teamId string) (*GroupBuyTeamEntity, error) {
	po, err := r.dao.QueryGroupBuyTeamByTeamId(ctx, r.db, teamId)
	if errors.Is(err, dao.ErrNotFound) {
		return nil, fmt.Errorf("group-buy team not found: %s", teamId)
	}
	if err != nil {
		return nil, err
	}
	return &GroupBuyTeamEntity{
		TeamId:         po.TeamId,
		ActivityId:     po.ActivityId,
		TargetCount:    po.TargetCount,
		CompleteCount:  po.CompleteCount,
		LockCount:      po.LockCount,
		Status:         types.GroupBuyOrderStatusOf(po.Status),
		ValidStartTime: po.ValidStartTime,
		ValidEndTime:   po.ValidEndTime,
		NotifyUrl:      po.NotifyUrl.String,
		NotifyConfigVO: &NotifyConfigVO{
			NotifyType: po.NotifyType,
			NotifyUrl:  po.NotifyUrl.String,
		},
	}, nil
}

// SettlementMarketPayOrder records payment and creates a notification task if the team forms.
func (r *TradeRepository) SettlementMarketPayOrder(ctx context.Context, agg *GroupBuyTeamSettlementAggregate) (*NotifyTaskEntity, error) {
	user := agg.UserEntity
	team := agg.GroupBuyTeamEntity
	notifyConfig := team.NotifyConfigVO
	paySuccess := agg.TradePaySuccessEntity

	tx := r.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}
	defer tx.Rollback() //nolint:errcheck

	// 1. Mark the order-detail row complete.
	cnt, err := r.dao.MarkOrderPaid(ctx, tx, user.UserId, paySuccess.OutTradeNo, paySuccess.OutTradeTime)
	if err != nil {
		return nil, err
	}
	if cnt != 1 {
		po, err := r.dao.QueryGroupBuyOrderRecordByOutTradeNo(ctx, tx, user.UserId, paySuccess.OutTradeNo)
		if err != nil {
			return nil, err
		}
		if po.Status == int(types.TradeOrderComplete) {
			return nil, nil
		}
		return nil, types.NewAppError(types.ResponseE0104)
	}

	// 2. Increment the team's complete count.
	cnt, err = r.dao.UpdateAddCompleteCount(ctx, tx, team.TeamId)
	if err != nil {
		return nil, err
	}
	if cnt != 1 {
		return nil, types.NewAppError(types.ResponseUpdateZero)
	}

	// Read the updated counts inside the transaction so concurrent settlements see consistent progress.
	current, err := r.dao.QueryGroupBuyTeamByTeamId(ctx, tx, team.TeamId)
	if err != nil {
		return nil, err
	}
	var notifyTaskEntity *NotifyTaskEntity
	if current.Status == int(types.GroupBuyOrderProgress) && current.CompleteCount >= current.TargetCount {
		cnt, err = r.dao.MarkTeamFormed(ctx, tx, team.TeamId)
		if err != nil {
			return nil, err
		}
		if cnt != 1 {
			return nil, types.NewAppError(types.ResponseUpdateZero)
		}
		outTradeNoList, err := r.dao.QueryGroupBuyCompleteOrderOutTradeNoListByTeamId(ctx, tx, team.TeamId)
		if err != nil {
			return nil, err
		}
		parameterJson, err := json.Marshal(TeamSuccessMessage{
			Result:         "success",
			TeamId:         team.TeamId,
			OutTradeNoList: outTradeNoList,
		})
		if err != nil {
			return nil, err
		}
		notifyTask := &dao.NotifyTask{
			ActivityId:     team.ActivityId,
			TeamId:         team.TeamId,
			NotifyCategory: nullString(string(types.TaskNotifyTradeSettlement)), NotifyType: notifyConfig.NotifyType,
			KafkaTopic:    nullStringIfKafka(notifyConfig.NotifyType, r.topicTeamSuccess),
			NotifyUrl:     nullStringIfHTTP(notifyConfig.NotifyType, notifyConfig.NotifyUrl),
			NotifyCount:   0,
			NotifyStatus:  0,
			ParameterJson: string(parameterJson),
		}
		id, err := r.dao.InsertNotifyTask(ctx, tx, notifyTask)
		if err != nil {
			return nil, err
		}
		notifyTaskEntity = &NotifyTaskEntity{
			Id:            id,
			TeamId:        notifyTask.TeamId,
			NotifyType:    notifyTask.NotifyType,
			KafkaTopic:    notifyTask.KafkaTopic.String,
			NotifyUrl:     notifyTask.NotifyUrl.String,
			NotifyCount:   notifyTask.NotifyCount,
			ParameterJson: notifyTask.ParameterJson,
		}
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}
	return notifyTaskEntity, nil
}

func (r *TradeRepository) IsSCBlackIntercept(source, channel string) bool {
	return r.dcc.IsSCBlackIntercept(source, channel)
}

// QueryUnExecutedNotifyTaskList loads up to 50 pending or retryable tasks.
func (r *TradeRepository) QueryUnExecutedNotifyTaskList(ctx context.Context) ([]*NotifyTaskEntity, error) {
	tasks, err := r.dao.QueryUnExecutedNotifyTaskList(ctx, r.db, 50)
	if err != nil {
		return nil, err
	}
	return toNotifyTaskEntities(tasks), nil
}

func toNotifyTaskEntities(tasks []*dao.NotifyTask) []*NotifyTaskEntity {
	out := make([]*NotifyTaskEntity, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, &NotifyTaskEntity{
			Id:            t.Id,
			TeamId:        t.TeamId,
			NotifyType:    t.NotifyType,
			KafkaTopic:    t.KafkaTopic.String,
			NotifyUrl:     t.NotifyUrl.String,
			NotifyCount:   t.NotifyCount,
			ParameterJson: t.ParameterJson,
		})
	}
	return out
}

// RefundOrder serializes against settlement by locking the detail before the team.
// The counters, terminal state and outbox record commit together.
func (r *TradeRepository) RefundOrder(ctx context.Context, cmd *TradeRefundCommandEntity) (*TradeRefundBehaviorEntity, *NotifyTaskEntity, error) {
	tx := r.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return nil, nil, tx.Error
	}
	defer tx.Rollback()
	locked := func() *gorm.DB { return tx.Clauses(clause.Locking{Strength: "UPDATE"}) }
	order, err := r.dao.QueryGroupBuyOrderRecordByOutTradeNo(ctx, locked(), cmd.UserId, cmd.OutTradeNo)
	if errors.Is(err, dao.ErrNotFound) {
		return nil, nil, types.NewAppError(types.ResponseE0104)
	}
	if err != nil {
		return nil, nil, err
	}
	if order.Source != cmd.Source || order.Channel != cmd.Channel {
		return nil, nil, types.NewAppError(types.ResponseE0104)
	}
	result := &TradeRefundBehaviorEntity{UserId: cmd.UserId, OrderId: order.OrderId, TeamId: order.TeamId, Behavior: types.RefundBehaviorSuccess}
	if order.Status == int(types.TradeOrderClose) {
		result.Behavior = types.RefundBehaviorRepeat
		return result, nil, nil
	}
	team, err := r.dao.QueryGroupBuyTeamByTeamId(ctx, locked(), order.TeamId)
	if err != nil {
		return nil, nil, err
	}
	refundType, err := types.GetRefundStrategy(types.GroupBuyOrderStatus(team.Status), types.TradeOrderStatus(order.Status))
	if err != nil {
		return nil, nil, err
	}
	var category types.TaskNotifyCategory
	var count int64
	if refundType == types.RefundTypeUnpaidUnlock {
		count, err = r.dao.CloseUnpaidOrder(ctx, tx, cmd.UserId, order.OrderId)
	} else {
		count, err = r.dao.ClosePaidOrder(ctx, tx, cmd.UserId, order.OrderId)
	}
	if err != nil {
		return nil, nil, err
	}
	if count != 1 {
		return nil, nil, types.NewAppError(types.ResponseUpdateZero)
	}
	switch refundType {
	case types.RefundTypeUnpaidUnlock:
		category = types.TaskNotifyTradeRefundUnpaidOrder
		count, err = r.dao.ReleaseUnpaidTeamSlot(ctx, tx, order.TeamId, -1)
	case types.RefundTypePaidUnformed:
		category = types.TaskNotifyTradeRefundPaidOrderInOpenTeam
		count, err = r.dao.ReleasePaidSlotInOpenTeam(ctx, tx, order.TeamId, -1, -1)
	case types.RefundTypePaidFormed:
		category = types.TaskNotifyTradeRefundPaidOrderInFormedTeam
		if team.CompleteCount == 1 {
			count, err = r.dao.FailTeamAfterRefund(ctx, tx, order.TeamId, -1, -1)
		} else {
			count, err = r.dao.RecordRefundInFormedTeam(ctx, tx, order.TeamId, -1, -1)
		}
	}
	if err != nil {
		return nil, nil, err
	}
	if count != 1 {
		return nil, nil, types.NewAppError(types.ResponseUpdateZero)
	}
	parameterJson, err := json.Marshal(TeamRefundSuccess{
		Type:       string(refundType),
		UserId:     order.UserId,
		TeamId:     order.TeamId,
		ActivityId: order.ActivityId,
		OrderId:    order.OrderId,
	})
	if err != nil {
		return nil, nil, err
	}
	notifyTask := &dao.NotifyTask{
		ActivityId:     order.ActivityId,
		TeamId:         order.TeamId,
		NotifyCategory: sql.NullString{String: string(category), Valid: true},
		NotifyType:     types.NotifyTypeKafka,
		KafkaTopic:     sql.NullString{String: r.topicTeamRefund, Valid: true},
		NotifyCount:    0,
		NotifyStatus:   0,
		ParameterJson:  string(parameterJson),
	}
	id, err := r.dao.InsertNotifyTask(ctx, tx, notifyTask)
	if err != nil {
		return nil, nil, err
	}
	if err := tx.Commit().Error; err != nil {
		return nil, nil, err
	}
	return result, &NotifyTaskEntity{
		Id:            id,
		TeamId:        notifyTask.TeamId,
		NotifyType:    types.NotifyTypeKafka,
		KafkaTopic:    notifyTask.KafkaTopic.String,
		NotifyCount:   notifyTask.NotifyCount,
		ParameterJson: notifyTask.ParameterJson,
	}, nil
}

// ---- helpers ----

func nullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func nullStringIfKafka(t types.NotifyType, topic string) sql.NullString {
	if t == types.NotifyTypeKafka {
		return nullString(topic)
	}
	return sql.NullString{}
}

func nullStringIfHTTP(t types.NotifyType, url string) sql.NullString {
	if t == types.NotifyTypeHTTP {
		return nullString(url)
	}
	return sql.NullString{}
}

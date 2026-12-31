package activity

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"time"

	"github.com/hangtiancheng/be261028/internal/api"
	"github.com/hangtiancheng/be261028/internal/dao"
	"github.com/hangtiancheng/be261028/internal/infra/dcc"
	"github.com/hangtiancheng/be261028/internal/infra/redisx"
	"github.com/hangtiancheng/be261028/internal/types"
	"gorm.io/gorm"
)

// ActivityRepository reads activity data from MySQL and crowd membership from Redis.
type ActivityRepository struct {
	db    *gorm.DB
	dao   *dao.DAO
	redis *redisx.RedisService
	dcc   *dcc.DCC
}

// NewActivityRepository wires an ActivityRepository.
func NewActivityRepository(db *gorm.DB, d *dao.DAO, redis *redisx.RedisService, dc *dcc.DCC) *ActivityRepository {
	return &ActivityRepository{db: db, dao: d, redis: redis, dcc: dc}
}

// cacheTTL bounds stale reads after changes made directly in MySQL.
const cacheTTL = 30 * time.Minute

// getFromCacheOrDb reads through Redis when caching is enabled. A nil result means the record is absent.
func getFromCacheOrDb[T any](ctx context.Context, r *ActivityRepository, cacheKey string, dbFallback func() (*T, error)) (*T, error) {
	cacheOpen := r.dcc.IsCacheOpenSwitch()
	if cacheOpen {
		var cached T
		found, err := r.redis.GetValue(ctx, cacheKey, &cached)
		if err != nil {
			log.Printf("[activity] cache read failed, falling back to database key:%s err:%v", cacheKey, err)
		} else if found {
			return &cached, nil
		}
	} else {
		log.Printf("[activity] cache bypassed by switch %s", cacheKey)
	}

	dbResult, err := dbFallback()
	if err != nil {
		return nil, err
	}
	if dbResult == nil {
		return nil, nil
	}
	if cacheOpen {
		if err := r.redis.SetValueWithTTL(ctx, cacheKey, dbResult, cacheTTL); err != nil {
			log.Printf("[activity] cache write failed key:%s err:%v", cacheKey, err)
		}
	}
	return dbResult, nil
}

func (r *ActivityRepository) quoteInputs(ctx context.Context, sc *SCSkuActivityVO) (*api.SkuVO, *api.GroupBuyActivityDiscountVO, error) {
	key := fmt.Sprintf("be261028:quote:%d:%d:%d", sc.ActivityId, sc.ActivityRow, sc.Revision)
	b, err := getFromCacheOrDb(ctx, r, key, func() (*dao.ActivityBundle, error) {
		var row dao.ActivityBundle
		err := dao.ActivityBundles(ctx, r.db).Where("a.id=? AND a.revision=? AND a.status=1", sc.ActivityRow, sc.Revision).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return &row, err
	})
	if err != nil || b == nil {
		return nil, nil, err
	}
	activityPO, discountPO, sku := b.Activity, b.Discount, b.SKU
	if activityPO.Id != sc.ActivityRow || activityPO.ActivityId != sc.ActivityId || activityPO.Revision != sc.Revision || activityPO.Status != 1 || discountPO.DiscountId != activityPO.DiscountId || sku.GoodsId != sc.GoodsId || sku.Source != sc.Source || sku.Channel != sc.Channel || !sku.OriginalPrice.IsPositive() {
		return nil, nil, types.NewAppError(types.ResponseE0002)
	}
	return &api.SkuVO{GoodsId: sku.GoodsId, GoodsName: sku.GoodsName, OriginalPrice: types.NewMoney(sku.OriginalPrice)}, &api.GroupBuyActivityDiscountVO{
		ActivityId: activityPO.ActivityId, Revision: sc.Revision, ActivityRow: sc.ActivityRow, Source: sc.Source, Channel: sc.Channel, GoodsId: sc.GoodsId,
		ActivityName: activityPO.ActivityName,
		GroupBuyDiscount: &api.GroupBuyDiscount{
			DiscountName:       discountPO.DiscountName,
			DiscountDesc:       discountPO.DiscountDesc,
			DiscountType:       types.DiscountTypeOf(discountPO.DiscountType),
			DiscountMethod:     discountPO.DiscountMethod,
			DiscountExpression: discountPO.DiscountExpression,
			TagId:              discountPO.TagId.String,
		},
		GroupType:      activityPO.GroupType,
		TakeLimitCount: activityPO.TakeLimitCount,
		Target:         activityPO.Target,
		ValidTime:      activityPO.ValidTime,
		Status:         activityPO.Status,
		StartTime:      types.NewJSONTime(activityPO.StartTime),
		EndTime:        types.NewJSONTime(activityPO.EndTime),
		TagId:          activityPO.TagId.String,
		TagScope:       activityPO.TagScope.String,
	}, nil
}

// QuerySCSkuActivityBySCGoodsId resolves a goods ID within its source and channel.
func (r *ActivityRepository) QuerySCSkuActivityBySCGoodsId(ctx context.Context, source, channel, goodsId string) (*SCSkuActivityVO, error) {
	sc, err := r.dao.QuerySCSkuActivityBySCGoodsId(ctx, r.db, source, channel, goodsId)
	if errors.Is(err, dao.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &SCSkuActivityVO{
		Source: sc.Source, Revision: sc.Revision, ActivityRow: sc.ActivityRow,
		Channel:    sc.Channel,
		ActivityId: sc.ActivityId,
		GoodsId:    sc.GoodsId,
	}, nil
}

// IsTagCrowdRange checks whether the user's membership bit is set.
// Redis treats missing bitmaps and unset bits as zero.
func (r *ActivityRepository) IsTagCrowdRange(ctx context.Context, tagId, userId string) (bool, error) {
	return r.redis.BitSetGet(ctx, tagId, types.CrowdTagOffset(userId))
}

func (r *ActivityRepository) DowngradeSwitch() bool { return r.dcc.IsDowngradeSwitch() }

func (r *ActivityRepository) CutRange(userId string) bool { return r.dcc.IsCutRange(userId) }

func (r *ActivityRepository) IsSCBlackIntercept(source, channel string) bool {
	return r.dcc.IsSCBlackIntercept(source, channel)
}

func (r *ActivityRepository) teamPreviews(ctx context.Context, id int64, user string, owner bool, limit int) ([]*api.UserGroupBuyOrderDetailEntity, error) {
	if limit <= 0 {
		return nil, nil
	}
	candidates := limit
	if !owner {
		candidates *= 2
	}
	rows, err := r.dao.TeamPreviews(ctx, r.db, id, user, owner, candidates)
	if err != nil {
		return nil, err
	}
	if len(rows) > limit {
		rand.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
		rows = rows[:limit]
	}
	result := make([]*api.UserGroupBuyOrderDetailEntity, 0, len(rows))
	for _, row := range rows {
		item := &api.UserGroupBuyOrderDetailEntity{
			UserId: row.UserId, TeamId: row.TeamId, ActivityId: row.ActivityId,
			TargetCount: row.TargetCount, CompleteCount: row.CompleteCount, LockCount: row.LockCount,
			ValidStartTime: types.NewJSONTime(row.ValidStartTime), ValidEndTime: types.NewJSONTime(row.ValidEndTime),
		}
		if owner {
			item.OutTradeNo = row.OutTradeNo
			price := types.NewMoney(row.LockedPrice)
			item.LockedPrice = &price
			item.Paid = row.OrderStatus == int(types.TradeOrderComplete)
		}
		result = append(result, item)
	}
	return result, nil
}

func (r *ActivityRepository) QueryTeamStatisticByActivityId(ctx context.Context, activityId int64) (*api.TeamStatisticVO, error) {
	stats, err := r.dao.TeamStatistics(ctx, r.db, activityId)
	if err != nil {
		return nil, err
	}
	return &api.TeamStatisticVO{AllTeamCount: stats.Total, AllTeamCompleteCount: stats.Formed, AllTeamUserCount: stats.Paid}, nil
}

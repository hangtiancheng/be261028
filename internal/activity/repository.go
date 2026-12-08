package activity

import (
	"context"
	"errors"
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

func (r *ActivityRepository) QueryGroupBuyActivityDiscountVO(ctx context.Context, activityId int64) (*api.GroupBuyActivityDiscountVO, error) {
	activityPO, err := getFromCacheOrDb(ctx, r, (&dao.GroupBuyActivity{}).CacheRedisKey(activityId), func() (*dao.GroupBuyActivity, error) {
		po, err := r.dao.QueryValidGroupBuyActivityId(ctx, r.db, activityId)
		if errors.Is(err, dao.ErrNotFound) {
			return nil, nil
		}
		return po, err
	})
	if err != nil {
		return nil, err
	}
	if activityPO == nil {
		return nil, nil
	}

	discountId := activityPO.DiscountId
	discountPO, err := getFromCacheOrDb(ctx, r, (&dao.GroupBuyDiscount{}).CacheRedisKey(discountId), func() (*dao.GroupBuyDiscount, error) {
		po, err := r.dao.QueryGroupBuyDiscountByDiscountId(ctx, r.db, discountId)
		if errors.Is(err, dao.ErrNotFound) {
			return nil, nil
		}
		return po, err
	})
	if err != nil {
		return nil, err
	}
	if discountPO == nil {
		return nil, nil
	}

	return &api.GroupBuyActivityDiscountVO{
		ActivityId:   activityPO.ActivityId,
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

func (r *ActivityRepository) QuerySkuByGoodsId(ctx context.Context, goodsId string) (*api.SkuVO, error) {
	sku, err := r.dao.QuerySkuByGoodsId(ctx, r.db, goodsId)
	if errors.Is(err, dao.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &api.SkuVO{
		GoodsId:       sku.GoodsId,
		GoodsName:     sku.GoodsName,
		OriginalPrice: types.NewMoney(sku.OriginalPrice),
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
		Source:     sc.Source,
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

func (r *ActivityRepository) QueryInProgressUserGroupBuyOrderDetailListByOwner(ctx context.Context, activityId int64, userId string, ownerCount int) ([]*api.UserGroupBuyOrderDetailEntity, error) {
	briefs, err := r.dao.QueryInProgressOrderDetailListByUserId(ctx, r.db, activityId, userId, ownerCount)
	if err != nil {
		return nil, err
	}
	if len(briefs) == 0 {
		return nil, nil
	}
	teamIds := uniqueTeamIds(briefs)
	orders, err := r.dao.QueryGroupBuyProgressByTeamIds(ctx, r.db, teamIds)
	if err != nil {
		return nil, err
	}
	if len(orders) == 0 {
		return nil, nil
	}
	orderMap := indexOrdersByTeamId(orders)

	var result []*api.UserGroupBuyOrderDetailEntity
	for _, brief := range briefs {
		order, ok := orderMap[brief.TeamId]
		if !ok {
			continue
		}
		result = append(result, &api.UserGroupBuyOrderDetailEntity{
			UserId:         brief.UserId,
			TeamId:         order.TeamId,
			ActivityId:     order.ActivityId,
			TargetCount:    order.TargetCount,
			CompleteCount:  order.CompleteCount,
			LockCount:      order.LockCount,
			ValidStartTime: types.NewJSONTime(order.ValidStartTime),
			ValidEndTime:   types.NewJSONTime(order.ValidEndTime),
			OutTradeNo:     brief.OutTradeNo, // owner query carries outTradeNo
		})
	}
	return result, nil
}

// QueryInProgressUserGroupBuyOrderDetailListByRandom deduplicates candidate teams
// before shuffling and returning up to randomCount teams.
func (r *ActivityRepository) QueryInProgressUserGroupBuyOrderDetailListByRandom(ctx context.Context, activityId int64, userId string, randomCount int) ([]*api.UserGroupBuyOrderDetailEntity, error) {
	briefs, err := r.dao.QueryInProgressOrderDetailListByRandom(ctx, r.db, activityId, userId, randomCount*2)
	if err != nil {
		return nil, err
	}
	briefs = dedupeBriefsByTeam(briefs)
	if len(briefs) == 0 {
		return nil, nil
	}
	if len(briefs) > randomCount {
		rand.Shuffle(len(briefs), func(i, j int) { briefs[i], briefs[j] = briefs[j], briefs[i] })
		briefs = briefs[:randomCount]
	}
	teamIds := uniqueTeamIds(briefs)
	orders, err := r.dao.QueryGroupBuyProgressByTeamIds(ctx, r.db, teamIds)
	if err != nil {
		return nil, err
	}
	if len(orders) == 0 {
		return nil, nil
	}
	orderMap := indexOrdersByTeamId(orders)

	var result []*api.UserGroupBuyOrderDetailEntity
	for _, brief := range briefs {
		order, ok := orderMap[brief.TeamId]
		if !ok {
			continue
		}
		result = append(result, &api.UserGroupBuyOrderDetailEntity{
			UserId:         brief.UserId,
			TeamId:         order.TeamId,
			ActivityId:     order.ActivityId,
			TargetCount:    order.TargetCount,
			CompleteCount:  order.CompleteCount,
			LockCount:      order.LockCount,
			ValidStartTime: types.NewJSONTime(order.ValidStartTime),
			ValidEndTime:   types.NewJSONTime(order.ValidEndTime),
			// Order identifiers are private to the owner projection.
		})
	}
	return result, nil
}

func (r *ActivityRepository) QueryTeamStatisticByActivityId(ctx context.Context, activityId int64) (*api.TeamStatisticVO, error) {
	orders, err := r.dao.QueryGroupBuyOrdersByActivityId(ctx, r.db, activityId)
	if err != nil {
		return nil, err
	}
	allTeamCount := len(orders)
	allTeamCompleteCount := 0
	allTeamUserCount := 0
	for _, o := range orders {
		if o.Status == int(types.GroupBuyOrderComplete) {
			allTeamCompleteCount++
		}
		allTeamUserCount += o.CompleteCount
	}
	return &api.TeamStatisticVO{
		AllTeamCount:         allTeamCount,
		AllTeamCompleteCount: allTeamCompleteCount,
		AllTeamUserCount:     allTeamUserCount,
	}, nil
}

func uniqueTeamIds(briefs []*dao.OrderListBrief) []string {
	seen := make(map[string]struct{}, len(briefs))
	var ids []string
	for _, b := range briefs {
		if b.TeamId == "" {
			continue
		}
		if _, ok := seen[b.TeamId]; ok {
			continue
		}
		seen[b.TeamId] = struct{}{}
		ids = append(ids, b.TeamId)
	}
	return ids
}

func indexOrdersByTeamId(orders []*dao.GroupBuyOrder) map[string]*dao.GroupBuyOrder {
	m := make(map[string]*dao.GroupBuyOrder, len(orders))
	for _, o := range orders {
		m[o.TeamId] = o
	}
	return m
}

// dedupeBriefsByTeam keeps the first brief of each team, preserving input order so
// the subsequent shuffle still provides the random ordering.
func dedupeBriefsByTeam(briefs []*dao.OrderListBrief) []*dao.OrderListBrief {
	if len(briefs) < 2 {
		return briefs
	}
	seen := make(map[string]struct{}, len(briefs))
	out := briefs[:0]
	for _, b := range briefs {
		if _, ok := seen[b.TeamId]; ok {
			continue
		}
		seen[b.TeamId] = struct{}{}
		out = append(out, b)
	}
	return out
}

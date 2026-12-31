package activity

import (
	"context"
	"errors"
	"math"
	"time"
	"unicode/utf8"

	"github.com/hangtiancheng/be261028/internal/api"
	"github.com/hangtiancheng/be261028/internal/types"
	"github.com/shopspring/decimal"
)

// ActivityManageService validates activity changes before writing them.
type ActivityManageService struct {
	repo *ActivityManageRepository
}

// NewActivityManageService wires the service.
func NewActivityManageService(repo *ActivityManageRepository) *ActivityManageService {
	return &ActivityManageService{repo: repo}
}

// CreateActivity validates and persists a new activity.
func (s *ActivityManageService) CreateActivity(ctx context.Context, entity *ActivityManageEntity) (*ActivityManageEntity, error) {
	if err := validateActivity(entity); err != nil {
		return nil, types.NewAppErrorf("0002", "%s", err)
	}
	now := types.Now()
	entity.CreateTime = now
	entity.UpdateTime = now
	return s.repo.SaveActivity(ctx, entity)
}

// UpdateActivity validates and updates an existing activity.
func (s *ActivityManageService) UpdateActivity(ctx context.Context, entity *ActivityManageEntity) (*ActivityManageEntity, error) {
	if err := validateActivity(entity); err != nil {
		return nil, types.NewAppErrorf("0002", "%s", err)
	}
	entity.UpdateTime = types.Now()
	return s.repo.UpdateActivity(ctx, entity)
}

// DeleteActivity removes an activity after confirming it exists.
func (s *ActivityManageService) DeleteActivity(ctx context.Context, activityId int64) (bool, error) {
	return s.repo.DeleteActivity(ctx, activityId)
}

// GetActivityDetail returns one activity or an error when absent.
func (s *ActivityManageService) GetActivityDetail(ctx context.Context, activityId int64) (*ActivityManageEntity, error) {
	return s.repo.GetActivityById(ctx, activityId)
}

// GetActivityList returns every activity.
func (s *ActivityManageService) GetActivityList(ctx context.Context) ([]*ActivityManageEntity, error) {
	return s.repo.GetActivityList(ctx)
}

// EnableActivity sets the activity status to Effective (1).
func (s *ActivityManageService) EnableActivity(ctx context.Context, activityId int64) (*ActivityManageEntity, error) {
	return s.repo.SetStatus(ctx, activityId, types.ActivityStatusEffective)
}

func (s *ActivityManageService) DisableActivity(ctx context.Context, activityId int64) (*ActivityManageEntity, error) {
	return s.repo.SetStatus(ctx, activityId, types.ActivityStatusAbandoned)
}

func validateActivity(e *ActivityManageEntity) error {
	if e == nil || !types.ValidActivityID(e.ActivityId) {
		return errors.New("activity ID must be a positive safe integer")
	}
	if types.IsBlank(e.ActivityName) || utf8.RuneCountInString(e.ActivityName) > 128 {
		return errors.New("activity name must be 1–128 characters")
	}
	if !types.ValidID(e.DiscountId, 8) || e.DiscountInfo == nil || e.DiscountInfo.DiscountId != e.DiscountId {
		return errors.New("a matching discount ID of 1–8 characters is required")
	}
	if e.GroupType < 0 || e.GroupType > 1 || e.Status < 0 || e.Status > 3 {
		return errors.New("invalid group type or activity status")
	}
	if e.Target < 1 || e.Target > 1000 || e.TakeLimitCount < 1 || e.TakeLimitCount > math.MaxInt32 || e.ValidTime < 1 || e.ValidTime > int(math.MaxInt64/time.Minute) {
		return errors.New("target must be 1–1000, participation limit 1–2147483647 and minutes 1–153722867")
	}
	if e.StartTime.Year() < 1000 || e.EndTime.Year() > 9999 || !e.StartTime.Truncate(time.Second).Before(e.EndTime.Truncate(time.Second)) {
		return errors.New("activity start must precede end within the database date range")
	}
	if err := validateDiscountInfo(e.DiscountInfo); err != nil {
		return err
	}
	return validateSkuInfo(e.SkuInfo)
}

func validateDiscountInfo(d *DiscountInfo) error {
	if d == nil || types.IsBlank(d.DiscountName) || utf8.RuneCountInString(d.DiscountName) > 64 || utf8.RuneCountInString(d.DiscountDesc) > 256 || len(d.DiscountExpression) > 32 {
		return errors.New("invalid discount name, description or expression length")
	}
	if d.DiscountType < 0 || d.DiscountType > 1 || (d.DiscountType == 1 || d.TagId != "") && !types.ValidID(d.TagId, 8) {
		return errors.New("invalid discount type or crowd tag ID")
	}
	_, _, err := parseDiscountExpression(d.DiscountMethod, d.DiscountExpression)
	return err
}

func validateSkuInfo(k *SkuInfo) error {
	if k == nil || !types.ValidID(k.Source, 8) || !types.ValidID(k.Channel, 8) || !types.ValidID(k.GoodsId, 16) || types.IsBlank(k.GoodsName) || utf8.RuneCountInString(k.GoodsName) > 128 {
		return errors.New("invalid SKU, source, channel or goods name")
	}
	if !k.OriginalPrice.IsPositive() || k.OriginalPrice.GreaterThan(decimal.RequireFromString("99999999.99")) || !k.OriginalPrice.Equal(k.OriginalPrice.Round(2)) {
		return errors.New("price must be 0.01–99999999.99 with at most two decimal places")
	}
	return nil
}

// IndexGroupBuyMarketService provides pricing and team queries for the storefront.
type IndexGroupBuyMarketService struct {
	repo  *ActivityRepository
	trial *TrialService
}

// NewIndexGroupBuyMarketService wires the service.
func NewIndexGroupBuyMarketService(repo *ActivityRepository, trial *TrialService) *IndexGroupBuyMarketService {
	return &IndexGroupBuyMarketService{repo: repo, trial: trial}
}

// IndexMarketTrial delegates to the trial strategy tree.
func (s *IndexGroupBuyMarketService) IndexMarketTrial(ctx context.Context, req *api.MarketProductEntity) (*api.TrialBalanceEntity, error) {
	return s.trial.IndexMarketTrial(ctx, req)
}

// QueryInProgressUserGroupBuyOrderDetailList combines owned and sampled teams.
func (s *IndexGroupBuyMarketService) QueryInProgressUserGroupBuyOrderDetailList(ctx context.Context, activityId int64, userId string, ownerCount, randomCount int) ([]*api.UserGroupBuyOrderDetailEntity, error) {
	var union []*api.UserGroupBuyOrderDetailEntity
	if ownerCount != 0 {
		ownerList, err := s.repo.teamPreviews(ctx, activityId, userId, true, ownerCount)
		if err != nil {
			return nil, err
		}
		union = append(union, ownerList...)
	}
	if randomCount != 0 {
		randomList, err := s.repo.teamPreviews(ctx, activityId, userId, false, randomCount)
		if err != nil {
			return nil, err
		}
		union = append(union, randomList...)
	}
	return union, nil
}

// QueryTeamStatisticByActivityId delegates to the repository.
func (s *IndexGroupBuyMarketService) QueryTeamStatisticByActivityId(ctx context.Context, activityId int64) (*api.TeamStatisticVO, error) {
	return s.repo.QueryTeamStatisticByActivityId(ctx, activityId)
}

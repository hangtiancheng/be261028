package activity

import (
	"context"
	"log"

	"time"

	"github.com/hangtiancheng/be261028/internal/api"
	"github.com/hangtiancheng/be261028/internal/types"
)

// marketReadTimeout bounds pricing reads.
const marketReadTimeout = 3 * time.Second

// TrialService quotes the payable price and evaluates eligibility for a group buy.
type TrialService struct {
	repo *ActivityRepository
}

// NewTrialService wires a TrialService.
func NewTrialService(repo *ActivityRepository) *TrialService {
	return &TrialService{repo: repo}
}

// IndexMarketTrial computes the price and eligibility for the requested product.
func (s *TrialService) IndexMarketTrial(ctx context.Context, req *api.MarketProductEntity) (*api.TrialBalanceEntity, error) {
	// Validate the request.
	if req == nil || !types.ValidID(req.UserId, 64) || !types.ValidID(req.GoodsId, 16) || !types.ValidID(req.Source, 8) || !types.ValidID(req.Channel, 8) {
		return nil, types.NewAppError(types.ResponseIllegalParam)
	}

	// Apply the dynamic traffic settings.
	if s.repo.IsSCBlackIntercept(req.Source, req.Channel) {
		return nil, types.NewAppError(types.ResponseE0105)
	}
	if s.repo.DowngradeSwitch() {
		log.Printf("[activity] group-buy downgraded, intercepting request userId:%s", req.UserId)
		return nil, types.NewAppError(types.ResponseE0003)
	}
	if !s.repo.CutRange(req.UserId) {
		log.Printf("[activity] group-buy traffic cut, intercepting request userId:%s", req.UserId)
		return nil, types.NewAppError(types.ResponseE0004)
	}

	// Resolve the revision first, then load a coherent price and discount.
	ctx, cancel := context.WithTimeout(ctx, marketReadTimeout)
	defer cancel()
	sc, err := s.repo.QuerySCSkuActivityBySCGoodsId(ctx, req.Source, req.Channel, req.GoodsId)
	if err != nil {
		return nil, err
	}
	if sc == nil || req.ActivityId != nil && *req.ActivityId != sc.ActivityId {
		return nil, types.NewAppError(types.ResponseE0002)
	}
	skuVO, activityVO, err := s.repo.quoteInputs(ctx, sc)
	if err != nil {
		return nil, err
	}

	// Pricing requires a matching activity, discount and SKU.
	if activityVO == nil || activityVO.GroupBuyDiscount == nil || skuVO == nil {
		log.Printf("[activity] goods have no group-buy marketing config goodsId:%s", req.GoodsId)
		return nil, types.NewAppError(types.ResponseE0002)
	}

	now := types.Now()
	if now.Before(activityVO.StartTime.Time) || !now.Before(activityVO.EndTime.Time) {
		return nil, types.NewAppError(types.ResponseE0102)
	}
	discount := activityVO.GroupBuyDiscount
	payPrice := skuVO.OriginalPrice.Decimal
	eligible := true

	if discount.DiscountType == types.DiscountTypeTag {
		eligible, err = s.repo.IsTagCrowdRange(ctx, discount.TagId, req.UserId)
		if err != nil {
			return nil, err
		}
	}
	if eligible {
		payPrice, err = discountPrice(discount.DiscountMethod, discount.DiscountExpression, payPrice)
		if err != nil {
			return nil, err
		}
	}
	deductionPrice := skuVO.OriginalPrice.Sub(payPrice)

	// Check the activity’s crowd tag scope.
	visible, enable := s.tagNode(ctx, req, activityVO)

	// Return the quote and participation settings.
	return &api.TrialBalanceEntity{
		GoodsId:                    skuVO.GoodsId,
		GoodsName:                  skuVO.GoodsName,
		OriginalPrice:              skuVO.OriginalPrice,
		DeductionPrice:             types.NewMoney(deductionPrice),
		PayPrice:                   types.NewMoney(payPrice),
		TargetCount:                activityVO.Target,
		StartTime:                  activityVO.StartTime,
		EndTime:                    activityVO.EndTime,
		IsVisible:                  visible,
		IsEnable:                   enable,
		GroupBuyActivityDiscountVO: activityVO,
	}, nil
}

// tagNode evaluates visibility and participation against the crowd tag.
func (s *TrialService) tagNode(ctx context.Context, req *api.MarketProductEntity, activityVO *api.GroupBuyActivityDiscountVO) (bool, bool) {
	tagId := activityVO.TagId
	visible := activityVO.IsVisible()
	enable := activityVO.IsEnable()

	if types.IsBlank(tagId) {
		return true, true
	}
	isWithin, err := s.repo.IsTagCrowdRange(ctx, tagId, req.UserId)
	if err != nil {
		log.Printf("[activity] crowd tag lookup failed tagId:%s userId:%s err:%v", tagId, req.UserId, err)
		isWithin = false
	}
	return visible || isWithin, enable || isWithin
}

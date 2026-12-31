package activity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/hangtiancheng/be261028/internal/dao"
	"github.com/hangtiancheng/be261028/internal/types"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ActivityManageRepository writes activity and related records in one transaction.
type ActivityManageRepository struct {
	db  *gorm.DB
	dao *dao.DAO
}

// NewActivityManageRepository wires the repository.
func NewActivityManageRepository(db *gorm.DB, d *dao.DAO) *ActivityManageRepository {
	return &ActivityManageRepository{db: db, dao: d}
}

// SetStatus changes only the status and revision, preserving concurrent edits.
func (r *ActivityManageRepository) SetStatus(ctx context.Context, id int64, status types.ActivityStatus) (*ActivityManageEntity, error) {
	var entity *ActivityManageEntity
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&dao.GroupBuyActivity{}).Where("activity_id=?", id).Updates(map[string]any{"status": status, "revision": gorm.Expr("revision+1")})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return types.NewAppError(types.ResponseE0002)
		}
		var err error
		entity, err = loadActivity(ctx, tx, id)
		return err
	})
	return entity, err
}

// SaveActivity persists a new activity plus its discount, sku and channel mapping.
func (r *ActivityManageRepository) SaveActivity(ctx context.Context, entity *ActivityManageEntity) (*ActivityManageEntity, error) {
	now := types.Now()
	entity.CreateTime = now
	entity.UpdateTime = now

	tx := r.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}
	defer tx.Rollback() //nolint:errcheck // no-op after commit

	activityPO := entityToActivityPO(entity)
	if err := r.dao.InsertGroupBuyActivity(ctx, tx, activityPO); err != nil {
		return nil, fmt.Errorf("failed to save activity: %w", err)
	}
	if entity.DiscountInfo != nil {
		discountPO := discountInfoToPO(entity.DiscountInfo)
		discountPO.CreateTime = now
		discountPO.UpdateTime = now
		if err := r.dao.InsertGroupBuyDiscount(ctx, tx, discountPO); err != nil {
			return nil, fmt.Errorf("failed to save discount: %w", err)
		}
	}
	if entity.SkuInfo != nil {
		skuPO := skuInfoToPO(entity.SkuInfo)
		skuPO.CreateTime = now
		skuPO.UpdateTime = now
		if err := r.dao.InsertSku(ctx, tx, skuPO); err != nil {
			return nil, fmt.Errorf("failed to save sku: %w", err)
		}
		scPO := &dao.SCSkuActivity{
			ActivityId: entity.ActivityId,
			GoodsId:    entity.SkuInfo.GoodsId,
			Source:     entity.SkuInfo.Source,
			Channel:    entity.SkuInfo.Channel,
			CreateTime: now,
			UpdateTime: now,
		}
		if err := r.dao.InsertSCSkuActivity(ctx, tx, scPO); err != nil {
			return nil, fmt.Errorf("failed to save sku-activity mapping: %w", err)
		}
	}
	if err := tx.Commit().Error; err != nil {
		return nil, err
	}
	return entity, nil
}

// UpdateActivity updates an activity and related records while preserving its crowd tag scope.
func (r *ActivityManageRepository) UpdateActivity(ctx context.Context, entity *ActivityManageEntity) (*ActivityManageEntity, error) {
	entity.UpdateTime = types.Now()

	tx := r.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}
	defer tx.Rollback() //nolint:errcheck

	existing, err := r.dao.QueryGroupBuyActivityByActivityId(ctx, tx.Clauses(clause.Locking{Strength: "UPDATE"}), entity.ActivityId)
	if err != nil {
		return nil, err
	}
	mapping, err := r.dao.QuerySCSkuActivityByActivityId(ctx, tx, entity.ActivityId)
	if err != nil {
		return nil, err
	}
	if existing.DiscountId != entity.DiscountId || mapping.GoodsId != entity.SkuInfo.GoodsId {
		return nil, types.NewAppErrorf("0002", "discount and goods IDs cannot change")
	}
	entity.CreateTime = existing.CreateTime
	activityPO := entityToActivityPO(entity)
	// Preserve crowd-tag columns not exposed by the admin API.
	activityPO.TagId = existing.TagId
	activityPO.TagScope = existing.TagScope
	if err := r.dao.UpdateGroupBuyActivity(ctx, tx, activityPO); err != nil {
		return nil, fmt.Errorf("failed to update activity: %w", err)
	}
	if entity.DiscountInfo != nil {
		discountPO := discountInfoToPO(entity.DiscountInfo)
		discountPO.UpdateTime = entity.UpdateTime
		if err := r.dao.UpdateGroupBuyDiscount(ctx, tx, discountPO); err != nil {
			return nil, fmt.Errorf("failed to update discount: %w", err)
		}
	}
	if entity.SkuInfo != nil {
		skuPO := skuInfoToPO(entity.SkuInfo)
		skuPO.UpdateTime = entity.UpdateTime
		if err := r.dao.UpdateSku(ctx, tx, skuPO); err != nil {
			return nil, fmt.Errorf("failed to update sku: %w", err)
		}
		scPO := &dao.SCSkuActivity{
			ActivityId: entity.ActivityId,
			GoodsId:    entity.SkuInfo.GoodsId,
			Source:     entity.SkuInfo.Source,
			Channel:    entity.SkuInfo.Channel,
			UpdateTime: entity.UpdateTime,
		}
		if err := r.dao.UpdateSCSkuActivity(ctx, tx, scPO); err != nil {
			return nil, fmt.Errorf("failed to update sku-activity mapping: %w", err)
		}
	}
	if err := tx.Commit().Error; err != nil {
		return nil, err
	}
	return entity, nil
}

// DeleteActivity removes the owned records together. Historical teams pin their activity.
func (r *ActivityManageRepository) DeleteActivity(ctx context.Context, activityId int64) (bool, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		a, err := r.dao.QueryGroupBuyActivityByActivityId(ctx, tx.Clauses(clause.Locking{Strength: "UPDATE"}), activityId)
		if err != nil {
			return err
		}
		var teams int64
		if err := tx.Model(&dao.GroupBuyOrder{}).Where("activity_id=?", activityId).Count(&teams).Error; err != nil {
			return err
		}
		if teams > 0 {
			return types.NewAppErrorf("0002", "activity has order history, disable it instead")
		}
		sc, err := r.dao.QuerySCSkuActivityByActivityId(ctx, tx, activityId)
		if err != nil {
			return err
		}
		if _, err = r.dao.DeleteSCSkuActivityByActivityId(ctx, tx, activityId); err != nil {
			return err
		}
		if _, err = r.dao.DeleteGroupBuyActivity(ctx, tx, activityId); err != nil {
			return err
		}
		if err = tx.Where("discount_id=?", a.DiscountId).Delete(&dao.GroupBuyDiscount{}).Error; err != nil {
			return err
		}
		return tx.Where("goods_id=?", sc.GoodsId).Delete(&dao.Sku{}).Error
	})
	return err == nil, err
}

func bundleEntity(b *dao.ActivityBundle) *ActivityManageEntity {
	entity := activityPOToEntity(&b.Activity)
	entity.DiscountInfo = discountPOToInfo(&b.Discount)
	entity.SkuInfo = skuPOToInfo(&b.SKU)
	return entity
}

func loadActivity(ctx context.Context, db *gorm.DB, id int64) (*ActivityManageEntity, error) {
	var b dao.ActivityBundle
	err := dao.ActivityBundles(ctx, db).Where("a.activity_id=?", id).Take(&b).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, types.NewAppError(types.ResponseE0002)
	}
	if err != nil {
		return nil, err
	}
	return bundleEntity(&b), nil
}

func (r *ActivityManageRepository) GetActivityById(ctx context.Context, id int64) (*ActivityManageEntity, error) {
	return loadActivity(ctx, r.db, id)
}

func (r *ActivityManageRepository) GetActivityList(ctx context.Context) ([]*ActivityManageEntity, error) {
	var rows []dao.ActivityBundle
	if err := dao.ActivityBundles(ctx, r.db).Order("a.id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	list := make([]*ActivityManageEntity, 0, len(rows))
	for i := range rows {
		list = append(list, bundleEntity(&rows[i]))
	}
	return list, nil
}

// ---- conversions ----

func entityToActivityPO(e *ActivityManageEntity) *dao.GroupBuyActivity {
	return &dao.GroupBuyActivity{
		ActivityId:     e.ActivityId,
		ActivityName:   e.ActivityName,
		DiscountId:     e.DiscountId,
		GroupType:      e.GroupType,
		TakeLimitCount: e.TakeLimitCount,
		Target:         e.Target,
		ValidTime:      e.ValidTime,
		Status:         e.Status,
		StartTime:      e.StartTime,
		EndTime:        e.EndTime,
		// TagId/TagScope are not carried by the admin entity; callers preserve them.
		CreateTime: e.CreateTime,
		UpdateTime: e.UpdateTime,
	}
}

func activityPOToEntity(po *dao.GroupBuyActivity) *ActivityManageEntity {
	return &ActivityManageEntity{
		ActivityId:     po.ActivityId,
		ActivityName:   po.ActivityName,
		DiscountId:     po.DiscountId,
		GroupType:      po.GroupType,
		TakeLimitCount: po.TakeLimitCount,
		Target:         po.Target,
		ValidTime:      po.ValidTime,
		Status:         po.Status,
		StartTime:      po.StartTime,
		EndTime:        po.EndTime,
		CreateTime:     po.CreateTime,
		UpdateTime:     po.UpdateTime,
	}
}

func discountInfoToPO(info *DiscountInfo) *dao.GroupBuyDiscount {
	return &dao.GroupBuyDiscount{
		DiscountId:         info.DiscountId,
		DiscountName:       info.DiscountName,
		DiscountDesc:       info.DiscountDesc,
		DiscountType:       info.DiscountType,
		DiscountMethod:     info.DiscountMethod,
		DiscountExpression: info.DiscountExpression,
		TagId:              nullString(info.TagId),
	}
}

func discountPOToInfo(po *dao.GroupBuyDiscount) *DiscountInfo {
	return &DiscountInfo{
		DiscountId:         po.DiscountId,
		DiscountName:       po.DiscountName,
		DiscountDesc:       po.DiscountDesc,
		DiscountType:       po.DiscountType,
		DiscountMethod:     po.DiscountMethod,
		DiscountExpression: po.DiscountExpression,
		TagId:              po.TagId.String,
	}
}

func skuInfoToPO(info *SkuInfo) *dao.Sku {
	return &dao.Sku{
		Source:        info.Source,
		Channel:       info.Channel,
		GoodsId:       info.GoodsId,
		GoodsName:     info.GoodsName,
		OriginalPrice: info.OriginalPrice,
	}
}

func skuPOToInfo(po *dao.Sku) *SkuInfo {
	return &SkuInfo{
		GoodsId:       po.GoodsId,
		GoodsName:     po.GoodsName,
		Source:        po.Source,
		Channel:       po.Channel,
		OriginalPrice: po.OriginalPrice,
	}
}

func nullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

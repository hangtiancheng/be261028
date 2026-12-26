package rpc

import (
	"github.com/hangtiancheng/be261028/internal/activity"
	"github.com/hangtiancheng/be261028/internal/api"
	"github.com/hangtiancheng/be261028/internal/infra/metrics"
	"github.com/hangtiancheng/be261028/internal/types"
)

// recordRPC counts one server-side RPC invocation on the shared Prometheus
// counter. Admin replies use the "SUCCESS"/"ERROR" envelope while market replies
// carry numeric business codes, so both success markers are recognized.
func recordRPC(service, method string, result *api.RPCResult, err error) {
	outcome := "error"
	if err == nil && result != nil &&
		(result.Code == types.ResponseSuccess.Code || result.Code == "SUCCESS") {
		outcome = "success"
	}
	metrics.RPCCallsTotal.WithLabelValues(service, method, outcome).Inc()
}

// replyCode extracts the business code from a reply result (empty when nil).
func replyCode(result *api.RPCResult) string {
	if result == nil {
		return ""
	}
	return result.Code
}

// requestDTOToEntity converts the admin request DTO into the activity domain entity.
func requestDTOToEntity(req *api.ActivityManageRequestDTO) *activity.ActivityManageEntity {
	entity := &activity.ActivityManageEntity{
		ActivityId:     req.ActivityId,
		ActivityName:   req.ActivityName,
		DiscountId:     req.DiscountId,
		GroupType:      req.GroupType,
		TakeLimitCount: req.TakeLimitCount,
		Target:         req.Target,
		ValidTime:      req.ValidTime,
		Status:         req.Status,
		StartTime:      req.StartTime.ToTime(),
		EndTime:        req.EndTime.ToTime(),
	}
	if req.DiscountInfo != nil {
		entity.DiscountInfo = &activity.DiscountInfo{
			DiscountId:         req.DiscountInfo.DiscountId,
			DiscountName:       req.DiscountInfo.DiscountName,
			DiscountDesc:       req.DiscountInfo.DiscountDesc,
			DiscountType:       req.DiscountInfo.DiscountType,
			DiscountMethod:     req.DiscountInfo.DiscountMethod,
			DiscountExpression: req.DiscountInfo.DiscountExpression,
			TagId:              req.DiscountInfo.TagId,
		}
	}
	if req.SkuInfo != nil {
		entity.SkuInfo = &activity.SkuInfo{
			GoodsId:       req.SkuInfo.GoodsId,
			GoodsName:     req.SkuInfo.GoodsName,
			Source:        req.SkuInfo.Source,
			Channel:       req.SkuInfo.Channel,
			OriginalPrice: req.SkuInfo.OriginalPrice.Decimal,
		}
	}
	return entity
}

// entityToResponseDTO builds the admin response from the activity fields.
func entityToResponseDTO(e *activity.ActivityManageEntity) *api.ActivityManageResponseDTO {
	dto := &api.ActivityManageResponseDTO{
		ActivityId:     e.ActivityId,
		ActivityName:   e.ActivityName,
		DiscountId:     e.DiscountId,
		GroupType:      e.GroupType,
		TakeLimitCount: e.TakeLimitCount,
		Target:         e.Target,
		ValidTime:      e.ValidTime,
		Status:         e.Status,
		StartTime:      types.NewJSONTime(e.StartTime),
		EndTime:        types.NewJSONTime(e.EndTime),
		CreateTime:     types.NewJSONTime(e.CreateTime),
		UpdateTime:     types.NewJSONTime(e.UpdateTime),
	}
	if d := e.DiscountInfo; d != nil {
		dto.DiscountInfo = &api.DiscountInfo{DiscountId: d.DiscountId, DiscountName: d.DiscountName, DiscountDesc: d.DiscountDesc, DiscountType: d.DiscountType, DiscountMethod: d.DiscountMethod, DiscountExpression: d.DiscountExpression, TagId: d.TagId}
	}
	if s := e.SkuInfo; s != nil {
		dto.SkuInfo = &api.SkuInfo{GoodsId: s.GoodsId, GoodsName: s.GoodsName, Source: s.Source, Channel: s.Channel, OriginalPrice: types.NewMoney(s.OriginalPrice)}
	}
	return dto
}

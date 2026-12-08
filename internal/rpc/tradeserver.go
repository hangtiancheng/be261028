package rpc

import (
	"context"
	"log"
	"net/url"

	"github.com/hangtiancheng/be261028/internal/api"
	"github.com/hangtiancheng/be261028/internal/infra/metrics"
	"github.com/hangtiancheng/be261028/internal/trade"
	"github.com/hangtiancheng/be261028/internal/types"
)

// TradeServer serves trade RPCs and requests trial pricing from activity before locking an order.
type TradeServer struct {
	lock        *trade.TradeLockOrderService
	settlement  *trade.TradeSettlementOrderService
	refund      *trade.TradeRefundOrderService
	activityCli *ActivityClient
}

// NewTradeServer wires the server.
func NewTradeServer(lock *trade.TradeLockOrderService, settlement *trade.TradeSettlementOrderService, refund *trade.TradeRefundOrderService, activityCli *ActivityClient) *TradeServer {
	return &TradeServer{lock: lock, settlement: settlement, refund: refund, activityCli: activityCli}
}

func (s *TradeServer) LockMarketPayOrder(ctx context.Context, req *api.LockMarketPayOrderRequestDTO) (reply *api.LockOrderReply, err error) {
	defer func() {
		recordRPC("TradeService", "LockMarketPayOrder", reply.RPCResultRef(), err)
		metrics.TradeOpsTotal.WithLabelValues("lock", replyCode(reply.RPCResultRef())).Inc()
	}()
	userId := req.UserId
	source := req.Source
	channel := req.Channel
	goodsId := req.GoodsId
	activityId := req.ActivityId
	outTradeNo := req.OutTradeNo
	teamId := req.TeamId
	notifyConfig := req.NotifyConfigVO

	log.Printf("[trade] lock market pay order request userId:%s req:%+v", userId, req)

	if types.IsBlank(userId) || types.IsBlank(source) || types.IsBlank(channel) ||
		types.IsBlank(goodsId) || activityId == 0 || !validNotifyConfig(notifyConfig) {
		return &api.LockOrderReply{RPCResult: resultFromCode(types.ResponseIllegalParam)}, nil
	}

	// Idempotency: check whether an unpaid order already exists for this outTradeNo.
	existing, err := s.lock.QueryNoPayMarketPayOrderByOutTradeNo(ctx, userId, outTradeNo)
	if err != nil {
		return &api.LockOrderReply{RPCResult: resultFromError(err)}, nil
	}
	if existing != nil {
		log.Printf("[trade] lock order already exists userId:%s order:%+v", userId, existing)
		return &api.LockOrderReply{
			RPCResult: resultFromCode(types.ResponseSuccess),
			Data: &api.LockMarketPayOrderResponseDTO{
				OrderId:          existing.OrderId,
				OriginalPrice:    types.NewMoney(existing.OriginalPrice),
				DeductionPrice:   types.NewMoney(existing.DeductionPrice),
				PayPrice:         types.NewMoney(existing.PayPrice),
				TradeOrderStatus: int(existing.TradeOrderStatus),
			},
		}, nil
	}

	// Reject joining a team that has already reached its target.
	if !types.IsBlank(teamId) {
		progress, err := s.lock.QueryGroupBuyProgress(ctx, teamId)
		if err != nil {
			return &api.LockOrderReply{RPCResult: resultFromError(err)}, nil
		}
		if progress != nil && progress.TargetCount == progress.LockCount {
			log.Printf("[trade] lock intercepted, team target already reached userId:%s teamId:%s", userId, teamId)
			return &api.LockOrderReply{RPCResult: resultFromCode(types.ResponseE0006)}, nil
		}
	}

	// Trial calculation (callback into the activity service).
	trialReply, err := s.activityCli.IndexMarketTrial(ctx, &api.MarketProductEntity{
		ActivityId: &activityId,
		UserId:     userId,
		Source:     source,
		Channel:    channel,
		GoodsId:    goodsId,
	})
	if err != nil {
		return &api.LockOrderReply{RPCResult: resultFromError(err)}, nil
	}
	if !trialReply.IsSuccess() {
		return &api.LockOrderReply{RPCResult: trialReply.RPCResult}, nil
	}
	trial := trialReply.Data

	// Crowd targeting gate.
	if !trial.IsVisible || !trial.IsEnable {
		return &api.LockOrderReply{RPCResult: resultFromCode(types.ResponseE0007)}, nil
	}

	discountVO := trial.GroupBuyActivityDiscountVO
	// Lock the order.
	order, err := s.lock.LockMarketPayOrder(ctx,
		&trade.UserEntity{UserId: userId},
		&trade.PayActivityEntity{
			TeamId:       teamId,
			ActivityId:   activityId,
			ActivityName: discountVO.ActivityName,
			StartTime:    discountVO.StartTime.ToTime(),
			EndTime:      discountVO.EndTime.ToTime(),
			ValidTime:    discountVO.ValidTime,
			TargetCount:  discountVO.Target,
		},
		&trade.PayDiscountEntity{
			Source:         source,
			Channel:        channel,
			GoodsId:        goodsId,
			GoodsName:      trial.GoodsName,
			OriginalPrice:  trial.OriginalPrice.Decimal,
			DeductionPrice: trial.DeductionPrice.Decimal,
			PayPrice:       trial.PayPrice.Decimal,
			OutTradeNo:     outTradeNo,
			NotifyConfigVO: &trade.NotifyConfigVO{
				NotifyType: notifyConfig.NotifyType,
				NotifyUrl:  notifyConfig.NotifyUrl,
			},
		})
	if err != nil {
		return &api.LockOrderReply{RPCResult: resultFromError(err)}, nil
	}

	log.Printf("[trade] lock order created userId:%s order:%+v", userId, order)
	return &api.LockOrderReply{
		RPCResult: resultFromCode(types.ResponseSuccess),
		Data: &api.LockMarketPayOrderResponseDTO{
			OrderId:          order.OrderId,
			OriginalPrice:    types.NewMoney(order.OriginalPrice),
			DeductionPrice:   types.NewMoney(order.DeductionPrice),
			PayPrice:         types.NewMoney(order.PayPrice),
			TradeOrderStatus: int(order.TradeOrderStatus),
		},
	}, nil
}

func validNotifyConfig(config *api.NotifyConfigVO) bool {
	if config == nil {
		return false
	}
	switch config.NotifyType {
	case types.NotifyTypeKafka:
		return true
	case types.NotifyTypeHTTP:
		callback, err := url.ParseRequestURI(config.NotifyUrl)
		return err == nil && callback.Hostname() != "" &&
			(callback.Scheme == "http" || callback.Scheme == "https")
	default:
		return false
	}
}

func (s *TradeServer) SettlementMarketPayOrder(ctx context.Context, req *api.SettlementMarketPayOrderRequestDTO) (reply *api.SettlementReply, err error) {
	defer func() {
		recordRPC("TradeService", "SettlementMarketPayOrder", reply.RPCResultRef(), err)
		metrics.TradeOpsTotal.WithLabelValues("settlement", replyCode(reply.RPCResultRef())).Inc()
	}()
	log.Printf("[trade] settlement start userId:%s outTradeNo:%s", req.UserId, req.OutTradeNo)
	if types.IsBlank(req.UserId) || types.IsBlank(req.Source) || types.IsBlank(req.Channel) ||
		types.IsBlank(req.OutTradeNo) || req.OutTradeTime.IsZero() {
		return &api.SettlementReply{RPCResult: resultFromCode(types.ResponseIllegalParam)}, nil
	}
	settlement, err := s.settlement.SettlementMarketPayOrder(ctx, &trade.TradePaySuccessEntity{
		Source:       req.Source,
		Channel:      req.Channel,
		UserId:       req.UserId,
		OutTradeNo:   req.OutTradeNo,
		OutTradeTime: req.OutTradeTime.ToTime(),
	})
	if err != nil {
		return &api.SettlementReply{RPCResult: resultFromError(err)}, nil
	}
	log.Printf("[trade] settlement complete userId:%s outTradeNo:%s", req.UserId, req.OutTradeNo)
	return &api.SettlementReply{
		RPCResult: resultFromCode(types.ResponseSuccess),
		Data: &api.SettlementMarketPayOrderResponseDTO{
			UserId:     settlement.UserId,
			TeamId:     settlement.TeamId,
			ActivityId: settlement.ActivityId,
			OutTradeNo: settlement.OutTradeNo,
		},
	}, nil
}

func (s *TradeServer) RefundMarketPayOrder(ctx context.Context, req *api.RefundMarketPayOrderRequestDTO) (reply *api.RefundReply, err error) {
	defer func() {
		recordRPC("TradeService", "RefundMarketPayOrder", reply.RPCResultRef(), err)
		metrics.TradeOpsTotal.WithLabelValues("refund", replyCode(reply.RPCResultRef())).Inc()
	}()
	log.Printf("[trade] refund start userId:%s outTradeNo:%s", req.UserId, req.OutTradeNo)
	if types.IsBlank(req.UserId) || types.IsBlank(req.OutTradeNo) ||
		types.IsBlank(req.Source) || types.IsBlank(req.Channel) {
		return &api.RefundReply{RPCResult: resultFromCode(types.ResponseIllegalParam)}, nil
	}
	behavior, err := s.refund.RefundOrder(ctx, &trade.TradeRefundCommandEntity{
		UserId:     req.UserId,
		OutTradeNo: req.OutTradeNo,
		Source:     req.Source,
		Channel:    req.Channel,
	})
	if err != nil {
		return &api.RefundReply{RPCResult: resultFromError(err)}, nil
	}
	log.Printf("[trade] refund complete userId:%s outTradeNo:%s", req.UserId, req.OutTradeNo)
	return &api.RefundReply{
		RPCResult: resultFromCode(types.ResponseSuccess),
		Data: &api.RefundMarketPayOrderResponseDTO{
			UserId:  behavior.UserId,
			OrderId: behavior.OrderId,
			TeamId:  behavior.TeamId,
			Code:    string(behavior.Behavior),
			Info:    behavior.Behavior.Info(),
		},
	}, nil
}

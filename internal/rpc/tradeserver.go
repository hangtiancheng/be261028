package rpc

import (
	"context"
	"log"
	"net/url"
	"slices"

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
	callbacks   []string
}

// NewTradeServer wires the server.
func NewTradeServer(lock *trade.TradeLockOrderService, settlement *trade.TradeSettlementOrderService, refund *trade.TradeRefundOrderService, activityCli *ActivityClient, callbacks ...string) *TradeServer {
	return &TradeServer{lock: lock, settlement: settlement, refund: refund, activityCli: activityCli, callbacks: callbacks}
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

	if !validTradeKeys(userId, source, channel, outTradeNo) || !types.ValidID(goodsId, 16) || !types.ValidActivityID(activityId) || (teamId != "" && !types.ValidID(teamId, 8)) || !validNotifyConfig(notifyConfig) || (notifyConfig.NotifyType == types.NotifyTypeHTTP && !slices.Contains(s.callbacks, notifyConfig.NotifyUrl)) {
		return &api.LockOrderReply{RPCResult: resultFromCode(types.ResponseIllegalParam)}, nil
	}

	// A concurrent request may commit after the initial lookup but before our
	// capacity or uniqueness check. Resolve both cases against the persisted order.
	lookup := func() (*api.LockOrderReply, error) {
		existing, err := s.lock.QueryNoPayMarketPayOrderByOutTradeNo(ctx, userId, outTradeNo)
		if err != nil || existing == nil {
			return nil, err
		}
		if existing.Source != source || existing.Channel != channel || existing.ActivityId != activityId || existing.GoodsId != goodsId || (teamId != "" && existing.TeamId != teamId) {
			return &api.LockOrderReply{RPCResult: resultFromCode(types.ResponseIndexException)}, nil
		}
		return lockReply(existing), nil
	}
	if found, err := lookup(); err != nil {
		return &api.LockOrderReply{RPCResult: resultFromError(err)}, nil
	} else if found != nil {
		return found, nil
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
	if trial == nil || trial.GroupBuyActivityDiscountVO == nil {
		return &api.LockOrderReply{RPCResult: resultFromCode(types.ResponseUnError)}, nil
	}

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
			ActivityName: discountVO.ActivityName, Revision: discountVO.Revision, ActivityRow: discountVO.ActivityRow,
			StartTime:   discountVO.StartTime.ToTime(),
			EndTime:     discountVO.EndTime.ToTime(),
			ValidTime:   discountVO.ValidTime,
			TargetCount: discountVO.Target,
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
		if found, _ := lookup(); found != nil {
			return found, nil
		}
		return &api.LockOrderReply{RPCResult: resultFromError(err)}, nil
	}
	return lockReply(order), nil
}

func validTradeKeys(user, source, channel, trade string) bool {
	return types.ValidID(user, 64) && types.ValidID(source, 8) && types.ValidID(channel, 8) && types.ValidID(trade, 32)
}

func lockReply(order *trade.MarketPayOrderEntity) *api.LockOrderReply {
	return &api.LockOrderReply{
		RPCResult: resultFromCode(types.ResponseSuccess),
		Data: &api.LockMarketPayOrderResponseDTO{
			OrderId: order.OrderId, TeamId: order.TeamId,
			OriginalPrice:    types.NewMoney(order.OriginalPrice),
			DeductionPrice:   types.NewMoney(order.DeductionPrice),
			PayPrice:         types.NewMoney(order.PayPrice),
			TradeOrderStatus: int(order.TradeOrderStatus),
		},
	}
}

func validNotifyConfig(config *api.NotifyConfigVO) bool {
	if config == nil {
		return false
	}
	switch config.NotifyType {
	case types.NotifyTypeKafka:
		return config.NotifyUrl == ""
	case types.NotifyTypeHTTP:
		callback, err := url.ParseRequestURI(config.NotifyUrl)
		return err == nil && callback.Hostname() != "" && callback.User == nil && len(config.NotifyUrl) <= 512 &&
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

	if !validTradeKeys(req.UserId, req.Source, req.Channel, req.OutTradeNo) || req.OutTradeTime.IsZero() {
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

	if !validTradeKeys(req.UserId, req.Source, req.Channel, req.OutTradeNo) {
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

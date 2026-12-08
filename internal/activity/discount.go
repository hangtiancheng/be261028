package activity

import (
	"fmt"
	"strings"

	"github.com/hangtiancheng/be261028/internal/types"
	"github.com/shopspring/decimal"
)

func parseDiscountExpression(method types.DiscountMethod, expression string) (value, threshold decimal.Decimal, err error) {
	if !method.IsValid() {
		return decimal.Zero, decimal.Zero, fmt.Errorf("unsupported discount method: %q", method)
	}

	if method == types.DiscountMethodThresholdAmountOff {
		minimum, amount, ok := strings.Cut(expression, ",")
		if !ok {
			return decimal.Zero, decimal.Zero, fmt.Errorf("%s requires a minimum price and an amount off", method)
		}
		threshold, err = types.ParseMoney(strings.TrimSpace(minimum))
		if err != nil {
			return decimal.Zero, decimal.Zero, fmt.Errorf("invalid minimum price %q: %w", minimum, err)
		}
		expression = amount
	}
	value, err = types.ParseMoney(strings.TrimSpace(expression))
	if err != nil {
		return decimal.Zero, decimal.Zero, fmt.Errorf("invalid %s value %q: %w", method, expression, err)
	}
	return value, threshold, nil
}

func discountPrice(method types.DiscountMethod, expression string, originalPrice decimal.Decimal) (decimal.Decimal, error) {
	value, threshold, err := parseDiscountExpression(method, expression)
	if err != nil {
		return decimal.Zero, err
	}

	var payable decimal.Decimal
	switch method {
	case types.DiscountMethodFixedAmountOff:
		payable = originalPrice.Sub(value)
	case types.DiscountMethodThresholdAmountOff:
		if originalPrice.LessThan(threshold) {
			return originalPrice, nil
		}
		payable = originalPrice.Sub(value)
	case types.DiscountMethodFixedPrice:
		return value, nil
	case types.DiscountMethodPercentageDiscount:
		payable = originalPrice.Mul(value)
	}
	if payable.LessThanOrEqual(decimal.Zero) {
		return types.MinPayPrice, nil
	}
	return payable, nil
}

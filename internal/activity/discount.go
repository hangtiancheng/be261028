package activity

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/hangtiancheng/be261028/internal/types"
	"github.com/shopspring/decimal"
)

var fractionPattern = regexp.MustCompile(`^(0\.[0-9]{1,6}|1(\.0{1,6})?)$`)

func parseDiscountExpression(method types.DiscountMethod, expression string) (value, threshold decimal.Decimal, err error) {
	if !method.IsValid() {
		return decimal.Zero, decimal.Zero, fmt.Errorf("unsupported discount method: %q", method)
	}

	expression = strings.TrimSpace(expression)
	if method == types.DiscountMethodPercentageDiscount {
		if !fractionPattern.MatchString(expression) {
			return decimal.Zero, decimal.Zero, fmt.Errorf("payable fraction must be in (0,1] with at most six decimal places")
		}
		value, err = decimal.NewFromString(expression)
	} else {
		if method == types.DiscountMethodThresholdAmountOff {
			minimum, amount, ok := strings.Cut(expression, ",")
			if !ok {
				return decimal.Zero, decimal.Zero, fmt.Errorf("%s requires a minimum price and an amount off", method)
			}
			threshold, err = types.ParseMoney(strings.TrimSpace(minimum))
			if err != nil {
				return decimal.Zero, decimal.Zero, fmt.Errorf("invalid minimum price %q: %w", minimum, err)
			}
			if !threshold.IsPositive() {
				return decimal.Zero, decimal.Zero, fmt.Errorf("minimum price must be positive")
			}
			expression = amount
		}
		value, err = types.ParseMoney(strings.TrimSpace(expression))
	}
	if err != nil {
		return decimal.Zero, decimal.Zero, fmt.Errorf("invalid %s value %q: %w", method, expression, err)
	}
	if !value.IsPositive() {
		return decimal.Zero, decimal.Zero, fmt.Errorf("discount value must be positive")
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
		payable = decimal.Min(value, originalPrice)
	case types.DiscountMethodPercentageDiscount:
		payable = originalPrice.Mul(value)
	}
	payable = payable.Round(2)
	if payable.LessThan(types.MinPayPrice) {
		return types.MinPayPrice, nil
	}
	return payable, nil
}

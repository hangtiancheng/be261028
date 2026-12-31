package types

// DiscountMethod specifies how the payable price is calculated.
type DiscountMethod string

const (
	DiscountMethodFixedAmountOff     DiscountMethod = "FIXED_AMOUNT_OFF"
	DiscountMethodThresholdAmountOff DiscountMethod = "THRESHOLD_AMOUNT_OFF"
	DiscountMethodFixedPrice         DiscountMethod = "FIXED_PRICE"
	DiscountMethodPercentageDiscount DiscountMethod = "PERCENTAGE_DISCOUNT"
)

func (m DiscountMethod) IsValid() bool {
	switch m {
	case DiscountMethodFixedAmountOff, DiscountMethodThresholdAmountOff, DiscountMethodFixedPrice, DiscountMethodPercentageDiscount:
		return true
	default:
		return false
	}
}

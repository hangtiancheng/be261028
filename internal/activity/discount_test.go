package activity

import (
	"testing"

	"github.com/hangtiancheng/be261028/internal/api"
	"github.com/hangtiancheng/be261028/internal/types"
	"github.com/shopspring/decimal"
)

func TestDiscountPrice(t *testing.T) {
	cases := []struct {
		name       string
		method     types.DiscountMethod
		expression string
		original   int64
		want       string
	}{
		{"fixed amount off", types.DiscountMethodFixedAmountOff, "20", 100, "80"},
		{"fixed amount off with price floor", types.DiscountMethodFixedAmountOff, "20", 10, "0.01"},
		{"threshold met", types.DiscountMethodThresholdAmountOff, "100,20", 100, "80"},
		{"threshold unmet", types.DiscountMethodThresholdAmountOff, "100,20", 50, "50"},
		{"fixed price", types.DiscountMethodFixedPrice, "80", 200, "80"},
		{"percentage discount", types.DiscountMethodPercentageDiscount, "0.8", 200, "160"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := discountPrice(tc.method, tc.expression, decimal.NewFromInt(tc.original))
			if err != nil {
				t.Fatal(err)
			}
			if !got.Equal(decimal.RequireFromString(tc.want)) {
				t.Errorf("payable price = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestValidateDiscountInfoRejectsUnsupportedMethodsAndInvalidExpressions(t *testing.T) {
	for _, discount := range []DiscountInfo{
		{DiscountName: "Unknown method", DiscountMethod: "UNKNOWN", DiscountExpression: "20"},
		{DiscountName: "Missing discount value", DiscountMethod: types.DiscountMethodFixedPrice},
		{DiscountName: "Missing threshold amount", DiscountMethod: types.DiscountMethodThresholdAmountOff, DiscountExpression: "100"},
		{DiscountName: "Extra separator", DiscountMethod: types.DiscountMethodThresholdAmountOff, DiscountExpression: "100,20,"},
		{DiscountName: "Invalid percentage", DiscountMethod: types.DiscountMethodPercentageDiscount, DiscountExpression: "twenty percent"},
	} {
		if err := validateDiscountInfo(&discount); err == nil {
			t.Errorf("expected error for %s", discount.DiscountName)
		}
	}
}

func TestGroupBuyActivityDiscountVisibility(t *testing.T) {
	// Scope 1 restricts visibility and scope 2 restricts participation.
	cases := []struct {
		tagScope string
		visible  bool
		enable   bool
	}{
		{"", true, true},
		{"1", false, true},
		{"2", true, false},
		{"1,2", false, false},
		{"2,1", false, false},
		{"0,2", true, false},
	}
	for _, c := range cases {
		vo := &api.GroupBuyActivityDiscountVO{TagScope: c.tagScope}
		if got := vo.IsVisible(); got != c.visible {
			t.Errorf("IsVisible(tagScope=%q) = %v, want %v", c.tagScope, got, c.visible)
		}
		if got := vo.IsEnable(); got != c.enable {
			t.Errorf("IsEnable(tagScope=%q) = %v, want %v", c.tagScope, got, c.enable)
		}
	}
}

func TestDiscountBoundaries(t *testing.T) {
	for _, s := range []string{"0", "0.000000", "1.1", "0.9999999", "1e-1", "-1"} {
		if _, _, err := parseDiscountExpression(types.DiscountMethodPercentageDiscount, s); err == nil {
			t.Errorf("accepted fraction %q", s)
		}
	}
	for _, s := range []string{"1.234", "-1", "0", "999999999", "1e9999999", "1,2"} {
		if _, _, err := parseDiscountExpression(types.DiscountMethodFixedPrice, s); err == nil {
			t.Errorf("accepted price %q", s)
		}
	}
	got, err := discountPrice(types.DiscountMethodFixedPrice, "99", types.MustMoney("9.99"))
	if err != nil || !got.Equal(types.MustMoney("9.99")) {
		t.Fatalf("fixed price increased cost: %v %v", got, err)
	}
}

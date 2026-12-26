package types

import (
	"database/sql/driver"
	"errors"
	"regexp"
	"strings"

	"github.com/shopspring/decimal"
)

var moneyPattern = regexp.MustCompile(`^[0-9]{1,8}(\.[0-9]{1,2})?$`)

// Money uses decimal arithmetic and serializes with two decimal places.
type Money struct {
	decimal.Decimal
}

// NewMoney wraps a decimal as a Money value.
func NewMoney(d decimal.Decimal) Money { return Money{Decimal: d} }

// MarshalJSON emits a bare JSON number with two decimal places.
func (m Money) MarshalJSON() ([]byte, error) {
	return []byte(m.Decimal.StringFixed(2)), nil
}

// UnmarshalJSON accepts a JSON number or a quoted string.
func (m *Money) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(strings.Trim(string(data), `"`))
	if s == "" || s == "null" {
		m.Decimal = decimal.Decimal{}
		return nil
	}
	d, err := ParseMoney(s)
	if err != nil {
		return err
	}
	m.Decimal = d
	return nil
}

// Value implements driver.Valuer for database writes.
func (m Money) Value() (driver.Value, error) { return m.Decimal.Value() }

// Scan implements sql.Scanner for database reads.
func (m *Money) Scan(src any) error { return m.Decimal.Scan(src) }

// MinPayPrice is the lowest payable amount (a minimum of one cent) used by every
// discount strategy when a calculation would otherwise drop to zero or below.
var MinPayPrice = decimal.RequireFromString("0.01")

// ParseMoney parses a decimal amount string, returning an error on malformed input.
func ParseMoney(s string) (decimal.Decimal, error) {
	if !moneyPattern.MatchString(s) {
		return decimal.Zero, errors.New("expected a non-negative amount with up to eight integer and two fractional digits")
	}
	return decimal.NewFromString(s)
}

// MustMoney parses a decimal amount string and panics on malformed input. It is
// intended for constants and trusted configuration only.
func MustMoney(s string) decimal.Decimal {
	return decimal.RequireFromString(s)
}

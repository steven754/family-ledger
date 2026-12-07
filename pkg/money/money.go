package money

import (
	"errors"
	"math/big"
)

// Base converts integer minor units using integer millionths, rounding half up.
func Base(amount, rate int64) (int64, error) {
	if amount <= 0 || amount > 1_000_000_000_000 || rate <= 0 || rate > 1_000_000_000 {
		return 0, errors.New("amount or rate outside supported range")
	}
	v := new(big.Int).Mul(big.NewInt(amount), big.NewInt(rate))
	v.Add(v, big.NewInt(500_000))
	v.Div(v, big.NewInt(1_000_000))
	if !v.IsInt64() || v.Int64() > 1_000_000_000_000 {
		return 0, errors.New("base amount too large")
	}
	return v.Int64(), nil
}

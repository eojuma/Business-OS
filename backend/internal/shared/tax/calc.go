// Package tax contains the integer-only tax calculations shared by sales,
// purchases and reporting. Rates are stored in basis points (16% = 1600) so no
// floating point value ever reaches a monetary column.
package tax

import (
	"errors"
	"math/big"
)

const basisPoints = int64(10000)

var (
	ErrInvalidAmount = errors.New("tax amount cannot be negative")
	ErrInvalidRate   = errors.New("tax rate must be between 0 and 10000 basis points")
	ErrInvalidParts  = errors.New("proration parts must be positive and not exceed the whole")
)

// Line computes the net, tax and gross amount for a line quantity at the given
// rate. When inclusive is true, unitAmount is treated as tax-inclusive; when
// false, unitAmount is the net price and tax is added.
//
// Tax is rounded half-up once per line. Document totals must sum the resulting
// integer values rather than re-rounding a document total.
func Line(unitAmount, quantity, rateBps int64, inclusive bool) (net, taxAmount, gross int64, err error) {
	if unitAmount < 0 {
		return 0, 0, 0, ErrInvalidAmount
	}
	if quantity <= 0 {
		return 0, 0, 0, ErrInvalidParts
	}
	if rateBps < 0 || rateBps > basisPoints {
		return 0, 0, 0, ErrInvalidRate
	}
	if unitAmount > 0 && quantity > (1<<63-1)/unitAmount {
		return 0, 0, 0, ErrInvalidAmount
	}
	base := unitAmount * quantity
	if rateBps == 0 {
		return base, 0, base, nil
	}
	if inclusive {
		gross = base
		taxAmount = roundDiv(mulDiv(base, rateBps), basisPoints+rateBps)
		return gross - taxAmount, taxAmount, gross, nil
	}
	net = base
	taxAmount = roundDiv(mulDiv(net, rateBps), basisPoints)
	if taxAmount > (1<<63-1)-net {
		return 0, 0, 0, ErrInvalidAmount
	}
	return net, taxAmount, net + taxAmount, nil
}

// Prorate returns the rounded share of total for part/whole. It is used for
// partial returns and partial receiving. Callers that reverse a value in
// several steps should prorate the cumulative quantity and subtract the
// previously reversed share to avoid rounding drift.
func Prorate(total, part, whole int64) (int64, error) {
	if total < 0 || part < 0 {
		return 0, ErrInvalidAmount
	}
	if whole <= 0 || part > whole {
		return 0, ErrInvalidParts
	}
	if part == whole || total == 0 {
		return total, nil
	}
	return roundDiv(mulDiv(total, part), whole), nil
}

// mulDiv returns value*factor using big integers so the intermediate product
// cannot overflow before the division.
func mulDiv(value, factor int64) *big.Int {
	return new(big.Int).Mul(big.NewInt(value), big.NewInt(factor))
}

// roundDiv rounds a non-negative rational value half-up to an int64.
func roundDiv(numerator *big.Int, denominator int64) int64 {
	den := big.NewInt(denominator)
	half := new(big.Int).Rsh(den, 1)
	sum := new(big.Int).Add(numerator, half)
	quotient := new(big.Int).Quo(sum, den)
	return quotient.Int64()
}

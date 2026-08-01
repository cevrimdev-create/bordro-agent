package money

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/bits"
	"strconv"
	"strings"
)

const (
	moneyScale int64 = 100
	rateScale  int64 = 1_000_000
	maxInt64   int64 = int64(^uint64(0) >> 1)
	minInt64   int64 = -maxInt64 - 1
)

var ErrOverflow = errors.New("money arithmetic overflows int64")

// Money is a Turkish lira amount stored as kuruş. It deliberately avoids
// floating-point arithmetic so that the same input always produces the same
// result.
type Money int64

func Parse(value string) (Money, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, errors.New("money value is empty")
	}

	sign := int64(1)
	if value[0] == '-' {
		sign = -1
		value = value[1:]
	} else if value[0] == '+' {
		value = value[1:]
	}
	if value == "" {
		return 0, errors.New("money value has no digits")
	}

	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" {
		return 0, fmt.Errorf("invalid money value %q", value)
	}
	if len(parts) == 1 {
		parts = append(parts, "")
	}
	if len(parts[1]) > 2 {
		return 0, fmt.Errorf("money value %q has more than two decimal places", value)
	}
	for len(parts[1]) < 2 {
		parts[1] += "0"
	}

	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid money whole part %q: %w", parts[0], err)
	}
	fraction, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid money fraction %q: %w", parts[1], err)
	}
	if whole > (int64(^uint64(0)>>1)-fraction)/moneyScale {
		return 0, errors.New("money value overflows int64")
	}
	return Money(sign * (whole*moneyScale + fraction)), nil
}

func (m Money) String() string {
	sign := ""
	value := magnitude(int64(m))
	if m < 0 {
		sign = "-"
	}
	return fmt.Sprintf("%s%d.%02d", sign, value/uint64(moneyScale), value%uint64(moneyScale))
}

func (m Money) MarshalJSON() ([]byte, error) {
	return json.Marshal(m.String())
}

func (m *Money) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if bytes.Equal(data, []byte("null")) {
		return errors.New("money value cannot be null")
	}
	if len(data) > 0 && data[0] == '"' {
		var value string
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		parsed, err := Parse(value)
		if err != nil {
			return err
		}
		*m = parsed
		return nil
	}
	return errors.New("money values must be JSON strings")
}

func (m Money) AddChecked(other Money) (Money, error) {
	left, right := int64(m), int64(other)
	if (right > 0 && left > maxInt64-right) || (right < 0 && left < minInt64-right) {
		return 0, ErrOverflow
	}
	return Money(left + right), nil
}

func (m Money) SubChecked(other Money) (Money, error) {
	left, right := int64(m), int64(other)
	if (right < 0 && left > maxInt64+right) || (right > 0 && left < minInt64+right) {
		return 0, ErrOverflow
	}
	return Money(left - right), nil
}

func (m Money) MulIntChecked(multiplier int64) (Money, error) {
	value := int64(m)
	if value == 0 || multiplier == 0 {
		return 0, nil
	}
	if (value == minInt64 && multiplier == -1) || (multiplier == minInt64 && value == -1) {
		return 0, ErrOverflow
	}
	result := value * multiplier
	if result/multiplier != value {
		return 0, ErrOverflow
	}
	return Money(result), nil
}

func Max(a, b Money) Money {
	if a > b {
		return a
	}
	return b
}

func Min(a, b Money) Money {
	if a < b {
		return a
	}
	return b
}

// Rate is a decimal rate represented in parts per million. For example,
// 0.14 is stored as 140000 and 0.00759 as 7590.
type Rate int64

func ParseRate(value string) (Rate, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, errors.New("rate value is empty")
	}

	sign := int64(1)
	if value[0] == '-' {
		sign = -1
		value = value[1:]
	} else if value[0] == '+' {
		value = value[1:]
	}
	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" {
		return 0, fmt.Errorf("invalid rate value %q", value)
	}
	if len(parts) == 1 {
		parts = append(parts, "")
	}
	if len(parts[1]) > 6 {
		return 0, fmt.Errorf("rate value %q has more than six decimal places", value)
	}
	for len(parts[1]) < 6 {
		parts[1] += "0"
	}

	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid rate whole part %q: %w", parts[0], err)
	}
	fraction, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid rate fraction %q: %w", parts[1], err)
	}
	if whole > (int64(^uint64(0)>>1)-fraction)/rateScale {
		return 0, errors.New("rate value overflows int64")
	}
	return Rate(sign * (whole*rateScale + fraction)), nil
}

func (r Rate) String() string {
	sign := ""
	value := magnitude(int64(r))
	if r < 0 {
		sign = "-"
	}
	whole := value / uint64(rateScale)
	fraction := fmt.Sprintf("%06d", value%uint64(rateScale))
	fraction = strings.TrimRight(fraction, "0")
	if fraction == "" {
		return fmt.Sprintf("%s%d", sign, whole)
	}
	return fmt.Sprintf("%s%d.%s", sign, whole, fraction)
}

func (r Rate) MarshalJSON() ([]byte, error) {
	return json.Marshal(r.String())
}

func (r *Rate) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '"' {
		return errors.New("rate values must be JSON strings")
	}
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	parsed, err := ParseRate(value)
	if err != nil {
		return err
	}
	*r = parsed
	return nil
}

// MultiplyChecked rounds half up to the nearest kuruş and reports when the
// rounded result cannot be represented by Money. The intermediate product is
// calculated at 128-bit width so large, otherwise valid Money values do not
// wrap before division by the rate scale.
func (r Rate) MultiplyChecked(value Money) (Money, error) {
	negative := (r < 0) != (value < 0)
	high, low := bits.Mul64(magnitude(int64(value)), magnitude(int64(r)))
	low, carry := bits.Add64(low, uint64(rateScale/2), 0)
	high, carry = bits.Add64(high, 0, carry)
	if carry != 0 || high >= uint64(rateScale) {
		return 0, ErrOverflow
	}

	quotient, _ := bits.Div64(high, low, uint64(rateScale))
	if negative {
		if quotient > uint64(maxInt64)+1 {
			return 0, ErrOverflow
		}
		if quotient == uint64(maxInt64)+1 {
			return Money(minInt64), nil
		}
		return Money(-int64(quotient)), nil
	}
	if quotient > uint64(maxInt64) {
		return 0, ErrOverflow
	}
	return Money(quotient), nil
}

func magnitude(value int64) uint64 {
	if value < 0 {
		return uint64(-(value + 1)) + 1
	}
	return uint64(value)
}

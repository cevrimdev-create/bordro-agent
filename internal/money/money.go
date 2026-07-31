package money

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	moneyScale int64 = 100
	rateScale  int64 = 1_000_000
)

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
	value := int64(m)
	if value < 0 {
		sign = "-"
		value = -value
	}
	return fmt.Sprintf("%s%d.%02d", sign, value/moneyScale, value%moneyScale)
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

func (m Money) Add(other Money) Money {
	return Money(int64(m) + int64(other))
}

func (m Money) Sub(other Money) Money {
	return Money(int64(m) - int64(other))
}

func (m Money) MulInt(multiplier int64) Money {
	return Money(int64(m) * multiplier)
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
	value := int64(r)
	if value < 0 {
		sign = "-"
		value = -value
	}
	whole := value / rateScale
	fraction := fmt.Sprintf("%06d", value%rateScale)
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

// Multiply rounds half up to the nearest kuruş.
func (r Rate) Multiply(value Money) Money {
	numerator := int64(value) * int64(r)
	if numerator >= 0 {
		return Money((numerator + rateScale/2) / rateScale)
	}
	return Money((numerator - rateScale/2) / rateScale)
}

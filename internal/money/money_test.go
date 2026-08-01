package money

import (
	"errors"
	"testing"
)

func TestCheckedArithmeticRejectsOverflow(t *testing.T) {
	tests := []struct {
		name string
		call func() error
	}{
		{
			name: "add",
			call: func() error {
				_, err := Money(maxInt64).AddChecked(1)
				return err
			},
		},
		{
			name: "subtract",
			call: func() error {
				_, err := Money(minInt64).SubChecked(1)
				return err
			},
		},
		{
			name: "multiply integer",
			call: func() error {
				_, err := Money(maxInt64).MulIntChecked(2)
				return err
			},
		},
		{
			name: "multiply rate",
			call: func() error {
				_, err := Rate(2 * rateScale).MultiplyChecked(Money(maxInt64))
				return err
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.call(); !errors.Is(err, ErrOverflow) {
				t.Fatalf("got error %v, want ErrOverflow", err)
			}
		})
	}
}

func TestCheckedArithmeticAtRepresentableBoundaries(t *testing.T) {
	if got, err := Money(maxInt64 - 1).AddChecked(1); err != nil || got != Money(maxInt64) {
		t.Fatalf("checked add: got %v, %v", got, err)
	}
	if got, err := Money(minInt64 + 1).SubChecked(1); err != nil || got != Money(minInt64) {
		t.Fatalf("checked subtract: got %v, %v", got, err)
	}
	if got, err := Money(maxInt64 / 2).MulIntChecked(2); err != nil || got != Money((maxInt64/2)*2) {
		t.Fatalf("checked multiply: got %v, %v", got, err)
	}
}

func TestRateMultiplyCheckedRoundsHalfUp(t *testing.T) {
	rate, err := ParseRate("0.15")
	if err != nil {
		t.Fatalf("parse rate: %v", err)
	}

	for _, test := range []struct {
		name  string
		value Money
		want  Money
	}{
		{name: "positive half", value: 10, want: 2},
		{name: "negative half", value: -10, want: -2},
		{name: "below half", value: 9, want: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := rate.MultiplyChecked(test.value)
			if err != nil {
				t.Fatalf("multiply: %v", err)
			}
			if got != test.want {
				t.Fatalf("got %d, want %d", got, test.want)
			}
		})
	}
}

func TestStringHandlesMinimumInt64(t *testing.T) {
	if got, want := Money(minInt64).String(), "-92233720368547758.08"; got != want {
		t.Fatalf("Money.String(): got %q, want %q", got, want)
	}
	if got, want := Rate(minInt64).String(), "-9223372036854.775808"; got != want {
		t.Fatalf("Rate.String(): got %q, want %q", got, want)
	}
}

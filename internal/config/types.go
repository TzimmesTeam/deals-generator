package config

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

const DateLayout = "2006-01-02"

type Date struct {
	time.Time
}

func (d *Date) UnmarshalText(text []byte) error {
	value := strings.TrimSpace(string(text))
	for _, layout := range []string{DateLayout, "02.01.2006"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			d.Time = parsed
			return nil
		}
	}
	return fmt.Errorf("invalid date %q: expected YYYY-MM-DD or DD.MM.YYYY", value)
}

// Term — срок вида 15d, 2w, 6m, 1q, 30y. Месяцы и годы считаются по календарю.
type Term struct {
	N    int
	Unit byte
}

func ParseTerm(value string) (Term, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if len(value) < 2 {
		return Term{}, fmt.Errorf("invalid term %q", value)
	}
	unit := value[len(value)-1]
	n, err := strconv.Atoi(value[:len(value)-1])
	if err != nil || n < 0 || !strings.ContainsRune("dwmqy", rune(unit)) {
		return Term{}, fmt.Errorf("invalid term %q: expected <number><d|w|m|q|y>", value)
	}
	return Term{N: n, Unit: unit}, nil
}

func (t *Term) UnmarshalText(text []byte) error {
	parsed, err := ParseTerm(string(text))
	if err != nil {
		return err
	}
	*t = parsed
	return nil
}

func (t Term) String() string {
	return strconv.Itoa(t.N) + string(t.Unit)
}

func (t Term) Add(date time.Time, sign int) time.Time {
	n := t.N * sign
	switch t.Unit {
	case 'd':
		return date.AddDate(0, 0, n)
	case 'w':
		return date.AddDate(0, 0, 7*n)
	case 'm':
		return date.AddDate(0, n, 0)
	case 'q':
		return date.AddDate(0, 3*n, 0)
	default:
		return date.AddDate(n, 0, 0)
	}
}

type TermRange struct {
	Min Term `yaml:"min"`
	Max Term `yaml:"max"`
}

type TermBucket struct {
	Min   Term     `yaml:"min"`
	Max   Term     `yaml:"max"`
	Share *float64 `yaml:"share"`
}

type FloatRange struct {
	Min float64 `yaml:"min"`
	Max float64 `yaml:"max"`
}

func (r FloatRange) validate(name string) error {
	if math.IsNaN(r.Min) || math.IsNaN(r.Max) || r.Min > r.Max {
		return fmt.Errorf("%s: min must not exceed max", name)
	}
	return nil
}

type IntRange struct {
	Min int `yaml:"min"`
	Max int `yaml:"max"`
}

func (r IntRange) validate(name string) error {
	if r.Min < 1 || r.Min > r.Max {
		return fmt.Errorf("%s: expected 1 <= min <= max", name)
	}
	return nil
}

// Weights — относительные веса вариантов; нормируются, сумма не обязана быть 1.
type Weights map[string]float64

func (w Weights) Keys() []string {
	keys := make([]string, 0, len(w))
	for key := range w {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (w Weights) validate(name string, check func(string) error) error {
	if len(w) == 0 {
		return fmt.Errorf("%s: at least one value is required", name)
	}
	total := 0.0
	for _, key := range w.Keys() {
		weight := w[key]
		if math.IsNaN(weight) || weight < 0 {
			return fmt.Errorf("%s: weight of %q must be >= 0", name, key)
		}
		if check != nil {
			if err := check(key); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
		total += weight
	}
	if total <= 0 {
		return fmt.Errorf("%s: weights sum must be positive", name)
	}
	return nil
}

func validShare(name string, value float64) error {
	if math.IsNaN(value) || value < 0 || value > 1 {
		return fmt.Errorf("%s must be within [0, 1]", name)
	}
	return nil
}

// CheckPeriod повторяет parsePeriod из data-prep: NM, NY, NQ, ND, NW или ENDDATE.
func CheckPeriod(value string) error {
	if value == "ENDDATE" {
		return nil
	}
	return checkPeriodMagnitude(value)
}

// CheckLag: none (пустое поле) или период со знаком, например -1M.
func CheckLag(value string) error {
	if value == LagNone {
		return nil
	}
	return checkPeriodMagnitude(strings.TrimPrefix(value, "-"))
}

const LagNone = "none"

func checkPeriodMagnitude(value string) error {
	if len(value) < 2 || !strings.ContainsRune("MYQDW", rune(value[len(value)-1])) {
		return fmt.Errorf("invalid period %q", value)
	}
	n, err := strconv.Atoi(value[:len(value)-1])
	if err != nil || n <= 0 {
		return fmt.Errorf("invalid period %q", value)
	}
	return nil
}

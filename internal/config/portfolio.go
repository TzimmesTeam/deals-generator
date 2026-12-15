package config

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/TzimmesTeam/deals-generator/internal/model"
)

type Portfolio struct {
	Path string `yaml:"-"`

	Name        string `yaml:"name"`
	Seed        uint64 `yaml:"seed"`
	Deals       int    `yaml:"deals"`
	ReportDate  Date   `yaml:"report_date"`
	DealIDStart int64  `yaml:"deal_id_start"`
	Workers     int    `yaml:"workers"`

	DiscriminatorMix Weights      `yaml:"discriminator_mix"`
	RemainingTerm    []TermBucket `yaml:"remaining_term"`
	DealAge          TermRange    `yaml:"deal_age"`

	Currencies    Weights    `yaml:"currencies"`
	Amount        FloatRange `yaml:"amount"`
	FixedRate     FloatRange `yaml:"fixed_rate"`
	DayConvention Weights    `yaml:"day_convention"`
	Products      Products   `yaml:"products"`
	PaymentRules  Rules      `yaml:"payment_rules"`

	Liabilities       Share             `yaml:"liabilities"`
	StartPrincipal    RatioBlock        `yaml:"start_principal"`
	AccruedInterest   RatioBlock        `yaml:"accrued_interest"`
	FloatRate         FloatRate         `yaml:"float_rate"`
	CapFloor          CapFloor          `yaml:"cap_floor"`
	RepricingSchedule RepricingSchedule `yaml:"repricing_schedule"`
	PrincipalSchedule PrincipalSchedule `yaml:"principal_schedule"`
	Subsidy           Subsidy           `yaml:"subsidy"`

	InvalidShare float64 `yaml:"invalid_share"`
	Output       Output  `yaml:"output"`
}

type Share struct {
	Share float64 `yaml:"share"`
}

type RatioBlock struct {
	Share    float64 `yaml:"share"`
	MaxRatio float64 `yaml:"max_ratio"`
}

type Product struct {
	Name          string  `yaml:"product"`
	BehaviorModel string  `yaml:"behavior_model"`
	Weight        float64 `yaml:"weight"`
}

type Products struct {
	Assets      []Product `yaml:"assets"`
	Liabilities []Product `yaml:"liabilities"`
}

type Rules struct {
	RegularPeriod        Weights `yaml:"regular_period"`
	InterestPeriod       Weights `yaml:"interest_period"`
	DayNumShare          float64 `yaml:"day_num_share"`
	RGMWithoutRulesShare float64 `yaml:"rgm_without_rules_share"`
	SimpleEndDateShare   float64 `yaml:"simple_enddate_share"`
}

type FloatRate struct {
	Share           float64    `yaml:"share"`
	Indicators      Weights    `yaml:"indicators"`
	BaseRate        FloatRange `yaml:"base_rate"`
	Spread          FloatRange `yaml:"spread"`
	RepricingPeriod Weights    `yaml:"repricing_period"`
	Lag             Weights    `yaml:"lag"`
}

type CapFloor struct {
	Share float64    `yaml:"share"`
	Cap   FloatRange `yaml:"cap"`
	Floor FloatRange `yaml:"floor"`
}

type RepricingSchedule struct {
	Share  float64  `yaml:"share"`
	Points IntRange `yaml:"points"`
}

type PrincipalSchedule struct {
	Share              float64  `yaml:"share"`
	Payments           IntRange `yaml:"payments"`
	InterestDatesShare float64  `yaml:"interest_dates_share"`
}

type Subsidy struct {
	Share           float64    `yaml:"share"`
	RateType        Weights    `yaml:"rate_type"`
	Rate            FloatRange `yaml:"rate"`
	PaymentPeriod   Weights    `yaml:"payment_period"`
	Indicators      Weights    `yaml:"indicators"`
	RepricingPeriod Weights    `yaml:"repricing_period"`
	CoeffIndex      FloatRange `yaml:"coeff_index"`
	Lag             Weights    `yaml:"lag"`
	CapFloor        CapFloor   `yaml:"cap_floor"`
	FirstEventShare float64    `yaml:"first_event_share"`
}

type Output struct {
	Source     string `yaml:"source"`
	IngestDate string `yaml:"ingest_date"`
	SnapshotID string `yaml:"snapshot_id"`
	FileName   string `yaml:"file_name"`
}

// LoadPortfolio читает YAML строго: опечатка в имени параметра — ошибка, а не молча проигнорированное поле.
func LoadPortfolio(path string) (*Portfolio, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- путь к конфигу задаёт пользователь.
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	cfg := &Portfolio{}
	if err := decoder.Decode(cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	cfg.Path = path
	if dir := os.Getenv("GENERATOR_MARKET_DIR"); dir != "" {
		if err := cfg.applyMarket(dir); err != nil {
			return nil, fmt.Errorf("market snapshot: %w", err)
		}
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid config %s: %w", path, err)
	}
	return cfg, nil
}

var safeSegment = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func (p *Portfolio) Validate() error {
	return errors.Join(
		p.validateBasics(),
		p.validateMix(),
		p.validateTerms(),
		p.validateCommon(),
		p.validateRules(),
		p.validateOptional(),
		p.validateSubsidy(),
		p.validateOutput(),
	)
}

func (p *Portfolio) validateBasics() error {
	var errs []error
	if !safeSegment.MatchString(p.Name) {
		errs = append(errs, fmt.Errorf("name must match %s", safeSegment))
	}
	if p.Deals < 1 {
		errs = append(errs, fmt.Errorf("deals must be positive"))
	}
	if p.ReportDate.IsZero() {
		errs = append(errs, fmt.Errorf("report_date is required"))
	}
	if p.DealIDStart < 1 || p.DealIDStart > math.MaxInt64-int64(p.Deals) {
		errs = append(errs, fmt.Errorf("deal_id_start must be positive and leave room for all deal ids"))
	}
	if p.Workers < 0 {
		errs = append(errs, fmt.Errorf("workers must be >= 0"))
	}
	errs = append(errs, validShare("invalid_share", p.InvalidShare))
	return errors.Join(errs...)
}

func (p *Portfolio) validateMix() error {
	err := p.DiscriminatorMix.validate("discriminator_mix", func(key string) error {
		if key != model.ANN && key != model.RGM && key != model.SIMPLE {
			return fmt.Errorf("unknown discriminator %q", key)
		}
		return nil
	})
	if err != nil {
		return err
	}
	total := 0.0
	for _, weight := range p.DiscriminatorMix {
		total += weight
	}
	if math.Abs(total-1) > 1e-6 {
		return fmt.Errorf("discriminator_mix shares must sum to 1, got %g", total)
	}
	return nil
}

func (p *Portfolio) validateTerms() error {
	if len(p.RemainingTerm) == 0 {
		return fmt.Errorf("remaining_term: at least one bucket is required")
	}
	var errs []error
	explicit, open := 0.0, 0
	for i, bucket := range p.RemainingTerm {
		name := fmt.Sprintf("remaining_term[%d]", i)
		minDate, maxDate := bucket.Min.Add(p.ReportDate.Time, 1), bucket.Max.Add(p.ReportDate.Time, 1)
		if !minDate.After(p.ReportDate.Time) || !maxDate.After(minDate) {
			errs = append(errs, fmt.Errorf("%s: expected 0 < min < max", name))
		}
		if bucket.Share == nil {
			open++
			continue
		}
		errs = append(errs, validShare(name+".share", *bucket.Share))
		explicit += *bucket.Share
	}
	switch {
	case open > 1:
		errs = append(errs, fmt.Errorf("remaining_term: only one bucket may omit share"))
	case explicit > 1+1e-6:
		errs = append(errs, fmt.Errorf("remaining_term: shares sum to %g > 1", explicit))
	case open == 0 && math.Abs(explicit-1) > 1e-6:
		errs = append(errs, fmt.Errorf("remaining_term: shares must sum to 1, got %g", explicit))
	}
	if p.DealAge.Max.Add(p.ReportDate.Time, -1).After(p.DealAge.Min.Add(p.ReportDate.Time, -1)) {
		errs = append(errs, fmt.Errorf("deal_age: min must not exceed max"))
	}
	return errors.Join(errs...)
}

var dayConventions = map[string]bool{
	"ACT/ACT": true, "ACT/ACT ISDA": true, "ACT/365": true, "ACT/360": true, "30/360": true, "30E/360": true,
}

func (p *Portfolio) validateCommon() error {
	errs := []error{
		p.Currencies.validate("currencies", func(key string) error {
			if _, ok := currencyCodes[key]; !ok {
				return fmt.Errorf("unknown ISO 4217 currency %q", key)
			}
			return nil
		}),
		p.DayConvention.validate("day_convention", func(key string) error {
			if !dayConventions[key] {
				return fmt.Errorf("unknown day convention %q", key)
			}
			return nil
		}),
		p.Amount.validate("amount"),
		p.FixedRate.validate("fixed_rate"),
		validateProducts("products.assets", p.Products.Assets),
		validShare("liabilities.share", p.Liabilities.Share),
	}
	if p.Amount.Min <= 0 {
		errs = append(errs, fmt.Errorf("amount.min must be positive"))
	}
	if p.Liabilities.Share > 0 {
		errs = append(errs, validateProducts("products.liabilities", p.Products.Liabilities))
	}
	return errors.Join(errs...)
}

func validateProducts(name string, products []Product) error {
	if len(products) == 0 {
		return fmt.Errorf("%s: at least one product is required", name)
	}
	total := 0.0
	for i, product := range products {
		if product.Weight < 0 || math.IsNaN(product.Weight) {
			return fmt.Errorf("%s[%d]: weight must be >= 0", name, i)
		}
		total += product.Weight
	}
	if total <= 0 {
		return fmt.Errorf("%s: weights sum must be positive", name)
	}
	return nil
}

func (p *Portfolio) validateRules() error {
	r := p.PaymentRules
	return errors.Join(
		r.RegularPeriod.validate("payment_rules.regular_period", checkRegularPeriod),
		r.InterestPeriod.validate("payment_rules.interest_period", CheckPeriod),
		validShare("payment_rules.day_num_share", r.DayNumShare),
		validShare("payment_rules.rgm_without_rules_share", r.RGMWithoutRulesShare),
		validShare("payment_rules.simple_enddate_share", r.SimpleEndDateShare),
	)
}

func checkRegularPeriod(value string) error {
	if value == model.EndDate {
		return fmt.Errorf("ENDDATE is set by simple_enddate_share, not regular_period")
	}
	return CheckPeriod(value)
}

func (p *Portfolio) validateOptional() error {
	errs := []error{
		validShare("start_principal.share", p.StartPrincipal.Share),
		validShare("accrued_interest.share", p.AccruedInterest.Share),
		validShare("float_rate.share", p.FloatRate.Share),
		validShare("cap_floor.share", p.CapFloor.Share),
		validShare("repricing_schedule.share", p.RepricingSchedule.Share),
		validShare("principal_schedule.share", p.PrincipalSchedule.Share),
	}
	if p.StartPrincipal.Share > 0 && p.StartPrincipal.MaxRatio < 1 {
		errs = append(errs, fmt.Errorf("start_principal.max_ratio must be >= 1"))
	}
	if p.AccruedInterest.Share > 0 && (p.AccruedInterest.MaxRatio <= 0 || p.AccruedInterest.MaxRatio > 1) {
		errs = append(errs, fmt.Errorf("accrued_interest.max_ratio must be within (0, 1]"))
	}
	if p.FloatRate.Share > 0 {
		errs = append(errs, p.FloatRate.validate(), p.CapFloor.validate("cap_floor"))
		if p.RepricingSchedule.Share > 0 {
			errs = append(errs, p.RepricingSchedule.Points.validate("repricing_schedule.points"))
		}
	}
	if p.PrincipalSchedule.Share > 0 {
		errs = append(errs,
			p.PrincipalSchedule.Payments.validate("principal_schedule.payments"),
			validShare("principal_schedule.interest_dates_share", p.PrincipalSchedule.InterestDatesShare))
	}
	return errors.Join(errs...)
}

func (f *FloatRate) validate() error {
	return errors.Join(
		f.Indicators.validate("float_rate.indicators", nil),
		f.BaseRate.validate("float_rate.base_rate"),
		f.Spread.validate("float_rate.spread"),
		f.RepricingPeriod.validate("float_rate.repricing_period", CheckPeriod),
		f.Lag.validate("float_rate.lag", CheckLag),
	)
}

func (c *CapFloor) validate(name string) error {
	if c.Share == 0 {
		return nil
	}
	return errors.Join(
		validShare(name+".share", c.Share),
		c.Cap.validate(name+".cap"),
		c.Floor.validate(name+".floor"),
	)
}

func (p *Portfolio) validateSubsidy() error {
	s := &p.Subsidy
	if err := validShare("subsidy.share", s.Share); err != nil || s.Share == 0 {
		return err
	}
	errs := []error{
		s.RateType.validate("subsidy.rate_type", func(key string) error {
			if key != model.FIXED && key != model.FLOAT {
				return fmt.Errorf("unknown rate type %q", key)
			}
			return nil
		}),
		s.Rate.validate("subsidy.rate"),
		s.PaymentPeriod.validate("subsidy.payment_period", CheckPeriod),
		validShare("subsidy.first_event_share", s.FirstEventShare),
	}
	if s.RateType[model.FLOAT] > 0 {
		errs = append(errs,
			s.Indicators.validate("subsidy.indicators", nil),
			s.RepricingPeriod.validate("subsidy.repricing_period", CheckPeriod),
			s.CoeffIndex.validate("subsidy.coeff_index"),
			s.Lag.validate("subsidy.lag", CheckLag),
			s.CapFloor.validate("subsidy.cap_floor"),
		)
	}
	return errors.Join(errs...)
}

func (p *Portfolio) validateOutput() error {
	o := p.Output
	var errs []error
	if !safeSegment.MatchString(o.Source) {
		errs = append(errs, fmt.Errorf("output.source must match %s", safeSegment))
	}
	if o.IngestDate != "" {
		if _, err := time.Parse(DateLayout, o.IngestDate); err != nil {
			errs = append(errs, fmt.Errorf("output.ingest_date must be YYYY-MM-DD"))
		}
	}
	if o.SnapshotID != "" && !safeSegment.MatchString(o.SnapshotID) {
		errs = append(errs, fmt.Errorf("output.snapshot_id must match %s", safeSegment))
	}
	if !safeSegment.MatchString(o.FileName) || !strings.HasSuffix(strings.ToLower(o.FileName), ".csv") {
		errs = append(errs, fmt.Errorf("output.file_name must be a plain *.csv name"))
	}
	return errors.Join(errs...)
}

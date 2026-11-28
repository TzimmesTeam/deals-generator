package gen

import (
	"math"
	"strconv"
	"strings"

	"github.com/TzimmesTeam/deals-generator/internal/config"
	"github.com/TzimmesTeam/deals-generator/internal/model"
)

const minRate = 0.0001

func (g *Generator) floatRate(d *deal) {
	r, fr := d.r, &g.cfg.FloatRate
	base := uniform(r, fr.BaseRate)
	d.f[model.RateTypeCd] = model.FLOAT
	d.f[model.InterestRate] = fmtRate(math.Max(base+uniform(r, fr.Spread), minRate))
	d.f[model.BaseIndicatorRate] = fmtRate(base)
	d.f[model.BaseIndicator] = g.floatInd.pick(r)
	if lag := g.floatLag.pick(r); lag != config.LagNone {
		d.f[model.IndicatorLagCd] = lag
	}
	if chance(r, g.cfg.RepricingSchedule.Share) {
		g.repricingSchedule(d, fr)
	} else {
		g.setRule(d, model.RepricingRuleStartDttm, model.RepricingRulePeriodCd,
			model.RepricingRuleDayNum, g.floatRep.pick(r))
	}
	if chance(r, g.cfg.CapFloor.Share) {
		setCapFloor(d, &g.cfg.CapFloor, model.CapLimitInterestRate, model.FloorLimitInterestRate)
	}
}

func setCapFloor(d *deal, cf *config.CapFloor, capCol, floorCol int) {
	capRate, floorRate := uniform(d.r, cf.Cap), uniform(d.r, cf.Floor)
	if capRate < floorRate {
		capRate, floorRate = floorRate, capRate
	}
	d.f[capCol] = fmtRate(capRate)
	d.f[floorCol] = fmtRate(floorRate)
}

// repricingSchedule: даты пересмотра на всём сроке сделки; прошлые даты попадают в *_fixed
// (уже зафиксированные ставки), будущие — в прогнозный график ставок.
func (g *Generator) repricingSchedule(d *deal, fr *config.FloatRate) {
	r := d.r
	n := intBetween(r, g.cfg.RepricingSchedule.Points)
	days := distinctDays(r, 0, daysBetween(d.dealDt, d.maturity), n)
	var dates, future, fixed strings.Builder
	for _, offset := range days {
		date := d.dealDt.AddDate(0, 0, offset)
		iso := isoDate(date)
		appendSep(&dates, iso)
		rate := fmtRate(math.Max(uniform(r, fr.BaseRate)+uniform(r, fr.Spread), minRate))
		if date.After(g.report) {
			appendSep(&future, iso+","+rate)
		} else {
			appendSep(&fixed, iso+","+rate)
		}
	}
	d.f[model.RepricingDttmSchedule] = dates.String()
	d.f[model.RepricingDttmRateSchedule] = future.String()
	d.f[model.RepricingDttmRateScheduleFixed] = fixed.String()
}

// principalSchedule: будущие платежи по основному долгу; последний — в дату погашения,
// сумма платежей в копейках ровно равна current_principal_amt.
func (g *Generator) principalSchedule(d *deal) {
	r, ps := d.r, &g.cfg.PrincipalSchedule
	span := daysBetween(g.report, d.maturity)
	n := intBetween(r, ps.Payments)
	days := append(distinctDays(r, 1, span, n-1), span)

	weights := make([]float64, len(days))
	sum := 0.0
	for i := range weights {
		weights[i] = 0.5 + r.Float64()
		sum += weights[i]
	}
	totalCents := int64(math.Round(math.Abs(d.amount) * 100))
	sign := int64(1)
	if d.amount < 0 {
		sign = -1
	}
	var payments, dates strings.Builder
	left := totalCents
	for i, offset := range days {
		cents := left
		if i < len(days)-1 {
			cents = min(int64(float64(totalCents)*weights[i]/sum), left)
		}
		left -= cents
		iso := isoDate(g.report.AddDate(0, 0, offset))
		appendSep(&payments, iso+","+fmtCents(sign*cents))
		appendSep(&dates, iso)
	}
	d.f[model.PrincipalPayment] = payments.String()
	if chance(r, ps.InterestDatesShare) {
		d.f[model.InterestPayment] = dates.String()
	}
}

func (g *Generator) subsidy(d *deal) {
	r, s := d.r, &g.cfg.Subsidy
	kind := g.subType.pick(r)
	d.f[model.SubRateTypeCd] = kind
	d.f[model.SubInterestRate] = fmtRate(uniform(r, s.Rate))
	g.setRule(d, model.SubPaymentRuleStartDttm, model.SubPaymentRulePeriodCd,
		model.SubPaymentRuleDayNum, g.subPay.pick(r))
	flag := 0
	if chance(r, s.FirstEventShare) {
		flag = 1
	}
	d.f[model.SubRepricingRuleFirstEventFlg] = strconv.Itoa(flag)
	if kind != model.FLOAT {
		return
	}
	d.f[model.SubFloatIndicator] = g.subInd.pick(r)
	d.f[model.SubCoeffIndex] = fmtRate(uniform(r, s.CoeffIndex))
	g.setRule(d, model.SubRepricingRuleStartDttm, model.SubRepricingRulePeriodCd,
		model.SubRepricingRuleDayNum, g.subRep.pick(r))
	if lag := g.subLag.pick(r); lag != config.LagNone {
		d.f[model.SubIndicatorLagCd] = lag
	}
	if chance(r, s.CapFloor.Share) {
		setCapFloor(d, &s.CapFloor, model.SubCapLimitInterestRate, model.SubFloorLimitInterestRate)
	}
}

func appendSep(b *strings.Builder, value string) {
	if b.Len() > 0 {
		b.WriteByte(' ')
	}
	b.WriteString(value)
}

package gen

import (
	"math"
	"math/rand/v2"
	"strconv"
	"time"

	"github.com/TzimmesTeam/deals-generator/internal/config"
	"github.com/TzimmesTeam/deals-generator/internal/model"
)

type deal struct {
	r        *rand.Rand
	f        [model.NumColumns]string
	short    bool
	dealDt   time.Time
	maturity time.Time
	amount   float64
}

func (d *deal) reset() {
	d.f = [model.NumColumns]string{}
	d.short = false
}

func (d *deal) appendTo(buf []byte) []byte {
	n := model.NumColumns
	if d.short {
		n--
	}
	for i := range n {
		if i > 0 {
			buf = append(buf, ';')
		}
		buf = append(buf, d.f[i]...)
	}
	return append(buf, '\n')
}

func (g *Generator) fill(d *deal, id int64) (string, int) {
	disc := g.disc.pick(d.r)
	bucket := g.common(d, id, disc)
	if chance(d.r, g.cfg.FloatRate.Share) {
		g.floatRate(d)
	} else {
		d.f[model.RateTypeCd] = model.FIXED
		d.f[model.InterestRate] = fmtRate(uniform(d.r, g.cfg.FixedRate))
	}
	g.paymentRules(d, disc)
	if disc != model.ANN && chance(d.r, g.cfg.PrincipalSchedule.Share) {
		g.principalSchedule(d)
	}
	if chance(d.r, g.cfg.Subsidy.Share) {
		g.subsidy(d)
	}
	return disc, bucket
}

func (g *Generator) common(d *deal, id int64, disc string) int {
	r, c := d.r, g.cfg
	bucket := g.termPick.pick(r)
	term := g.terms[bucket]
	d.maturity = term.lo.AddDate(0, 0, r.IntN(term.span))
	d.dealDt = g.ageMin.AddDate(0, 0, r.IntN(g.ageSpan))

	liability := chance(r, c.Liabilities.Share)
	abs := math.Round(logUniform(r, c.Amount)*100) / 100
	d.amount = abs
	catalog := g.assets
	if liability {
		d.amount = -abs
		catalog = g.liabilities
	}
	product := catalog.items[catalog.w.pick(r)]

	f := &d.f
	f[model.ReportDttm] = g.reportStr
	f[model.DealReportDttm] = g.reportStr
	f[model.Discriminator] = disc
	f[model.DealID] = strconv.FormatInt(id, 10)
	f[model.CurrencyID] = g.currency.pick(r)
	f[model.CurrentPrincipalAmt] = fmtAmount(d.amount)
	f[model.DealDttm] = fmtDate(d.dealDt)
	f[model.MaturityDttm] = fmtDate(d.maturity)
	f[model.DayConventionCd] = g.dayConv.pick(r)
	f[model.Product] = product.Name
	f[model.BehaviorModelCd] = product.BehaviorModel
	if chance(r, c.StartPrincipal.Share) {
		ratio := uniform(r, config.FloatRange{Min: 1, Max: c.StartPrincipal.MaxRatio})
		f[model.StartPrincipalAmt] = fmtAmount(math.Copysign(abs*ratio, d.amount))
	}
	if chance(r, c.AccruedInterest.Share) {
		f[model.AccruedInterest] = fmtAmount(abs * r.Float64() * c.AccruedInterest.MaxRatio)
	}
	return bucket
}

// setRule заполняет тройку start/period/day_num так, как этого требует requireCalendar в data-prep:
// для ENDDATE дата старта не нужна, для остальных периодов — обязательна.
func (g *Generator) setRule(d *deal, startCol, periodCol, dayCol int, period string) {
	d.f[periodCol] = period
	if period == model.EndDate {
		return
	}
	d.f[startCol] = fmtDate(d.dealDt)
	if chance(d.r, g.cfg.PaymentRules.DayNumShare) {
		d.f[dayCol] = strconv.Itoa(1 + d.r.IntN(28))
	}
}

func (g *Generator) paymentRules(d *deal, disc string) {
	rules := &g.cfg.PaymentRules
	switch disc {
	case model.ANN:
		g.setRule(d, model.RegularPaymentRuleStartDttm, model.RegularPaymentRulePeriodCd,
			model.RegularPaymentRuleDayNum, g.regular.pick(d.r))
	case model.RGM:
		if chance(d.r, rules.RGMWithoutRulesShare) {
			return
		}
		g.setRule(d, model.RegularPaymentRuleStartDttm, model.RegularPaymentRulePeriodCd,
			model.RegularPaymentRuleDayNum, g.regular.pick(d.r))
		g.setInterestRule(d)
	case model.SIMPLE:
		g.setInterestRule(d)
		if chance(d.r, rules.SimpleEndDateShare) {
			d.f[model.RegularPaymentRulePeriodCd] = model.EndDate
		}
	}
}

func (g *Generator) setInterestRule(d *deal) {
	g.setRule(d, model.InterestPaymentRuleStartDttm, model.InterestPaymentRulePeriodCd,
		model.InterestPaymentRuleDayNum, g.interest.pick(d.r))
}

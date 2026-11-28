package gen

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	mrand "math/rand/v2"
	"runtime"
	"strings"
	"time"

	"github.com/TzimmesTeam/deals-generator/internal/config"
	"github.com/TzimmesTeam/deals-generator/internal/model"
)

const chunkSize = 10000

type termBucket struct {
	lo   time.Time
	span int
}

type products struct {
	items []config.Product
	w     weighted
}

func newProducts(items []config.Product) products {
	if len(items) == 0 {
		return products{}
	}
	weights := make([]float64, len(items))
	for i := range items {
		weights[i] = items[i].Weight
	}
	return products{items: items, w: newWeighted(weights)}
}

type Generator struct {
	cfg    *config.Portfolio
	seed   uint64
	report time.Time

	reportStr string
	terms     []termBucket
	termPick  weighted
	ageMin    time.Time
	ageSpan   int

	disc, currency, dayConv      *sampler
	regular, interest            *sampler
	floatInd, floatRep, floatLag *sampler
	subType, subPay, subInd      *sampler
	subRep, subLag               *sampler
	assets, liabilities          products
}

type Stats struct {
	Seed            uint64
	Deals           int
	Invalid         int
	ByDiscriminator map[string]int
	ByTermBucket    []int
	Bytes           int64
}

func New(cfg *config.Portfolio) (*Generator, error) {
	seed := cfg.Seed
	if seed == 0 {
		var buf [8]byte
		if _, err := rand.Read(buf[:]); err != nil {
			return nil, fmt.Errorf("random seed: %w", err)
		}
		seed = binary.LittleEndian.Uint64(buf[:]) | 1
	}
	report := cfg.ReportDate.UTC()
	g := &Generator{cfg: cfg, seed: seed, report: report, reportStr: fmtDate(report)}
	g.initTerms()
	g.initSamplers()
	return g, nil
}

func (g *Generator) Seed() uint64 { return g.seed }

func (g *Generator) initTerms() {
	explicit := 0.0
	for _, bucket := range g.cfg.RemainingTerm {
		if bucket.Share != nil {
			explicit += *bucket.Share
		}
	}
	shares := make([]float64, len(g.cfg.RemainingTerm))
	for i, bucket := range g.cfg.RemainingTerm {
		lo, hi := bucket.Min.Add(g.report, 1), bucket.Max.Add(g.report, 1)
		g.terms = append(g.terms, termBucket{lo: lo, span: daysBetween(lo, hi)})
		if bucket.Share != nil {
			shares[i] = *bucket.Share
		} else {
			shares[i] = max(1-explicit, 0)
		}
	}
	g.termPick = newWeighted(shares)
	oldest := g.cfg.DealAge.Max.Add(g.report, -1)
	newest := g.cfg.DealAge.Min.Add(g.report, -1)
	g.ageMin = oldest
	g.ageSpan = daysBetween(oldest, newest) + 1
}

func (g *Generator) initSamplers() {
	c := g.cfg
	g.disc = newSampler(c.DiscriminatorMix)
	g.currency = newSampler(c.Currencies)
	g.dayConv = newSampler(c.DayConvention)
	g.regular = newSampler(c.PaymentRules.RegularPeriod)
	g.interest = newSampler(c.PaymentRules.InterestPeriod)
	g.floatInd = newSampler(c.FloatRate.Indicators)
	g.floatRep = newSampler(c.FloatRate.RepricingPeriod)
	g.floatLag = newSampler(c.FloatRate.Lag)
	g.subType = newSampler(c.Subsidy.RateType)
	g.subPay = newSampler(c.Subsidy.PaymentPeriod)
	g.subInd = newSampler(c.Subsidy.Indicators)
	g.subRep = newSampler(c.Subsidy.RepricingPeriod)
	g.subLag = newSampler(c.Subsidy.Lag)
	g.assets = newProducts(c.Products.Assets)
	g.liabilities = newProducts(c.Products.Liabilities)
}

type chunkOut struct {
	data  []byte
	stats Stats
}

// Write генерирует портфель параллельно по чанкам, но пишет чанки строго по порядку.
// У каждого чанка свой PCG(seed, номер чанка), поэтому файл не зависит от числа воркеров.
func (g *Generator) Write(ctx context.Context, w io.Writer) (Stats, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	workers := g.cfg.Workers
	if workers == 0 {
		workers = runtime.NumCPU()
	}
	chunks := (g.cfg.Deals + chunkSize - 1) / chunkSize
	queue := make(chan chan chunkOut, workers*2)
	sem := make(chan struct{}, workers)
	go func() {
		defer close(queue)
		for i := range chunks {
			result := make(chan chunkOut, 1)
			select {
			case queue <- result:
			case <-ctx.Done():
				return
			}
			sem <- struct{}{}
			go func() {
				defer func() { <-sem }()
				result <- g.chunk(i)
			}()
		}
	}()

	bw := bufio.NewWriterSize(w, 1<<20)
	total := g.newStats()
	header := strings.Join(model.Header[:], ";") + "\n"
	n, err := bw.WriteString(header)
	total.Bytes += int64(n)
	if err != nil {
		return total, fmt.Errorf("write header: %w", err)
	}
	for result := range queue {
		var out chunkOut
		select {
		case out = <-result:
		case <-ctx.Done():
			return total, ctx.Err()
		}
		n, err := bw.Write(out.data)
		total.Bytes += int64(n)
		if err != nil {
			return total, fmt.Errorf("write deals: %w", err)
		}
		total.merge(&out.stats)
	}
	if err := ctx.Err(); err != nil {
		return total, err
	}
	if err := bw.Flush(); err != nil {
		return total, fmt.Errorf("flush deals: %w", err)
	}
	return total, nil
}

func (g *Generator) newStats() Stats {
	return Stats{Seed: g.seed, ByDiscriminator: map[string]int{}, ByTermBucket: make([]int, len(g.terms))}
}

func (s *Stats) merge(other *Stats) {
	s.Deals += other.Deals
	s.Invalid += other.Invalid
	for key, value := range other.ByDiscriminator {
		s.ByDiscriminator[key] += value
	}
	for i, value := range other.ByTermBucket {
		s.ByTermBucket[i] += value
	}
}

func (g *Generator) chunk(index int) chunkOut {
	r := mrand.New(mrand.NewPCG(g.seed, uint64(index))) // #nosec G404 G115 -- index >= 0; тестовые данные, нужна воспроизводимость, а не криптостойкость.
	start := index * chunkSize
	end := min(start+chunkSize, g.cfg.Deals)
	stats := g.newStats()
	buf := make([]byte, 0, (end-start)*320)
	d := &deal{r: r}
	for i := start; i < end; i++ {
		d.reset()
		disc, bucket := g.fill(d, g.cfg.DealIDStart+int64(i))
		stats.Deals++
		stats.ByDiscriminator[disc]++
		stats.ByTermBucket[bucket]++
		if chance(r, g.cfg.InvalidShare) {
			corrupt(d)
			stats.Invalid++
		}
		buf = d.appendTo(buf)
	}
	return chunkOut{data: buf, stats: stats}
}

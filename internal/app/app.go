package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/TzimmesTeam/deals-generator/internal/config"
	"github.com/TzimmesTeam/deals-generator/internal/gen"
	s3storage "github.com/TzimmesTeam/deals-generator/internal/storage/s3"
)

const (
	OutS3    = "s3"
	OutLocal = "local"
)

type Options struct {
	Configs  string
	S3Config string
	Out      string
	LocalDir string
}

type App struct {
	opts   Options
	log    *slog.Logger
	store  *s3storage.Storage
	bucket string
}

func Run(ctx context.Context, opts Options, log *slog.Logger) error {
	portfolios, err := loadPortfolios(opts.Configs)
	if err != nil {
		return err
	}
	a := &App{opts: opts, log: log}
	switch opts.Out {
	case OutS3:
		if err := a.connect(ctx); err != nil {
			return err
		}
	case OutLocal:
	default:
		return fmt.Errorf("unknown -out %q: expected s3 or local", opts.Out)
	}
	for _, portfolio := range portfolios {
		if err := a.generate(ctx, portfolio); err != nil {
			return fmt.Errorf("portfolio %s (%s): %w", portfolio.Name, portfolio.Path, err)
		}
	}
	return nil
}

// loadPortfolios читает и проверяет все конфиги до начала генерации,
// чтобы ошибка в третьем конфиге не обнаружилась после выгрузки первых двух.
func loadPortfolios(list string) ([]*config.Portfolio, error) {
	var paths []string
	for _, item := range strings.Split(list, ",") {
		if item = strings.TrimSpace(item); item != "" {
			paths = append(paths, item)
		}
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("no portfolio configs: pass -config a.yml,b.yml or CONFIG_PATH")
	}
	portfolios := make([]*config.Portfolio, 0, len(paths))
	var errs []error
	for _, p := range paths {
		portfolio, err := config.LoadPortfolio(p)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		portfolios = append(portfolios, portfolio)
	}
	return portfolios, errors.Join(errs...)
}

func (a *App) connect(ctx context.Context) error {
	cfg, err := config.LoadS3(a.opts.S3Config)
	if err != nil {
		return err
	}
	store, err := s3storage.New(ctx, &s3storage.Config{
		Region:          cfg.Region,
		Endpoint:        cfg.Endpoint,
		AccessKeyID:     cfg.AccessKeyID,
		SecretAccessKey: cfg.SecretAccessKey,
		UsePathStyle:    cfg.UsePathStyle,
	})
	if err != nil {
		return err
	}
	if err := store.CheckBucket(ctx, cfg.RawBucket); err != nil {
		return err
	}
	a.store, a.bucket = store, cfg.RawBucket
	return nil
}

func (a *App) generate(ctx context.Context, portfolio *config.Portfolio) error {
	generator, err := gen.New(portfolio)
	if err != nil {
		return err
	}
	key, err := objectKey(portfolio)
	if err != nil {
		return err
	}
	a.log.InfoContext(ctx, "generating portfolio",
		"name", portfolio.Name, "config", portfolio.Path, "deals", portfolio.Deals, "seed", generator.Seed())

	started := time.Now()
	var stats gen.Stats
	var target string
	if a.opts.Out == OutLocal {
		target = filepath.Join(a.opts.LocalDir, filepath.FromSlash(key))
		stats, err = a.writeLocal(ctx, generator, target)
	} else {
		target = "s3://" + a.bucket + "/" + key
		stats, err = a.writeS3(ctx, generator, key)
	}
	if err != nil {
		return err
	}
	a.log.InfoContext(ctx, "portfolio ready",
		"name", portfolio.Name,
		"target", target,
		"seed", stats.Seed,
		"deals", stats.Deals,
		"invalid", stats.Invalid,
		"by_discriminator", stats.ByDiscriminator,
		"by_term_bucket", stats.ByTermBucket,
		"size_mb", fmt.Sprintf("%.1f", float64(stats.Bytes)/(1<<20)),
		"elapsed", time.Since(started).Round(time.Millisecond).String(),
	)
	return nil
}

// objectKey строит ключ RAW ровно в формате parseDelivery из data-prep (4 сегмента).
func objectKey(portfolio *config.Portfolio) (string, error) {
	now := time.Now().UTC()
	out := portfolio.Output
	ingestDate := out.IngestDate
	if ingestDate == "" {
		ingestDate = now.Format(config.DateLayout)
	}
	snapshotID := out.SnapshotID
	if snapshotID == "" {
		var suffix [2]byte
		if _, err := rand.Read(suffix[:]); err != nil {
			return "", fmt.Errorf("snapshot id: %w", err)
		}
		snapshotID = portfolio.Name + "-" + now.Format("20060102150405") + "-" + hex.EncodeToString(suffix[:])
	}
	return path.Join("source="+out.Source, "ingest_date="+ingestDate, "snapshot_id="+snapshotID, out.FileName), nil
}

func (a *App) writeLocal(ctx context.Context, generator *gen.Generator, target string) (gen.Stats, error) {
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return gen.Stats{}, fmt.Errorf("create output dir: %w", err)
	}
	file, err := os.Create(target) // #nosec G304 -- путь собран из проверенных сегментов конфига.
	if err != nil {
		return gen.Stats{}, fmt.Errorf("create output file: %w", err)
	}
	stats, writeErr := generator.Write(ctx, file)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		_ = os.Remove(target)
		return stats, err
	}
	return stats, nil
}

// writeS3: как и data-prep, сначала пишем во временный файл, затем PutObject с известным размером.
func (a *App) writeS3(ctx context.Context, generator *gen.Generator, key string) (gen.Stats, error) {
	file, err := os.CreateTemp("", "deals-*.csv")
	if err != nil {
		return gen.Stats{}, fmt.Errorf("create temp file: %w", err)
	}
	defer func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
	}()
	stats, err := generator.Write(ctx, file)
	if err != nil {
		return stats, err
	}
	if _, err := file.Seek(0, 0); err != nil {
		return stats, fmt.Errorf("rewind temp file: %w", err)
	}
	a.log.InfoContext(ctx, "uploading portfolio", "bucket", a.bucket, "key", key, "bytes", stats.Bytes)
	if err := a.store.Put(ctx, a.bucket, key, file, stats.Bytes, "text/csv"); err != nil {
		return stats, err
	}
	return stats, nil
}

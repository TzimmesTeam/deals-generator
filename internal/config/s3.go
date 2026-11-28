package config

import (
	"fmt"

	"github.com/ilyakaznacheev/cleanenv"
)

// S3 — подключение к хранилищу; имена env совпадают с data-prep, чтобы переиспользовать те же секреты.
type S3 struct {
	Region          string `yaml:"region" env:"S3_REGION"`
	Endpoint        string `yaml:"endpoint" env:"S3_ENDPOINT"`
	AccessKeyID     string `yaml:"access_key_id" env:"S3_ACCESS_KEY_ID"`
	SecretAccessKey string `yaml:"secret_access_key" env:"S3_SECRET_ACCESS_KEY"`
	UsePathStyle    bool   `yaml:"use_path_style" env:"S3_USE_PATH_STYLE"`
	RawBucket       string `yaml:"raw_bucket" env:"S3_RAW_BUCKET"`
}

func LoadS3(path string) (*S3, error) {
	var cfg S3
	var err error
	if path == "" {
		err = cleanenv.ReadEnv(&cfg)
	} else {
		err = cleanenv.ReadConfig(path, &cfg)
	}
	if err != nil {
		return nil, fmt.Errorf("load S3 config: %w", err)
	}
	if cfg.Region == "" || cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" || cfg.RawBucket == "" {
		return nil, fmt.Errorf("incomplete S3 config: region, access_key_id, secret_access_key and raw_bucket are required")
	}
	return &cfg, nil
}

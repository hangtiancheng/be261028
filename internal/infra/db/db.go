package db

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"time"

	"github.com/hangtiancheng/be261028/internal/config"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// New opens a MySQL pool with the configured timezone for DATETIME values.
func New(cfg config.MySQLConfig) (*gorm.DB, error) {
	loc, err := time.LoadLocation(cfg.LocName)
	if err != nil {
		return nil, fmt.Errorf("load mysql location %q: %w", cfg.LocName, err)
	}

	// Count matched rows so idempotent updates can verify that a record exists.
	params := url.Values{}
	params.Set("charset", "utf8mb4")
	params.Set("parseTime", "true")
	params.Set("loc", cfg.LocName)
	params.Set("clientFoundRows", "true")
	params.Set("timeout", "30s")
	params.Set("readTimeout", "60s")
	params.Set("writeTimeout", "60s")
	dsn := fmt.Sprintf("%s:%s@tcp(%s)/%s?%s",
		cfg.User, cfg.Password, net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)), url.PathEscape(cfg.Database), params.Encode())

	gdb, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		// Translate driver errors so callers can test gorm.ErrDuplicatedKey
		// instead of matching MySQL error numbers.
		TranslateError: true,
		Logger:         logger.Default.LogMode(logger.Silent),
		NowFunc:        func() time.Time { return time.Now().In(loc) },
	})
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}

	sqlDB, err := gdb.DB()
	if err != nil {
		return nil, fmt.Errorf("unwrap mysql pool: %w", err)
	}
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(10 * time.Minute)
	sqlDB.SetConnMaxIdleTime(time.Minute)

	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping mysql: %w", err)
	}
	return gdb, nil
}

// Close releases the underlying connection pool.
func Close(gdb *gorm.DB) error {
	sqlDB, err := gdb.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

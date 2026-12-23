package storage

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
)

var (
	ErrNotConfigured = errors.New("database is not configured")
	ErrUnavailable   = errors.New("database is unavailable")
	ErrSchema        = errors.New("database tables are not initialized")
)

func mysqlConfiguration(dsn string) (*mysql.Config, error) {
	if dsn == "" {
		return nil, ErrNotConfigured
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil || cfg.DBName == "" {
		// Driver parse errors can contain supplied configuration; do not expose.
		return nil, errors.New("invalid LAUNCH_DATABASE_DSN or missing database name")
	}
	cfg.ParseTime, cfg.Loc, cfg.MultiStatements = true, time.UTC, false
	cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout = 3*time.Second, 30*time.Second, 30*time.Second
	// Set the connection charset explicitly as well as the table charset. Keep
	// an explicitly selected collation; the driver validates its compatibility.
	if err := cfg.Apply(mysql.Charset("utf8mb4", cfg.Collation)); err != nil {
		return nil, errors.New("invalid MySQL character set configuration")
	}
	if cfg.Params == nil {
		cfg.Params = map[string]string{}
	}
	cfg.Params["time_zone"] = "'+00:00'"
	cfg.Params["innodb_lock_wait_timeout"] = "10"
	return cfg, nil
}

func Open(dsn string) (*gorm.DB, error) {
	return OpenWithPool(dsn, 25)
}

func OpenWithPool(dsn string, maxOpen int) (*gorm.DB, error) {
	if maxOpen < 4 {
		maxOpen = 25
	}
	cfg, err := mysqlConfiguration(dsn)
	if err != nil {
		return nil, err
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, errors.New("invalid MySQL connection configuration")
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(maxOpen)
	idle := maxOpen / 2
	if idle < 5 {
		idle = 5
	}
	if idle > maxOpen {
		idle = maxOpen
	}
	db.SetMaxIdleConns(idle)
	db.SetConnMaxLifetime(3 * time.Minute)
	orm, err := gorm.Open(gormmysql.New(gormmysql.Config{Conn: db, SkipInitializeWithVersion: true}), &gorm.Config{
		Logger:               logger.Default.LogMode(logger.Silent),
		DisableAutomaticPing: true,
	})
	if err != nil {
		db.Close()
		return nil, ErrUnavailable
	}
	return orm, nil
}

var (
	requiredTablesOnce sync.Once
	requiredTablesList []string
)

func requiredTables() []string {
	requiredTablesOnce.Do(func() {
		namer := schema.NamingStrategy{}
		cache := &sync.Map{}
		all := models()
		names := make([]string, 0, len(all))
		for _, model := range all {
			if tabler, ok := model.(schema.Tabler); ok {
				names = append(names, strings.ToLower(tabler.TableName()))
				continue
			}
			parsed, err := schema.Parse(model, cache, namer)
			if err == nil && parsed.Table != "" {
				names = append(names, strings.ToLower(parsed.Table))
			}
		}
		requiredTablesList = names
	})
	return requiredTablesList
}

func Ready(ctx context.Context, db *gorm.DB) error {
	if db == nil {
		return ErrNotConfigured
	}
	pool, err := db.DB()
	if err != nil {
		return ErrUnavailable
	}
	if err := pool.PingContext(ctx); err != nil {
		return ErrUnavailable
	}
	existing, err := db.WithContext(ctx).Migrator().GetTables()
	if err != nil {
		return ErrUnavailable
	}
	present := make(map[string]struct{}, len(existing))
	for _, table := range existing {
		present[strings.ToLower(table)] = struct{}{}
	}
	for _, required := range requiredTables() {
		if _, ok := present[required]; !ok {
			return ErrSchema
		}
	}
	return nil
}

// Initialize creates the new application's tables directly from Go models.
// There are no separate SQL files or manual migration commands.
func Initialize(ctx context.Context, db *gorm.DB) error {
	if db == nil {
		return ErrNotConfigured
	}
	pool, err := db.DB()
	if err != nil {
		return ErrUnavailable
	}
	if err := pool.PingContext(ctx); err != nil {
		return ErrUnavailable
	}
	if err := db.WithContext(ctx).Set("gorm:table_options", "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin").AutoMigrate(models()...); err != nil {
		return ErrSchema
	}
	if err := db.WithContext(ctx).Set("gorm:table_options", "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin").AutoMigrate(&DataMigration{}); err != nil {
		return ErrSchema
	}
	if err := ensurePaymentReversalStatus(db.WithContext(ctx)); err != nil {
		return ErrSchema
	}
	if err := db.WithContext(ctx).Transaction(retireAIVideo); err != nil {
		return ErrSchema
	}
	if err := ensureEmailOutboxStatus(db.WithContext(ctx)); err != nil {
		return ErrSchema
	}
	return nil
}

func Close(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	pool, err := db.DB()
	if err != nil {
		return ErrUnavailable
	}
	return pool.Close()
}

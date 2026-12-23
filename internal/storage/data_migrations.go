package storage

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

type DataMigration struct {
	ID         string    `gorm:"column:id;type:varchar(96) CHARACTER SET ascii COLLATE ascii_bin;primaryKey"`
	AppliedAt  time.Time `gorm:"column:applied_at;type:datetime(6);not null"`
	DurationMS int64     `gorm:"column:duration_ms;type:bigint;not null;default:0"`
}

func (DataMigration) TableName() string { return "data_migrations" }

type MigrationStep struct {
	ID  string
	Run func(ctx context.Context, db *gorm.DB) error
}

func RunMigrations(ctx context.Context, db *gorm.DB, steps []MigrationStep) error {
	if db == nil || len(steps) == 0 {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return ErrUnavailable
	}
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		return ErrUnavailable
	}
	defer conn.Close()

	var locked int
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK('licentivo-launch:migrations', 30)").Scan(&locked); err != nil || locked != 1 {
		return errors.New("database migration lock unavailable")
	}
	defer func() {
		_, _ = conn.ExecContext(context.WithoutCancel(ctx), "SELECT RELEASE_LOCK('licentivo-launch:migrations')")
	}()

	session := db.WithContext(ctx)
	if !session.Migrator().HasTable(&DataMigration{}) {
		if err := session.Set("gorm:table_options", "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin").AutoMigrate(&DataMigration{}); err != nil {
			return err
		}
	}
	var done []string
	if err := session.Model(&DataMigration{}).Pluck("id", &done).Error; err != nil {
		return err
	}
	applied := make(map[string]bool, len(done))
	for _, id := range done {
		applied[id] = true
	}
	for _, step := range steps {
		if applied[step.ID] {
			continue
		}
		start := time.Now()
		if err := step.Run(ctx, session); err != nil {
			return fmt.Errorf("migration %s: %w", step.ID, err)
		}
		record := DataMigration{
			ID:         step.ID,
			AppliedAt:  time.Now().UTC().Truncate(time.Microsecond),
			DurationMS: time.Since(start).Milliseconds(),
		}
		if err := session.Create(&record).Error; err != nil {
			return err
		}
	}
	return nil
}

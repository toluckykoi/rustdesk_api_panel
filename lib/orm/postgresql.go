package orm

import (
	"fmt"
	"os"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type PostgresqlConfig struct {
	Dsn          string
	MaxIdleConns int
	MaxOpenConns int
}

func NewPostgresql(conf *PostgresqlConfig, logwriter logger.Writer) *gorm.DB {
	db, err := gorm.Open(postgres.Open(conf.Dsn), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
		Logger: logger.New(
			logwriter, // io writer
			logger.Config{
				SlowThreshold: time.Second, // Slow SQL threshold
				LogLevel:      logger.Warn, // Log level
				//IgnoreRecordNotFoundError: true,        // Ignore ErrRecordNotFound error for logger
				ParameterizedQueries: true, // Don't include params in the SQL log
				Colorful:             true,
			},
		),
	})
	if err != nil {
		// 安全: 错误信息可能包含 DSN/凭据片段, 仅记录错误类型, 不落日志
		fmt.Printf("postgresql connect failed: %v\n", err)
		os.Exit(1)
	}
	sqlDB, err2 := db.DB()
	if err2 != nil {
		fmt.Printf("postgresql get db handle failed: %v\n", err2)
		os.Exit(1)
	}
	// SetMaxIdleConns 设置空闲连接池中连接的最大数量
	sqlDB.SetMaxIdleConns(conf.MaxIdleConns)

	// SetMaxOpenConns 设置打开数据库连接的最大数量。
	sqlDB.SetMaxOpenConns(conf.MaxOpenConns)

	return db
}

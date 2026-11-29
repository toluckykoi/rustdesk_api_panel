package orm

import (
	"fmt"
	"os"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type SqliteConfig struct {
	MaxIdleConns int
	MaxOpenConns int
}

func NewSqlite(sqliteConf *SqliteConfig, logwriter logger.Writer) *gorm.DB {
	// SQLite 文件包含用户、令牌摘要等敏感数据, 目录与文件仅允许运行用户访问
	_ = os.MkdirAll("./data", 0700)
	// 已有目录可能由旧版本以 0755 创建, 一并收紧
	_ = os.Chmod("./data", 0700)
	db, err := gorm.Open(sqlite.Open("./data/rustdeskapi.db"), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
		Logger: logger.New(
			logwriter, // io writer
			logger.Config{
				SlowThreshold:             time.Second, // Slow SQL threshold
				LogLevel:                  logger.Warn, // Log level
				IgnoreRecordNotFoundError: true,        // Ignore ErrRecordNotFound error for logger
				ParameterizedQueries:      true,        // Don't include params in the SQL log
				Colorful:                  true,
			},
		),
	})
	if err != nil {
		// 安全: 失败即退出, 避免后续空指针; 错误信息仅输出到 stdout
		fmt.Printf("sqlite connect failed: %v\n", err)
		os.Exit(1)
	}
	// 旧版本创建的数据库文件可能是 0644, 启动时收紧权限(失败不阻塞, 记录后继续)
	if chmodErr := os.Chmod("./data/rustdeskapi.db", 0600); chmodErr != nil {
		fmt.Printf("sqlite chmod failed: %v\n", chmodErr)
	}
	sqlDB, err2 := db.DB()
	if err2 != nil {
		fmt.Printf("sqlite get db handle failed: %v\n", err2)
		os.Exit(1)
	}
	// SetMaxIdleConns 设置空闲连接池中连接的最大数量
	sqlDB.SetMaxIdleConns(sqliteConf.MaxIdleConns)

	// SetMaxOpenConns 设置打开数据库连接的最大数量。
	sqlDB.SetMaxOpenConns(sqliteConf.MaxOpenConns)

	return db
}

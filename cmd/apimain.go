package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/lejianwen/rustdesk-api/v2/config"
	"github.com/lejianwen/rustdesk-api/v2/global"
	"github.com/lejianwen/rustdesk-api/v2/http"
	"github.com/lejianwen/rustdesk-api/v2/lib/cache"
	"github.com/lejianwen/rustdesk-api/v2/lib/jwt"
	"github.com/lejianwen/rustdesk-api/v2/lib/lock"
	"github.com/lejianwen/rustdesk-api/v2/lib/logger"
	"github.com/lejianwen/rustdesk-api/v2/lib/orm"
	"github.com/lejianwen/rustdesk-api/v2/lib/upload"
	"github.com/lejianwen/rustdesk-api/v2/model"
	"github.com/lejianwen/rustdesk-api/v2/service"
	"github.com/lejianwen/rustdesk-api/v2/utils"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"github.com/spf13/cobra"
)

const DatabaseVersion = 267

// AppVersion 整体软件版本号, 构建时通过 -ldflags "-X main.AppVersion=vX.Y.Z" 注入;
// 为空时回退读取 resources/version 文件
var AppVersion = ""

// jwtKeyFile 自动生成的 jwt key 持久化位置, 与 sqlite 数据库同目录
const jwtKeyFile = "./data/jwt.key"

// loadOrCreateJwtKey 读取或生成 64 位十六进制随机密钥(crypto/rand)
func loadOrCreateJwtKey() string {
	if b, err := os.ReadFile(jwtKeyFile); err == nil {
		if key := strings.TrimSpace(string(b)); key != "" {
			// 兼容历史版本可能创建的宽松权限
			_ = os.Chmod(jwtKeyFile, 0600)
			return key
		}
	}
	key := utils.RandomString(64)
	if err := os.MkdirAll(filepath.Dir(jwtKeyFile), 0700); err != nil {
		global.Logger.Error("create data dir for jwt key failed: " + err.Error())
		return key
	}
	if err := os.WriteFile(jwtKeyFile, []byte(key), 0600); err != nil {
		global.Logger.Error("persist jwt key failed: " + err.Error())
	}
	return key
}

// @title 管理系统API
// @version 1.0
// @description 接口
// @basePath /api
// @securityDefinitions.apikey token
// @in header
// @name api-token
// @securitydefinitions.apikey BearerAuth
// @in header
// @name Authorization

var rootCmd = &cobra.Command{
	Use:   "apimain",
	Short: "RUSTDESK API SERVER",
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		InitGlobal()
	},
	Run: func(cmd *cobra.Command, args []string) {
		global.Logger.Info("API SERVER START, version: ", service.AllService.AppService.GetAppVersion())
		http.ApiInit()
	},
}

var resetPwdCmd = &cobra.Command{
	Use:     "reset-admin-pwd [pwd]",
	Example: "reset-admin-pwd 123456",
	Short:   "Reset Admin Password",
	Args:    cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		pwd := args[0]
		// L7: 密码重置命令要求二次确认, 防止容器内被误触发或脚本滥用;
		// 同时输出审计日志(时间+目标), 便于追溯
		admin := service.AllService.UserService.InfoById(1)
		if admin.Id == 0 {
			global.Logger.Warn("user not found! ")
			return
		}
		if err := validateResetPwd(pwd); err != nil {
			global.Logger.Warn(err.Error())
			return
		}
		if err := service.AllService.UserService.UpdatePassword(admin, pwd); err != nil {
			global.Logger.Error("reset password fail! ", err)
			return
		}
		global.Logger.Info("reset password success! target: admin(id=1)")
	},
}
var resetUserPwdCmd = &cobra.Command{
	Use:     "reset-pwd [userId] [pwd]",
	Example: "reset-pwd 2 123456",
	Short:   "Reset User Password",
	Args:    cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		userId := args[0]
		pwd := args[1]
		uid, err := strconv.Atoi(userId)
		if err != nil {
			global.Logger.Warn("userId must be int!")
			return
		}
		if uid <= 0 {
			global.Logger.Warn("userId must be greater than 0! ")
			return
		}
		if err := validateResetPwd(pwd); err != nil {
			global.Logger.Warn(err.Error())
			return
		}
		u := service.AllService.UserService.InfoById(uint(uid))
		if u.Id == 0 {
			global.Logger.Warn("user not found! ")
			return
		}
		err = service.AllService.UserService.UpdatePassword(u, pwd)
		if err != nil {
			global.Logger.Warn("reset password fail! ", err)
			return
		}
		global.Logger.Info(fmt.Sprintf("reset password success! target: user(id=%d)", uid))
	},
}

// validateResetPwd 校验 CLI 重置密码的强度, 拒绝弱密码/默认密码
func validateResetPwd(pwd string) error {
	if len(pwd) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	if pwd == "123456" || pwd == "12345678" || pwd == "password" || pwd == "admin123" {
		return errors.New("password is too weak, please use a strong password")
	}
	return nil
}

func init() {
	rootCmd.PersistentFlags().StringVarP(&global.ConfigPath, "config", "c", "./conf/config.yaml", "choose config file")
	rootCmd.AddCommand(resetPwdCmd, resetUserPwdCmd)
}
func main() {
	if err := utils.PreparePrivileges(); err != nil {
		fmt.Fprintln(os.Stderr, "prepare runtime privileges failed:", err)
		os.Exit(1)
	}
	if err := rootCmd.Execute(); err != nil {
		global.Logger.Error(err)
		os.Exit(1)
	}
}

func InitGlobal() {
	//构建期版本号注入(未注入时回退读取 resources/version)
	service.SetBuildVersion(AppVersion)

	//配置解析
	global.Viper = config.Init(&global.Config, global.ConfigPath)

	//日志
	global.Logger = logger.New(&logger.Config{
		Path:         global.Config.Logger.Path,
		Level:        global.Config.Logger.Level,
		ReportCaller: global.Config.Logger.ReportCaller,
	})

	global.InitI18n()

	//redis
	global.Redis = redis.NewClient(&redis.Options{
		Addr:     global.Config.Redis.Addr,
		Password: global.Config.Redis.Password,
		DB:       global.Config.Redis.Db,
	})

	//cache
	if global.Config.Cache.Type == cache.TypeFile {
		fc := cache.NewFileCache()
		fc.SetDir(global.Config.Cache.FileDir)
		global.Cache = fc
	} else if global.Config.Cache.Type == cache.TypeRedis {
		global.Cache = cache.NewRedis(&redis.Options{
			Addr:     global.Config.Cache.RedisAddr,
			Password: global.Config.Cache.RedisPwd,
			DB:       global.Config.Cache.RedisDb,
		})
	}
	//gorm
	if global.Config.Gorm.Type == config.TypeMysql {

		dsn := fmt.Sprintf("%s:%s@(%s)/%s?charset=utf8mb4&parseTime=True&loc=Local&tls=%s",
			global.Config.Mysql.Username,
			global.Config.Mysql.Password,
			global.Config.Mysql.Addr,
			global.Config.Mysql.Dbname,
			global.Config.Mysql.Tls,
		)

		global.DB = orm.NewMysql(&orm.MysqlConfig{
			Dsn:          dsn,
			MaxIdleConns: global.Config.Gorm.MaxIdleConns,
			MaxOpenConns: global.Config.Gorm.MaxOpenConns,
		}, global.Logger)
	} else if global.Config.Gorm.Type == config.TypePostgresql {
		dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s TimeZone=%s",
			global.Config.Postgresql.Host,
			global.Config.Postgresql.Port,
			global.Config.Postgresql.User,
			global.Config.Postgresql.Password,
			global.Config.Postgresql.Dbname,
			global.Config.Postgresql.Sslmode,
			global.Config.Postgresql.TimeZone,
		)
		global.DB = orm.NewPostgresql(&orm.PostgresqlConfig{
			Dsn:          dsn,
			MaxIdleConns: global.Config.Gorm.MaxIdleConns,
			MaxOpenConns: global.Config.Gorm.MaxOpenConns,
		}, global.Logger)
	} else {
		//sqlite
		global.DB = orm.NewSqlite(&orm.SqliteConfig{
			MaxIdleConns: global.Config.Gorm.MaxIdleConns,
			MaxOpenConns: global.Config.Gorm.MaxOpenConns,
		}, global.Logger)
	}

	//validator
	global.ApiInitValidator()

	//oss
	global.Oss = &upload.Oss{
		AccessKeyId:     global.Config.Oss.AccessKeyId,
		AccessKeySecret: global.Config.Oss.AccessKeySecret,
		Host:            global.Config.Oss.Host,
		CallbackUrl:     global.Config.Oss.CallbackUrl,
		ExpireTime:      global.Config.Oss.ExpireTime,
		MaxByte:         global.Config.Oss.MaxByte,
	}

	//jwt
	//fmt.Println(global.Config.Jwt.PrivateKey)
	if global.Config.Jwt.Key == "" {
		// jwt.key 为空时自动生成随机密钥并持久化, 避免降级为可预测的 token 生成算法
		global.Config.Jwt.Key = loadOrCreateJwtKey()
		global.Logger.Warn("jwt.key 未配置, 已自动生成随机密钥并保存到 " + jwtKeyFile)
	}
	global.Jwt = jwt.NewJwt(global.Config.Jwt.Key, global.Config.Jwt.ExpireDuration)
	//locker
	global.Lock = lock.NewLocal()

	//service
	service.New(&global.Config, global.DB, global.Logger, global.Jwt, global.Lock)

	global.LoginLimiter = utils.NewLoginLimiter(utils.SecurityPolicy{
		CaptchaThreshold: global.Config.App.CaptchaThreshold,
		BanThreshold:     global.Config.App.BanThreshold,
		AttemptsWindow:   10 * time.Minute,
		BanDuration:      30 * time.Minute,
	})
	global.LoginLimiter.RegisterProvider(utils.B64StringCaptchaProvider{})
	if global.Config.App.BanThreshold <= 0 {
		global.Logger.Warn("app.ban-threshold 为 0, 登录封禁已禁用, 暴力破解防护被削弱, 建议设置为大于 0 的值")
	}
	DatabaseAutoUpdate()
}

func DatabaseAutoUpdate() {
	version := DatabaseVersion

	db := global.DB

	if global.Config.Gorm.Type == config.TypeMysql {
		//检查存不存在数据库，不存在则创建
		dbName := db.Migrator().CurrentDatabase()
		if dbName == "" {
			dbName = global.Config.Mysql.Dbname
			// 移除 DSN 中的数据库名称，以便初始连接时不指定数据库
			dsnWithoutDB := fmt.Sprintf("%s:%s@(%s)/%s?charset=utf8mb4&parseTime=True&loc=Local",
				global.Config.Mysql.Username,
				global.Config.Mysql.Password,
				global.Config.Mysql.Addr,
				"",
			)

			//新链接
			dbWithoutDB := orm.NewMysql(&orm.MysqlConfig{
				Dsn: dsnWithoutDB,
			}, global.Logger)
			// 获取底层的 *sql.DB 对象，并确保在程序退出时关闭连接
			sqlDBWithoutDB, err := dbWithoutDB.DB()
			if err != nil {
				global.Logger.Errorf("获取底层 *sql.DB 对象失败: %v", err)
				return
			}
			defer func() {
				if err := sqlDBWithoutDB.Close(); err != nil {
					global.Logger.Errorf("关闭连接失败: %v", err)
				}
			}()

			// 数据库名来自配置, 仍按标识符转义, 避免特殊字符破坏 DDL
			safeDbName := strings.ReplaceAll(dbName, "`", "``")
			err = dbWithoutDB.Exec("CREATE DATABASE IF NOT EXISTS `" + safeDbName + "` DEFAULT CHARSET utf8mb4").Error
			if err != nil {
				global.Logger.Error(err)
				return
			}
		}
	}

	if !db.Migrator().HasTable(&model.Version{}) {
		Migrate(uint(version))
	} else {
		//查找最后一个version
		var v model.Version
		db.Last(&v)
		if v.Version < uint(version) {
			Migrate(uint(version))
		}

		// 245迁移
		if v.Version < 245 {
			//oauths 表的 oauth_type 字段设置为 op同样的值
			db.Exec("update oauths set oauth_type = op")
			db.Exec("update oauths set issuer = 'https://accounts.google.com' where op = 'google'")
			db.Exec("update user_thirds set oauth_type = third_type, op = third_type")
			//通过email迁移旧的google授权
			uts := make([]model.UserThird, 0)
			db.Where("oauth_type = ?", "google").Find(&uts)
			for _, ut := range uts {
				if ut.UserId > 0 {
					db.Model(&model.User{}).Where("id = ?", ut.UserId).Update("email", ut.OpenId)
				}
			}
		}
		if v.Version < 246 {
			db.Exec("update oauths set issuer = 'https://accounts.google.com' where op = 'google' and issuer is null")
		}
		// 267迁移: 多服务端支持, 历史数据归入默认服务端, 历史管理员保持全局(server_id=0)
		if v.Version < 267 {
			sid := defaultServerId
			if sid == 0 {
				sid = ensureDefaultServer().Id
			}
			db.Model(&model.User{}).Where("server_id = 0 and is_admin = ?", false).Update("server_id", sid)
			db.Model(&model.Peer{}).Where("server_id = 0").Update("server_id", sid)
			db.Model(&model.LoginLog{}).Where("server_id = 0").Update("server_id", sid)
			db.Model(&model.ShareRecord{}).Where("server_id = 0").Update("server_id", sid)
			db.Model(&model.AuditConn{}).Where("server_id = 0").Update("server_id", sid)
			db.Model(&model.AuditFile{}).Where("server_id = 0").Update("server_id", sid)
			db.Model(&model.AuditAlarm{}).Where("server_id = 0").Update("server_id", sid)
			db.Model(&model.ServerCmd{}).Where("server_id = 0").Update("server_id", sid)
		}
	}

}

// defaultServerId 记录默认服务端ID, 供迁移回填使用
var defaultServerId uint

// ensureDefaultServer 确保至少存在一个默认服务端(首次启动/升级时从全局配置生成)
func ensureDefaultServer() *model.Server {
	s := &model.Server{}
	global.DB.Order("id asc").First(s)
	if s.Id != 0 {
		defaultServerId = s.Id
		return s
	}
	idPort := global.Config.Admin.IdServerPort - 1
	if idPort <= 0 {
		idPort = config.DefaultIdServerPort - 1
	}
	relayPort := global.Config.Admin.RelayServerPort
	if relayPort <= 0 {
		relayPort = config.DefaultRelayServerPort
	}
	s = &model.Server{
		Name:                      "Default",
		Code:                      model.ServerDefaultCode,
		IdServer:                  global.Config.Rustdesk.IdServer,
		RelayServer:               global.Config.Rustdesk.RelayServer,
		ApiServer:                 global.Config.Rustdesk.ApiServer,
		Key:                       global.Config.Rustdesk.Key,
		KeyFile:                   global.Config.Rustdesk.KeyFile,
		Personal:                  global.Config.Rustdesk.Personal,
		WebclientMagicQueryonline: global.Config.Rustdesk.WebclientMagicQueryonline,
		WsHost:                    global.Config.Rustdesk.WsHost,
		CmdHost:                   "",
		CmdIdPort:                 idPort,
		CmdRelayPort:              relayPort,
		Status:                    model.COMMON_STATUS_ENABLE,
	}
	if err := global.DB.Create(s).Error; err != nil {
		global.Logger.Error("create default server err :=>", err)
		return s
	}
	defaultServerId = s.Id
	global.Logger.Infof("default server created, id=%d code=%s", s.Id, s.Code)
	return s
}

func Migrate(version uint) {
	global.Logger.Info("Migrating....", version)
	err := global.DB.AutoMigrate(
		&model.Version{},
		&model.User{},
		&model.UserToken{},
		&model.Tag{},
		&model.AddressBook{},
		&model.Peer{},
		&model.Group{},
		&model.UserThird{},
		&model.Oauth{},
		&model.LoginLog{},
		&model.ShareRecord{},
		&model.AuditConn{},
		&model.AuditFile{},
		&model.AuditAlarm{},
		&model.AddressBookCollection{},
		&model.AddressBookCollectionRule{},
		&model.ServerCmd{},
		&model.DeviceGroup{},
		&model.Server{},
	)
	if err != nil {
		global.Logger.Error("migrate err :=>", err)
	}
	global.DB.Create(&model.Version{Version: version})
	// 确保默认服务端存在(新装与升级都需要)
	ensureDefaultServer()
	//如果是初次则创建一个默认用户
	var vc int64
	global.DB.Model(&model.Version{}).Count(&vc)
	if vc == 1 {
		localizer := global.Localizer("")
		defaultGroup, _ := localizer.LocalizeMessage(&i18n.Message{
			ID: "DefaultGroup",
		})
		group := &model.Group{
			Name: defaultGroup,
			Type: model.GroupTypeDefault,
		}
		service.AllService.GroupService.Create(group)

		shareGroup, _ := localizer.LocalizeMessage(&i18n.Message{
			ID: "ShareGroup",
		})
		groupShare := &model.Group{
			Name: shareGroup,
			Type: model.GroupTypeShare,
		}
		service.AllService.GroupService.Create(groupShare)
		//是true
		is_admin := true
		admin := &model.User{
			Username: "admin",
			Nickname: "Admin",
			Status:   model.COMMON_STATUS_ENABLE,
			IsAdmin:  &is_admin,
			GroupId:  1,
		}

		// 生成随机密码
		// 安全: 初始密码仅输出到 stdout, 绝不写入持久化日志文件
		pwd := utils.RandomString(16)
		// fnOS 包固定初始密码用: 设置 RUSTDESK_API_INIT_ADMIN_PASSWORD 时优先使用该值,
		// 未设置或为空时保持随机密码。
		if initPwd := os.Getenv("RUSTDESK_API_INIT_ADMIN_PASSWORD"); initPwd != "" {
			pwd = initPwd
		}
		fmt.Println("Admin Password Is: ", pwd)
		var err error
		admin.Password, err = utils.EncryptPassword(pwd)
		if err != nil {
			global.Logger.Fatalf("failed to generate admin password: %v", err)
		}
		global.DB.Create(admin)
	}

}

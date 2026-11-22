package service

import (
	"os"
	"strings"
	"sync"
	"time"
)

type AppService struct {
}

var version = ""
var startTime = ""
var once = &sync.Once{}

// SetBuildVersion 注入构建期版本号(由 main 包通过 ldflags -X 传入), 优先级高于 resources/version 文件
func SetBuildVersion(v string) {
	if strings.TrimSpace(v) != "" {
		version = strings.TrimSpace(v)
	}
}

func (a *AppService) GetAppVersion() string {
	if version != "" {
		return version
	}
	once.Do(func() {
		v, err := os.ReadFile("resources/version")
		if err != nil {
			return
		}
		version = strings.TrimSpace(string(v))

	})
	return version
}

func init() {
	// Initialize the AppService if needed
	startTime = time.Now().Format("2006-01-02 15:04:05")
}

// GetStartTime
func (a *AppService) GetStartTime() string {
	return startTime
}

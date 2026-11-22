package utils

import (
	"crypto/md5"
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"runtime/debug"
	"strings"
)

func Md5(str string) string {
	t := md5.Sum(([]byte)(str))
	return fmt.Sprintf("%x", t)
}

func CopyStructByJson(src, dst interface{}) {
	str, _ := json.Marshal(src)
	err := json.Unmarshal(str, dst)
	if err != nil {
		return
	}
}

// CopyStructToMap 结构体转map
func CopyStructToMap(src interface{}) map[string]interface{} {
	var res = map[string]interface{}{}
	str, _ := json.Marshal(src)
	err := json.Unmarshal(str, &res)
	if err != nil {
		return nil
	}
	return res
}

// SafeGo is a common function to recover panic for goroutines
func SafeGo(f interface{}, params ...interface{}) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Printf("Recovered in SafeGo: %v\n", r)
				debug.PrintStack()
			}
		}()

		// Convert f to a reflect.Value
		funcValue := reflect.ValueOf(f)

		// Check if the f is a function
		if funcValue.Kind() != reflect.Func {
			fmt.Println("SafeGo: value is not a function")
			return
		}

		// Convert params to reflect.Value
		paramsValue := make([]reflect.Value, len(params))
		for i, param := range params {
			paramsValue[i] = reflect.ValueOf(param)
		}

		// Call the function f with params
		funcValue.Call(paramsValue)
	}()
}

// RandomString 生成随机字符串(密码学安全, rejection sampling 消除模偏差)
func RandomString(n int) string {
	const letterBytes = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	length := len(letterBytes)
	// 62 不接近 2 的幂, 采用拒绝采样保证每个字符等概率出现
	maxValid := byte(256 / length * length) // 248
	b := make([]byte, 0, n)
	buf := make([]byte, n+n/2+8)
	for len(b) < n {
		if _, err := crand.Read(buf); err != nil {
			return ""
		}
		for _, rb := range buf {
			if rb >= maxValid {
				continue // 拒绝采样, 丢弃高位偏差字节
			}
			b = append(b, letterBytes[int(rb)%length])
			if len(b) == n {
				break
			}
		}
	}
	return string(b)
}

// Keys 泛型函数，K 是键类型，V 是值类型
func Keys[K comparable, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// Values 泛型函数，K 是键类型，V 是值类型
func Values[K comparable, V any](m map[K]V) []V {
	values := make([]V, 0, len(m))
	for _, v := range m {
		values = append(values, v)
	}
	return values
}

func InArray(k string, arr []string) bool {
	for _, v := range arr {
		if k == v {
			return true
		}
	}
	return false
}

func StringConcat(strs ...string) string {
	var builder strings.Builder
	for _, str := range strs {
		builder.WriteString(str)
	}
	return builder.String()
}

// EscapeLike 转义 LIKE 查询中的通配符与转义符(% _ \),
// 防止用户输入 % _ 时绕过预期过滤或构造慢查询。
// 使用方式: "like ?" 且模式串以 ESCAPE '\' 约定(主流驱动默认 \ 为转义符)。
func EscapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// HashToken 对会话 token 做不可逆哈希。
// user_tokens 表只存该哈希, 数据库泄露时攻击者无法直接拿 token 登录;
// sha256 足够, 因为 token 本身是 >=48 字符的随机串/JWT, 无需 bcrypt 慢哈希。
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

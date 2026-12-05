package cfg

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type AppCfg struct {
	Port      string
	DBHost    string
	DBPort    string
	DBUser    string
	DBPass    string
	DBName    string
	DBSSLMode string
	JWTSecret string
	JWTTTL    time.Duration
}

func LoadFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		val := strings.Trim(strings.TrimSpace(v), `"'`)
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
}

func pick(key, fallback string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	return v
}

func Read() AppCfg {
	LoadFile(".env")

	ttlMin := 60
	if raw := strings.TrimSpace(os.Getenv("JWT_TTL_MIN")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			ttlMin = n
		}
	}

	return AppCfg{
		Port:      pick("SERVER_PORT", "8080"),
		DBHost:    pick("DB_HOST", "localhost"),
		DBPort:    pick("DB_PORT", "5432"),
		DBUser:    pick("DB_USER", "postgres"),
		DBPass:    os.Getenv("DB_PASSWORD"),
		DBName:    pick("DB_NAME", "lib_db"),
		DBSSLMode: pick("DB_SSLMODE", "disable"),
		JWTSecret: strings.TrimSpace(os.Getenv("JWT_SECRET")),
		JWTTTL:    time.Duration(ttlMin) * time.Minute,
	}
}

func (c AppCfg) DSN() string {
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.DBUser, c.DBPass),
		Host:   fmt.Sprintf("%s:%s", c.DBHost, c.DBPort),
		Path:   c.DBName,
	}
	q := u.Query()
	q.Set("sslmode", c.DBSSLMode)
	u.RawQuery = q.Encode()
	return u.String()
}

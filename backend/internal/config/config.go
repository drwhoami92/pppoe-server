package config

import (
	"os"
)

type Config struct {
	Port      string
	DBConnStr string
	RedisAddr string
}

func Load() *Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	dbConn := os.Getenv("DB_CONN")
	if dbConn == "" {
		dbConn = "postgres://isp_user:securepass@127.0.0.1:5432/isp_billing"
	}

	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6379"
	}

	return &Config{
		Port:      port,
		DBConnStr: dbConn,
		RedisAddr: redisAddr,
	}
}

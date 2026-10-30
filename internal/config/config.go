package config

import (
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Port        string
	Env         string
	DatabaseUrl string
}

func MustLoad() Config {

	godotenv.Load()

	port := os.Getenv("PORT")
	if port == "" {
		panic("Port is required")
	}

	env := os.Getenv("ENV")
	if env == "" {
		panic("Env is required")
	}

	dbUrl := os.Getenv("DATABASE_URL")
	if dbUrl == "" {
		panic("Database URL is required")
	}

	return Config{
		Port:        port,
		Env:         env,
		DatabaseUrl: dbUrl,
	}

}

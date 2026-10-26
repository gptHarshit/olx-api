package config

import (
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Port string
	Env  string
}

func MustLoad() Config {

	if err := godotenv.Load(); err != nil {
		panic("Error loading .env: " + err.Error())
	}

	port := os.Getenv("PORT")
	if port == "" {
		panic("Port is required")
	}

	env := os.Getenv("ENV")
	if env == "" {
		panic("Env is required")
	}

	return Config{
		Port: port,
		Env:  env,
	}

}

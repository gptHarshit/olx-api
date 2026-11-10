package config

import (
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	Port                string
	Env                 string
	DatabaseUrl         string
	JwtKey              string
	StorageAccountID    string
	StorageAccessKey    string
	StorageAccessSecret string
	StorageBucket       string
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

	Jwtkey := os.Getenv("JWT_KEY")
	if Jwtkey == "" {
		panic("Jwtkey URL is required")
	}

	storageAccountID := os.Getenv("STORAGE_ACCOUNT_ID")
	if storageAccountID == "" {
		panic("STORAGE_ACCOUNT_ID URL is required")
	}

	storageAccessKey := os.Getenv("STORAGE_ACCESS_KEY")
	if storageAccessKey == "" {
		panic("STORAGE_ACCESS_KEY URL is required")
	}

	storageAccessSecret := os.Getenv("STORAGE_ACCESS_SECRET")
	if storageAccessSecret == "" {
		panic("STORAGE_ACCESS_SECRET URL is required")
	}

	bucket := os.Getenv("BUCKET")
	if bucket == "" {
		panic("BUCKET URL is required")
	}

	return Config{
		Port:                port,
		Env:                 env,
		DatabaseUrl:         dbUrl,
		JwtKey:              Jwtkey,
		StorageAccountID:    storageAccountID,
		StorageAccessKey:    storageAccessKey,
		StorageAccessSecret: storageAccessSecret,
		StorageBucket:       bucket,
	}

}

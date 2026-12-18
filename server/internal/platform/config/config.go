// Package config reads the server's settings from the environment.
package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	Env              string // dev, school or test
	HTTPAddr         string
	DatabaseURL      string // the server's login, aid_server
	OwnerDatabaseURL string // the owner login, used only to migrate
	ServerDBPassword string // set on aid_server by the migrate command
	MasterKeyFile    string
	S3Endpoint       string
	S3Region         string
	S3Bucket         string
	S3AccessKey      string
	S3SecretKey      string
	PublicOrigin     string
	WebDir           string
	TilesDir         string
	AppVersion       string
	SkipSecondFactor bool // development only
}

func Load() (Config, error) {
	c := Config{
		Env:              get("AID_ENV", "dev"),
		HTTPAddr:         get("AID_HTTP_ADDR", ":8080"),
		DatabaseURL:      os.Getenv("AID_DATABASE_URL"),
		OwnerDatabaseURL: os.Getenv("AID_OWNER_DATABASE_URL"),
		ServerDBPassword: os.Getenv("AID_SERVER_DB_PASSWORD"),
		MasterKeyFile:    get("AID_MASTER_KEY_FILE", "../secrets/master.key"),
		S3Endpoint:       os.Getenv("AID_S3_ENDPOINT"),
		S3Region:         get("AID_S3_REGION", "us-east-1"),
		S3Bucket:         get("AID_S3_BUCKET", "aid"),
		S3AccessKey:      os.Getenv("AID_S3_ACCESS_KEY"),
		S3SecretKey:      os.Getenv("AID_S3_SECRET_KEY"),
		PublicOrigin:     get("AID_PUBLIC_ORIGIN", "http://localhost:5173"),
		WebDir:           os.Getenv("AID_WEB_DIR"),
		TilesDir:         os.Getenv("AID_TILES_DIR"),
		AppVersion:       get("AID_APP_VERSION", "dev"),
		SkipSecondFactor: os.Getenv("AID_DEV_SKIP_SECOND_FACTOR") == "true",
	}
	var missing []string
	for name, v := range map[string]string{"AID_DATABASE_URL": c.DatabaseURL, "AID_S3_ENDPOINT": c.S3Endpoint,
		"AID_S3_ACCESS_KEY": c.S3AccessKey, "AID_S3_SECRET_KEY": c.S3SecretKey} {
		if v == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return c, fmt.Errorf("missing settings: %s", strings.Join(missing, ", "))
	}
	if c.SkipSecondFactor && c.Env != "dev" {
		return c, fmt.Errorf("AID_DEV_SKIP_SECOND_FACTOR is allowed only with AID_ENV=dev")
	}
	return c, nil
}

func (c Config) SecureCookies() bool { return strings.HasPrefix(c.PublicOrigin, "https://") }

func get(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

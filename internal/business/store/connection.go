package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/sirupsen/logrus"
)

var (
	errInvalidDBConfig = errors.New("invalid auth configuration")
	errEmptyDBUserName = errors.New("empty postgres user name")
	errEmptyDBPassword = errors.New("empty postgres password")
	errEmptyDBHost     = errors.New("empty postgres host name")
	errEmptyDBName     = errors.New("empty postgres database name")
	errEmptyDBPort     = errors.New("empty postgres port")
	errMissingExpiry   = errors.New("token claims need an expiry")
)

type Config struct {
	DB    *DBConnection
	Token *TokenConfig
}

type TokenConfig struct {
	Issuer         string
	Audience       string
	KeyPath        string
	PrivateKeyName string
	PublicKeyName  string
	TokenTTL       time.Duration
}

type DBConnection struct {
	User          string
	Password      string
	Host          string
	Name          string
	Database      string
	Port          string
	SSLMode       string
	MigrationPath string
}

// Token has credentials present in a token.
type Token struct {
	Status      int    `json:"status"`
	AccessToken string `json:"access_token"`
	Expiry      string `json:"expiry"`
	TokenType   string `json:"token_type"`
	LastRefresh string `json:"last_refresh"`
	TokenTTL    string `json:"token_ttl" swaggertype:"string"`
}

func NewENVConfig() *Config {
	return &Config{
		DB: &DBConnection{
			User:          os.Getenv("POSTGRES_USERNAME"),
			Password:      os.Getenv("POSTGRES_PASSWORD"),
			Host:          os.Getenv("POSTGRES_HOST"),
			Database:      os.Getenv("POSTGRES_DATABASE"),
			Port:          os.Getenv("POSTGRES_PORT"),
			SSLMode:       envOrDefault("POSTGRES_SSLMODE", "disable"),
			MigrationPath: os.Getenv("MIGRATION_PATH"),
		},
		Token: &TokenConfig{
			Issuer:         os.Getenv("ISSUER"),
			Audience:       envOrDefault("AUDIENCE", DefaultAudience),
			KeyPath:        os.Getenv("KEY_PATH"),
			PrivateKeyName: "private.pem",
			PublicKeyName:  "public.pem",
			TokenTTL:       parseTokenTTL(os.Getenv("TOKEN_TTL")),
		},
	}
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}

	return fallback
}

// parseTokenTTL parses TOKEN_TTL as a Go duration, falling back to DefaultTokenTTL.
func parseTokenTTL(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return DefaultTokenTTL
	}

	ttl, err := time.ParseDuration(value)
	if err != nil || ttl <= 0 {
		logrus.Warnf("invalid TOKEN_TTL %q, using default %s", value, DefaultTokenTTL)
		return DefaultTokenTTL
	}

	return ttl
}

// ConnectPostgres opens a connection to postgres.
func ConnectPostgres(dbCfg *DBConnection) (*sql.DB, error) {
	if dbCfg == nil {
		return nil, errInvalidDBConfig
	}
	if dbCfg.User == "" {
		return nil, errEmptyDBUserName
	}
	if dbCfg.Password == "" {
		return nil, errEmptyDBPassword
	}

	if dbCfg.Host == "" {
		return nil, errEmptyDBHost
	}

	if dbCfg.Port == "" {
		return nil, errEmptyDBPort
	}

	if dbCfg.Database == "" {
		return nil, errEmptyDBName
	}

	sslMode := dbCfg.SSLMode
	if sslMode == "" {
		sslMode = "disable"
	}

	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		dbCfg.Host,
		dbCfg.Port,
		dbCfg.User,
		dbCfg.Password,
		dbCfg.Database,
		sslMode,
	)

	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}

	return conn, nil
}

// GenerateToken signs claims with the RSA private key in PEM format.
func GenerateToken(logger *logrus.Logger, key []byte, claims *Claims) (*Token, error) {
	if claims == nil || claims.ExpiresAt == nil {
		return nil, errMissingExpiry
	}

	privateKey, err := jwt.ParseRSAPrivateKeyFromPEM(key)
	if err != nil {
		logger.Printf("failed to parser private key: %v", err)
		return nil, err
	}

	t, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(privateKey)
	if err != nil {
		logger.Errorf("failed to sign using private key: %v", err)
		return nil, err
	}

	return &Token{
		Status:      200,
		AccessToken: t,
		Expiry:      claims.ExpiresAt.String(),
		TokenType:   "Bearer",
		TokenTTL:    fmt.Sprintf("%d", claims.ExpiresAt.Unix()),
	}, nil
}

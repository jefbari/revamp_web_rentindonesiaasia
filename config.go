package main

import (
	"bufio"
	"errors"
	"os"
	"strings"
)

// Config berisi setelan yang dibaca dari environment atau file .env.
type Config struct {
	Host, Port, DBPath, AdminToken string
}

// loadEnvFile membaca pasangan KEY=VALUE. Environment yang sudah ada tidak ditimpa.
func loadEnvFile(path string) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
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
		k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`)
		if _, set := os.LookupEnv(k); !set {
			if err := os.Setenv(k, v); err != nil {
				return err
			}
		}
	}
	return sc.Err()
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func loadConfig() (Config, error) {
	c := Config{
		Host:       env("HOST", "127.0.0.1"),
		Port:       env("PORT", "8090"),
		DBPath:     env("DB_PATH", "data/rentcorp.db"),
		AdminToken: os.Getenv("ADMIN_TOKEN"),
	}
	if c.AdminToken != "" && len(c.AdminToken) < 32 {
		return c, errors.New("ADMIN_TOKEN minimal 32 karakter, atau kosongkan untuk mematikan API admin")
	}
	return c, nil
}

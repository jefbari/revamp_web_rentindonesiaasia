package main

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

// Config berisi setelan yang dibaca dari environment atau file .env.
type Config struct {
	Host, Port, DBPath, AdminToken string
	// Demo berarti nama dan nomor HP pengunjung tidak disimpan.
	Demo bool
	// MaksPerHari membatasi total permintaan dalam 24 jam.
	MaksPerHari int
	// ProxyTepercaya berisi alamat proxy yang header IP-nya boleh dipercaya.
	ProxyTepercaya []*net.IPNet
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
	switch mode := env("MODE", "demo"); mode {
	case "demo":
		c.Demo = true
	case "biasa":
	default:
		return c, fmt.Errorf("MODE harus demo atau biasa, bukan %q", mode)
	}
	n, err := strconv.Atoi(env("MAKS_PER_HARI", "200"))
	if err != nil || n < 1 {
		return c, errors.New("MAKS_PER_HARI harus angka mulai dari 1")
	}
	c.MaksPerHari = n
	c.ProxyTepercaya, err = bacaProxy(os.Getenv("PROXY_TEPERCAYA"))
	return c, err
}

// bacaProxy menerima daftar alamat IP atau CIDR yang dipisah koma.
func bacaProxy(s string) ([]*net.IPNet, error) {
	var hasil []*net.IPNet
	for _, v := range strings.Split(s, ",") {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if ip := net.ParseIP(v); ip != nil {
			if ip.To4() != nil {
				v += "/32"
			} else {
				v += "/128"
			}
		}
		_, jaringan, err := net.ParseCIDR(v)
		if err != nil {
			return nil, fmt.Errorf("PROXY_TEPERCAYA tidak valid: %q", v)
		}
		hasil = append(hasil, jaringan)
	}
	return hasil, nil
}

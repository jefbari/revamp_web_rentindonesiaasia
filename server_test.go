package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/labstack/echo/v4"
	"gorm.io/gorm"
)

const tokenTes = "token-palsu-khusus-untuk-pengetesan-saja"

func siapkan(t *testing.T, token string) *echo.Echo {
	t.Helper()
	return siapkanCfg(t, Config{AdminToken: token, MaksPerHari: 200})
}

func siapkanCfg(t *testing.T, cfg Config) *echo.Echo {
	t.Helper()
	db, err := openDB(filepath.Join(t.TempDir(), "tes.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s, _ := db.DB(); s.Close() })
	// 31 Des 2026 pukul 20.00 UTC, di Indonesia sudah 1 Jan 2027.
	e, err := newServer(db, cfg, func() time.Time { return time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func minta(e *echo.Echo, method, path, body, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	return w
}

func formulir(ubah map[string]string) string {
	m := map[string]string{"alat": "boom", "unit_slug": "boom-lift-20m", "tinggi": "17", "kota": "Bekasi", "mulai": "2027-01-05", "lama_sewa": "mingguan", "nama": "Budi Contoh", "whatsapp": "0812-3456-7890"}
	for k, v := range ubah {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func TestFilterUnit(t *testing.T) {
	e := siapkan(t, "")
	for path, mau := range map[string]int{
		"/api/units": 6, "/api/units?jenis=boom": 2, "/api/units?lokasi=dalam": 3, "/api/units?lokasi=luar": 6, "/api/units?jenis=scissor&lokasi=luar": 2,
		"/api/units?jenis=boom&lokasi=dalam": 0, "/api/units?tinggi_min=15": 2, "/api/units?tinggi_min=21": 1,
	} {
		w := minta(e, "GET", path, "", "")
		var out struct {
			Total int
			Data  []Unit
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 || out.Total != mau || out.Data == nil {
			t.Errorf("%s: kode %d, total %d, mau %d (%v)", path, w.Code, out.Total, mau, err)
		}
	}
	for path, mau := range map[string]int{"/api/units?jenis=x": 400, "/api/units?lokasi=x": 400, "/api/units?tinggi_min=x": 400,
		"/api/units/boom-lift-20m": 200, "/api/units/tidak-ada": 404, "/api/ngawur": 404} {
		if w := minta(e, "GET", path, "", ""); w.Code != mau {
			t.Errorf("%s: %d, mau %d", path, w.Code, mau)
		}
	}
}

func TestSeedTidakDobel(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.db")
	for range 2 {
		db, err := openDB(p)
		if err != nil {
			t.Fatal(err)
		}
		var n int64
		db.Model(&Unit{}).Count(&n)
		if n != 6 {
			t.Fatalf("jumlah unit %d", n)
		}
		s, _ := db.DB()
		s.Close()
	}
}

func TestPenawaranSampaiAdmin(t *testing.T) {
	e := siapkan(t, tokenTes)
	w := minta(e, "POST", "/api/penawaran", formulir(nil), "")
	if w.Code != 201 || !strings.Contains(w.Body.String(), "RC-") || strings.Contains(w.Body.String(), "Budi") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	w = minta(e, "GET", "/api/admin/penawaran?status=baru", "", tokenTes)
	var out struct{ Data []Penawaran }
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Data) != 1 || out.Data[0].WhatsApp != "6281234567890" || out.Data[0].Tinggi == nil || *out.Data[0].Tinggi != 17 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w = minta(e, "PATCH", "/api/admin/penawaran/1", `{"status":"dihubungi"}`, tokenTes); w.Code != 204 {
		t.Fatalf("ubah status %d", w.Code)
	}
	if w = minta(e, "PATCH", "/api/admin/penawaran/1", `{"status":"ngawur"}`, tokenTes); w.Code != 400 {
		t.Fatalf("status ngawur %d", w.Code)
	}
	if w = minta(e, "DELETE", "/api/admin/penawaran/1", "", tokenTes); w.Code != 204 {
		t.Fatalf("hapus %d", w.Code)
	}
	if w = minta(e, "DELETE", "/api/admin/penawaran/1", "", tokenTes); w.Code != 404 {
		t.Fatalf("hapus ulang %d", w.Code)
	}
}

func TestIsianSalah(t *testing.T) {
	for kolom, nilai := range map[string]string{"alat": "x", "kota": " ", "tinggi": "61", "mulai": "2026-12-31", "lama_sewa": "", "nama": strings.Repeat("a", 81), "whatsapp": "123", "unit_slug": "forklift-5-ton"} {
		e := siapkan(t, "")
		ubah := map[string]string{"unit_slug": "", kolom: nilai}
		w := minta(e, "POST", "/api/penawaran", formulir(ubah), "")
		var out struct{ Kolom map[string]string }
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 422 || len(out.Kolom) != 1 || out.Kolom[kolom] == "" {
			t.Errorf("%s: %d %s", kolom, w.Code, w.Body)
		}
	}
	e := siapkan(t, "")
	if w := minta(e, "POST", "/api/penawaran", "{", ""); w.Code != 400 {
		t.Errorf("json rusak: %d", w.Code)
	}
	if w := minta(e, "POST", "/api/penawaran", formulir(map[string]string{"nama": strings.Repeat("a", 20000)}), ""); w.Code != 413 {
		t.Errorf("isian besar: %d", w.Code)
	}
}

func TestBotTidakTersimpan(t *testing.T) {
	e := siapkan(t, tokenTes)
	if w := minta(e, "POST", "/api/penawaran", formulir(map[string]string{"situs": "http://spam"}), ""); w.Code != 201 {
		t.Fatal(w.Code)
	}
	if w := minta(e, "GET", "/api/admin/penawaran", "", tokenTes); !strings.Contains(w.Body.String(), `"total":0`) {
		t.Fatal(w.Body)
	}
}

func TestAdminTertutup(t *testing.T) {
	e := siapkan(t, tokenTes)
	for _, tok := range []string{"", "salah"} {
		if w := minta(e, "GET", "/api/admin/penawaran", "", tok); w.Code != 401 {
			t.Errorf("token %q: %d", tok, w.Code)
		}
	}
	if w := minta(siapkan(t, ""), "GET", "/api/admin/penawaran", "", ""); w.Code != 404 {
		t.Errorf("admin tanpa token: %d", w.Code)
	}
}

func TestBatasKirim(t *testing.T) {
	e := siapkan(t, "")
	for i := range 6 {
		w := minta(e, "POST", "/api/penawaran", formulir(nil), "")
		if mau := map[bool]int{true: 201, false: 429}[i < 5]; w.Code != mau {
			t.Fatalf("kiriman %d: %d, mau %d", i+1, w.Code, mau)
		}
	}
}

func TestHalaman(t *testing.T) {
	e := siapkan(t, "")
	for _, p := range []string{"/", "/unit.html", "/detail.html", "/penawaran.html", "/kredit.html", "/404.html"} {
		w := minta(e, http.MethodGet, p, "", "")
		if w.Code != 200 || !strings.Contains(w.Body.String(), "Mock up, hanya contoh.") {
			t.Errorf("%s: %d atau catatan contoh hilang", p, w.Code)
		}
		if w.Header().Get("Content-Security-Policy") == "" {
			t.Errorf("%s tanpa CSP", p)
		}
	}
}

func alamat(e *echo.Echo, asal, xff, body string) int {
	r := httptest.NewRequest("POST", "/api/penawaran", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.RemoteAddr = asal
	if xff != "" {
		r.Header.Set("X-Forwarded-For", xff)
	}
	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	return w.Code
}

func TestModeDemoTidakMenyimpanKontak(t *testing.T) {
	p := filepath.Join(t.TempDir(), "demo.db")
	db, err := openDB(p)
	if err != nil {
		t.Fatal(err)
	}
	e, err := newServer(db, Config{Demo: true, MaksPerHari: 10, AdminToken: tokenTes}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	besok := time.Now().In(wib).AddDate(0, 0, 1).Format(time.DateOnly)
	if w := minta(e, "POST", "/api/penawaran", formulir(map[string]string{"mulai": besok}), ""); w.Code != 201 || !strings.Contains(w.Body.String(), "RC-") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := minta(e, "POST", "/api/penawaran", formulir(map[string]string{"mulai": besok, "whatsapp": "1"}), ""); w.Code != 422 {
		t.Errorf("isian demo tetap harus diperiksa: %d", w.Code)
	}
	if w := minta(e, "GET", "/api/admin/penawaran", "", tokenTes); !strings.Contains(w.Body.String(), "Bekasi") {
		t.Errorf("alat dan kota harus tersimpan: %s", w.Body)
	}
	s, _ := db.DB()
	s.Close()
	isi, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, rahasia := range []string{"Budi", "81234567890"} {
		if bytes.Contains(isi, []byte(rahasia)) {
			t.Errorf("%q ada di file database", rahasia)
		}
	}
}

func TestTeksFormSesuaiMode(t *testing.T) {
	for demo, mau := range map[bool]string{true: "lalu dibuang", false: "disimpan di server ini"} {
		w := minta(siapkanCfg(t, Config{Demo: demo, MaksPerHari: 1}), "GET", "/penawaran.html", "", "")
		if !strings.Contains(w.Body.String(), mau) || strings.Contains(w.Body.String(), "{{") {
			t.Errorf("demo=%t: teks tidak cocok", demo)
		}
	}
}

func TestTinggi(t *testing.T) {
	for _, k := range []struct {
		alat, unit, tinggi string
		kode               int
		mau                string
	}{
		{"boom", "", "", 201, "null"}, {"boom", "", "60", 201, "60"}, {"forklift", "", "17", 201, "null"},
		{"boom", "", "0", 422, ""}, {"boom", "", "17,5", 422, ""}, {"boom", "", "abc", 422, ""},
	} {
		e := siapkan(t, tokenTes)
		w := minta(e, "POST", "/api/penawaran", formulir(map[string]string{"alat": k.alat, "unit_slug": k.unit, "tinggi": k.tinggi}), "")
		if w.Code != k.kode {
			t.Errorf("%+v: %d", k, w.Code)
		}
		if k.kode == 201 {
			if w = minta(e, "GET", "/api/admin/penawaran", "", tokenTes); !strings.Contains(w.Body.String(), `"tinggi_kerja_m":`+k.mau) {
				t.Errorf("%+v: %s", k, w.Body)
			}
		}
	}
}

// Tiap angka di slider beranda harus punya unit yang jenisnya disarankan.
func TestSliderPunyaUnit(t *testing.T) {
	for h := 6; h <= 25; h++ {
		jenis := "boom"
		if h <= 14 {
			jenis = "scissor"
		}
		ada := false
		for _, u := range unitContoh {
			ada = ada || u.Jenis == jenis && u.Tinggi >= float64(h)
		}
		if !ada {
			t.Errorf("%d m: tidak ada %s", h, jenis)
		}
	}
}

func TestDatabaseLamaIkutBaru(t *testing.T) {
	p := filepath.Join(t.TempDir(), "lama.db")
	db, err := gorm.Open(sqlite.Open(p), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"CREATE TABLE `units` (`id` integer PRIMARY KEY AUTOINCREMENT,`slug` text NOT NULL,`nama` text,`jenis` text,`tinggi` integer,`beban` integer,`tenaga` text,`lokasi` text,`guna` text,`urutan` integer)",
		"CREATE UNIQUE INDEX `idx_units_slug` ON `units`(`slug`)",
		"INSERT INTO units (slug,nama,jenis,tinggi,lokasi) VALUES ('boom-lift-16m','Boom lift 16 m','boom',16,'luar'),('scissor-lift-14m','Scissor lift 14 m','scissor',14,'dalam')",
		"CREATE TABLE `penawarans` (`id` integer PRIMARY KEY AUTOINCREMENT,`kode` text NOT NULL,`alat` text,`unit_slug` text,`kota` text,`mulai` text,`lama_sewa` text,`nama` text,`whats_app` text,`status` text,`created_at` datetime)",
		"INSERT INTO penawarans (kode,alat,unit_slug,kota,nama,whats_app,status) VALUES ('RC-LAMA','boom','boom-lift-16m','Bogor','Contoh','628','baru')",
	} {
		if err := db.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	s, _ := db.DB()
	s.Close()
	if db, err = openDB(p); err != nil {
		t.Fatal(err)
	}
	s, _ = db.DB()
	defer s.Close()
	var units []Unit
	db.Order("urutan").Find(&units)
	if len(units) != 6 || units[0].Tinggi != 7.85 || !units[1].Luar {
		t.Errorf("unit belum baru: %+v", units)
	}
	var lama Penawaran
	if err := db.First(&lama).Error; err != nil || lama.Kode != "RC-LAMA" || lama.UnitSlug != "boom-lift-16m" || lama.WhatsApp != "628" {
		t.Errorf("permintaan lama berubah: %+v %v", lama, err)
	}
}

func TestIsianSalahTidakMemotongJatah(t *testing.T) {
	e := siapkan(t, "")
	for range 6 {
		if w := minta(e, "POST", "/api/penawaran", formulir(map[string]string{"nama": ""}), ""); w.Code != 422 {
			t.Fatal(w.Code)
		}
	}
	if w := minta(e, "POST", "/api/penawaran", formulir(nil), ""); w.Code != 201 {
		t.Errorf("isian benar ditolak: %d", w.Code)
	}
}

func TestJatahPerPengunjung(t *testing.T) {
	proxy, err := bacaProxy("10.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	habiskan := func(e *echo.Echo, asal, xff string) {
		t.Helper()
		for range 5 {
			if k := alamat(e, asal, xff, formulir(nil)); k != 201 {
				t.Fatal(k)
			}
		}
	}
	e := siapkanCfg(t, Config{MaksPerHari: 100, ProxyTepercaya: proxy})
	habiskan(e, "10.0.0.1:1", "203.0.113.1")
	if k := alamat(e, "10.0.0.1:1", "203.0.113.1", formulir(nil)); k != 429 {
		t.Errorf("pengunjung sama: %d", k)
	}
	if k := alamat(e, "10.0.0.1:1", "198.51.100.9, 203.0.113.1", formulir(nil)); k != 429 {
		t.Errorf("header tambahan dari pengunjung dipercaya: %d", k)
	}
	if k := alamat(e, "10.0.0.1:1", "203.0.113.2", formulir(nil)); k != 201 {
		t.Errorf("pengunjung lain ikut kena: %d", k)
	}
	for nama, c := range map[string]Config{"bukan proxy": {MaksPerHari: 100, ProxyTepercaya: proxy}, "tanpa setelan": {MaksPerHari: 100}} {
		e := siapkanCfg(t, c)
		habiskan(e, "192.168.1.5:1", "203.0.113.1")
		if k := alamat(e, "192.168.1.5:1", "203.0.113.2", formulir(nil)); k != 429 {
			t.Errorf("%s: header palsu dipercaya: %d", nama, k)
		}
	}
	e = siapkan(t, "")
	habiskan(e, "[2001:db8::1]:1", "")
	if k := alamat(e, "[2001:db8::2]:1", "", formulir(nil)); k != 429 {
		t.Errorf("IPv6 satu blok: %d", k)
	}
}

func TestBatasHarian(t *testing.T) {
	e := siapkanCfg(t, Config{MaksPerHari: 3})
	for i := range 4 {
		mau := 201
		if i == 3 {
			mau = 503
		}
		if k := alamat(e, fmt.Sprintf("192.0.2.%d:1", i+1), "", formulir(nil)); k != mau {
			t.Errorf("kiriman %d: %d, mau %d", i+1, k, mau)
		}
	}
}

func TestTeksSah(t *testing.T) {
	for s, mau := range map[string]bool{
		"Budi": true, "Ni'mah D’Arc": true, "José Çelik": true, "李雷": true, "Jl. Raya 5": true, "=SUM(A1)": true,
		"\u200b\u200b": false, "Budi\nX": false, "Budi\x00": false, "Bu\u202edi": false, "\u3164\u3164": false, "12": false, "a": false, "\x1b[31mBudi": false,
	} {
		if teksSah(s) != mau {
			t.Errorf("%q mau %t", s, mau)
		}
	}
}

func TestBerkasDanHead(t *testing.T) {
	e := siapkan(t, "")
	for _, p := range []string{"/foto/", "/foto", "/.env", "/tidak-ada.html"} {
		w := minta(e, "GET", p, "", "")
		if w.Code != 404 || !strings.Contains(w.Body.String(), "Kembali ke beranda") {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	for _, p := range []string{"/", "/unit.html", "/penawaran.html", "/foto/scissor.svg", "/api/units", "/api/health"} {
		if w := minta(e, "HEAD", p, "", ""); w.Code != 200 {
			t.Errorf("HEAD %s: %d", p, w.Code)
		}
	}
	err := fs.WalkDir(webFS, ".", func(p string, d fs.DirEntry, err error) error {
		if p != "." && strings.HasPrefix(d.Name(), ".") {
			t.Errorf("%s ikut ke hasil build", p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLogAdmin(t *testing.T) {
	var b bytes.Buffer
	log.SetOutput(&b)
	defer log.SetOutput(os.Stderr)
	e := siapkan(t, tokenTes)
	minta(e, "POST", "/api/penawaran", formulir(nil), "")
	minta(e, "GET", "/api/admin/penawaran", "", "token-yang-salah")
	minta(e, "GET", "/api/admin/penawaran?token=bocor", "", tokenTes)
	isi := b.String()
	if !strings.Contains(isi, "status=401") || !strings.Contains(isi, "status=200") {
		t.Errorf("akses tidak tercatat: %s", isi)
	}
	for _, x := range []string{tokenTes, "token-yang-salah", "bocor", "Budi", "81234567890"} {
		if strings.Contains(isi, x) {
			t.Errorf("%q ada di log", x)
		}
	}
}

func TestIzinFileDatabase(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.db")
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := openDB(p)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := db.DB()
	defer s.Close()
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
		t.Errorf("izin %o", info.Mode().Perm())
	}
}

func TestSetelan(t *testing.T) {
	for _, k := range []string{"MODE", "MAKS_PER_HARI", "PROXY_TEPERCAYA", "ADMIN_TOKEN"} {
		t.Setenv(k, "")
	}
	if c, err := loadConfig(); err != nil || !c.Demo || c.MaksPerHari != 200 {
		t.Errorf("bawaan: %+v %v", c, err)
	}
	for k, v := range map[string]string{"MODE": "x", "MAKS_PER_HARI": "0", "PROXY_TEPERCAYA": "bukan-ip", "ADMIN_TOKEN": "pendek"} {
		t.Setenv(k, v)
		if _, err := loadConfig(); err == nil {
			t.Errorf("%s=%s diterima", k, v)
		}
		t.Setenv(k, "")
	}
}

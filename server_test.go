package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
)

const tokenTes = "token-palsu-khusus-untuk-pengetesan-saja"

func siapkan(t *testing.T, token string) *echo.Echo {
	t.Helper()
	db, err := openDB(filepath.Join(t.TempDir(), "tes.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s, _ := db.DB(); s.Close() })
	// 31 Des 2026 pukul 20.00 UTC, di Indonesia sudah 1 Jan 2027.
	e, err := newServer(db, token, func() time.Time { return time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC) })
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
	m := map[string]string{"alat": "boom", "unit_slug": "boom-lift-20m", "kota": "Bekasi", "mulai": "2027-01-05", "lama_sewa": "mingguan", "nama": "Budi Contoh", "whatsapp": "0812-3456-7890"}
	for k, v := range ubah {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func TestFilterUnit(t *testing.T) {
	e := siapkan(t, "")
	for path, mau := range map[string]int{
		"/api/units": 6, "/api/units?jenis=boom": 2, "/api/units?lokasi=dalam": 3,
		"/api/units?jenis=boom&lokasi=dalam": 0, "/api/units?tinggi_min=15": 2, "/api/units?tinggi_min=20": 1,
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
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Data) != 1 || out.Data[0].WhatsApp != "6281234567890" {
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
	for kolom, nilai := range map[string]string{"alat": "x", "kota": " ", "mulai": "2026-12-31", "lama_sewa": "", "nama": strings.Repeat("a", 81), "whatsapp": "123", "unit_slug": "forklift-5-ton"} {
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
	for _, p := range []string{"/", "/unit.html", "/detail.html", "/penawaran.html", "/kredit.html"} {
		w := minta(e, http.MethodGet, p, "", "")
		if w.Code != 200 || !strings.Contains(w.Body.String(), "Mock up, hanya contoh.") {
			t.Errorf("%s: %d atau catatan contoh hilang", p, w.Code)
		}
		if w.Header().Get("Content-Security-Policy") == "" {
			t.Errorf("%s tanpa CSP", p)
		}
	}
}

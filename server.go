package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
)

//go:embed web
var webFS embed.FS

type app struct {
	db    *gorm.DB
	cfg   Config
	now   func() time.Time
	kirim middleware.RateLimiterStore
}

var (
	jenisSah  = map[string]string{"scissor": "Scissor lift", "boom": "Boom lift", "forklift": "Forklift", "belum-tahu": "Belum tahu"}
	lamaSah   = map[string]bool{"harian": true, "mingguan": true, "bulanan": true}
	statusSah = map[string]bool{"baru": true, "dihubungi": true, "selesai": true}
	nomorHP   = regexp.MustCompile(`^(?:\+?62|0)8[0-9]{7,11}$`)
	pemisah   = strings.NewReplacer(" ", "", "-", "", ".", "", "(", "", ")", "")
	wib       = time.FixedZone("WIB", 7*3600)
)

func newServer(db *gorm.DB, cfg Config, now func() time.Time) (*echo.Echo, error) {
	// Cuma isian yang benar yang memotong jatah kirim ini.
	a := &app{db: db, cfg: cfg, now: now, kirim: jatah(5, 5)}
	e := echo.New()
	e.HideBanner = true
	e.IPExtractor = pembacaIP(cfg.ProxyTepercaya)
	e.HTTPErrorHandler = errorJSON
	e.Use(middleware.Recover())
	e.Use(middleware.BodyLimit("16K"))
	e.Use(middleware.SecureWithConfig(middleware.SecureConfig{
		ContentTypeNosniff:    "nosniff",
		XFrameOptions:         "DENY",
		ReferrerPolicy:        "same-origin",
		ContentSecurityPolicy: "default-src 'self'; style-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'",
	}))

	baca := []string{http.MethodGet, http.MethodHead}
	api := e.Group("/api")
	api.Match(baca, "/health", func(c echo.Context) error { return c.JSON(http.StatusOK, echo.Map{"status": "ok"}) })
	api.Match(baca, "/units", a.daftarUnit)
	api.Match(baca, "/units/:slug", a.detailUnit)
	api.POST("/penawaran", a.buatPenawaran, batasi(jatah(60, 30)))

	admin := api.Group("/admin", a.catatAdmin, batasi(jatah(60, 30)), a.wajibAdmin)
	admin.GET("/penawaran", a.daftarPenawaran)
	admin.PATCH("/penawaran/:id", a.ubahStatus)
	admin.DELETE("/penawaran/:id", a.hapusPenawaran)
	api.Any("/*", func(echo.Context) error { return echo.ErrNotFound })

	web, err := fs.Sub(webFS, "web")
	if err != nil {
		return nil, err
	}
	form, err := halamanForm(web, cfg.Demo)
	if err != nil {
		return nil, err
	}
	e.Match(baca, "/penawaran.html", func(c echo.Context) error { return c.HTMLBlob(http.StatusOK, form) })
	hilang, err := fs.ReadFile(web, "404.html")
	if err != nil {
		return nil, err
	}
	berkas := http.FileServerFS(web)
	e.Match(baca, "/*", func(c echo.Context) error {
		nama := strings.Trim(path.Clean("/"+c.Request().URL.Path), "/")
		if nama == "" {
			nama = "index.html"
		}
		if info, err := fs.Stat(web, nama); err != nil || info.IsDir() {
			return c.HTMLBlob(http.StatusNotFound, hilang)
		}
		berkas.ServeHTTP(c.Response(), c.Request())
		return nil
	})
	return e, nil
}

// halamanForm mengisi teks formulir sesuai mode, supaya selalu cocok dengan yang disimpan server.
func halamanForm(web fs.FS, demo bool) ([]byte, error) {
	t, err := template.ParseFS(web, "penawaran.html")
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	err = t.Execute(&b, map[string]bool{"Demo": demo})
	return b.Bytes(), err
}

// pembacaIP memakai alamat koneksi langsung, kecuali koneksinya datang dari proxy yang didaftarkan.
func pembacaIP(proxy []*net.IPNet) echo.IPExtractor {
	if len(proxy) == 0 {
		return echo.ExtractIPDirect()
	}
	opsi := []echo.TrustOption{echo.TrustLoopback(false), echo.TrustLinkLocal(false), echo.TrustPrivateNet(false)}
	for _, p := range proxy {
		opsi = append(opsi, echo.TrustIPRange(p))
	}
	return echo.ExtractIPFromXFFHeader(opsi...)
}

func jatah(perMenit float64, burst int) middleware.RateLimiterStore {
	return middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{
		Rate: rate.Limit(perMenit / 60), Burst: burst, ExpiresIn: 10 * time.Minute,
	})
}

func batasi(store middleware.RateLimiterStore) echo.MiddlewareFunc {
	return middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
		Store:               store,
		IdentifierExtractor: func(c echo.Context) (string, error) { return pengunjung(c), nil },
	})
}

// pengunjung menghitung IPv6 per blok /64, karena satu pelanggan internet biasanya dapat satu blok.
func pengunjung(c echo.Context) string {
	ip, err := netip.ParseAddr(c.RealIP())
	if err != nil {
		return c.RealIP()
	}
	ip = ip.Unmap().WithZone("")
	if ip.Is6() {
		if blok, err := ip.Prefix(64); err == nil {
			return blok.String()
		}
	}
	return ip.String()
}

var errPenuh = errors.New("batas harian tercapai")

func errorJSON(err error, c echo.Context) {
	if c.Response().Committed {
		return
	}
	code, msg := http.StatusInternalServerError, "Ada gangguan di server. Coba lagi sebentar."
	var he *echo.HTTPError
	if errors.Is(err, errPenuh) {
		code, msg = http.StatusServiceUnavailable, "Formulir sudah menerima banyak permintaan hari ini. Coba lagi besok."
		_ = c.JSON(code, echo.Map{"pesan": msg})
		return
	}
	if errors.As(err, &he) {
		code = he.Code
		switch code {
		case http.StatusNotFound:
			msg = "Data tidak ditemukan."
		case http.StatusTooManyRequests:
			msg = "Terlalu banyak permintaan. Coba lagi sekitar 15 detik lagi."
			c.Response().Header().Set(echo.HeaderRetryAfter, "15")
		case http.StatusUnauthorized:
			msg = "Token admin salah atau belum diisi."
		case http.StatusRequestEntityTooLarge:
			msg = "Isian terlalu besar."
		default:
			if code < 500 {
				msg = "Permintaan tidak valid."
			}
		}
	}
	if code >= 500 {
		c.Logger().Error(err)
	}
	_ = c.JSON(code, echo.Map{"pesan": msg})
}

func (a *app) daftarUnit(c echo.Context) error {
	q := a.db.Order("urutan")
	if v := c.QueryParam("jenis"); v != "" {
		if _, ok := jenisSah[v]; !ok {
			return echo.ErrBadRequest
		}
		q = q.Where("jenis = ?", v)
	}
	if v := c.QueryParam("lokasi"); v != "" {
		switch v {
		case "dalam":
			q = q.Where("dalam")
		case "luar":
			q = q.Where("luar")
		default:
			return echo.ErrBadRequest
		}
	}
	if v := c.QueryParam("tinggi_min"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 200 {
			return echo.ErrBadRequest
		}
		q = q.Where("tinggi >= ?", n)
	}
	units := []Unit{}
	if err := q.Find(&units).Error; err != nil {
		return err
	}
	return c.JSON(http.StatusOK, echo.Map{"data": units, "total": len(units)})
}

func (a *app) detailUnit(c echo.Context) error {
	var u Unit
	err := a.db.Where("slug = ?", c.Param("slug")).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return echo.ErrNotFound
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, echo.Map{"data": u})
}

type isian struct {
	Alat     string `json:"alat"`
	UnitSlug string `json:"unit_slug"`
	Tinggi   string `json:"tinggi"`
	Kota     string `json:"kota"`
	Mulai    string `json:"mulai"`
	LamaSewa string `json:"lama_sewa"`
	Nama     string `json:"nama"`
	WhatsApp string `json:"whatsapp"`
	Situs    string `json:"situs"` // jebakan bot, manusia tidak melihat kolom ini
}

func rapikanNomor(s string) (string, bool) {
	s = pemisah.Replace(strings.TrimSpace(s))
	if !nomorHP.MatchString(s) {
		return "", false
	}
	s = strings.TrimPrefix(s, "+")
	if strings.HasPrefix(s, "0") {
		s = "62" + s[1:]
	}
	return s, true
}

// teksSah menolak teks tanpa huruf dan karakter yang tidak kelihatan.
func teksSah(s string) bool {
	if n := utf8.RuneCountInString(s); n < 2 || n > 80 {
		return false
	}
	adaHuruf := false
	for _, r := range s {
		if unicode.In(r, unicode.C, unicode.Zl, unicode.Zp, unicode.Other_Default_Ignorable_Code_Point) {
			return false
		}
		adaHuruf = adaHuruf || unicode.IsLetter(r)
	}
	return adaHuruf
}

const tinggiMin, tinggiMaks = 1, 60

// bacaTinggi mengembalikan nil kalau kolomnya kosong atau alatnya forklift.
func bacaTinggi(in *isian) (*int, bool) {
	s := strings.TrimSpace(in.Tinggi)
	if s == "" || in.Alat == "forklift" {
		return nil, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < tinggiMin || n > tinggiMaks {
		return nil, false
	}
	return &n, true
}

func (a *app) periksa(in *isian) (map[string]string, error) {
	salah := map[string]string{}
	in.Kota, in.Nama = strings.TrimSpace(in.Kota), strings.TrimSpace(in.Nama)
	if !teksSah(in.Kota) {
		salah["kota"] = "Isi kota proyek dengan huruf biasa, 2 sampai 80 karakter."
	}
	if !teksSah(in.Nama) {
		salah["nama"] = "Isi nama dengan huruf biasa, 2 sampai 80 karakter."
	}
	if _, ok := bacaTinggi(in); !ok {
		salah["tinggi"] = fmt.Sprintf("Isi tinggi kerja %d sampai %d meter tanpa koma, atau kosongkan.", tinggiMin, tinggiMaks)
	}
	if _, ok := jenisSah[in.Alat]; !ok {
		salah["alat"] = "Pilih jenis alat."
	}
	if !lamaSah[in.LamaSewa] {
		salah["lama_sewa"] = "Pilih lama sewa."
	}
	if hp, ok := rapikanNomor(in.WhatsApp); ok {
		in.WhatsApp = hp
	} else {
		salah["whatsapp"] = "Isi nomor HP Indonesia, contoh 081234567890."
	}
	hariIni := a.now().In(wib).Format(time.DateOnly)
	batas := a.now().In(wib).AddDate(2, 0, 0).Format(time.DateOnly)
	if t, err := time.Parse(time.DateOnly, in.Mulai); err != nil {
		salah["mulai"] = "Pilih tanggal mulai sewa."
	} else if d := t.Format(time.DateOnly); d < hariIni {
		salah["mulai"] = "Tanggal mulai sudah lewat."
	} else if d > batas {
		salah["mulai"] = "Tanggal mulai paling jauh dua tahun lagi."
	}
	if in.UnitSlug != "" {
		var u Unit
		err := a.db.Where("slug = ?", in.UnitSlug).First(&u).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		if err != nil || u.Jenis != in.Alat {
			salah["unit_slug"] = "Unit tidak cocok dengan jenis alat."
		}
	}
	return salah, nil
}

func (a *app) buatPenawaran(c echo.Context) error {
	if !strings.HasPrefix(c.Request().Header.Get(echo.HeaderContentType), echo.MIMEApplicationJSON) {
		return echo.ErrUnsupportedMediaType
	}
	var in isian
	if err := c.Bind(&in); err != nil {
		return err
	}
	kode := "RC-" + rand.Text()[:8]
	if in.Situs != "" { // pura-pura berhasil supaya bot tidak mencoba lagi
		return c.JSON(http.StatusCreated, echo.Map{"kode": kode})
	}
	salah, err := a.periksa(&in)
	if err != nil {
		return err
	}
	if len(salah) > 0 {
		return c.JSON(http.StatusUnprocessableEntity, echo.Map{"pesan": "Ada isian yang perlu dibetulkan.", "kolom": salah})
	}
	if ok, err := a.kirim.Allow(pengunjung(c)); err != nil || !ok {
		return echo.ErrTooManyRequests
	}
	tinggi, _ := bacaTinggi(&in)
	p := Penawaran{Kode: kode, Alat: in.Alat, UnitSlug: in.UnitSlug, Tinggi: tinggi, Kota: in.Kota, Mulai: in.Mulai,
		LamaSewa: in.LamaSewa, Nama: in.Nama, WhatsApp: in.WhatsApp, Status: "baru", CreatedAt: a.now().UTC()}
	if a.cfg.Demo {
		p.Nama, p.WhatsApp = "", ""
	}
	if err := a.simpan(&p); err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, echo.Map{"kode": p.Kode})
}

// simpan menghitung dan menulis dalam satu transaksi, supaya batas harian tidak terlewati.
func (a *app) simpan(p *Penawaran) error {
	return a.db.Transaction(func(tx *gorm.DB) error {
		var n int64
		if err := tx.Model(&Penawaran{}).Where("created_at > ?", a.now().UTC().Add(-24*time.Hour)).Count(&n).Error; err != nil {
			return err
		}
		if n >= int64(a.cfg.MaksPerHari) {
			return errPenuh
		}
		return tx.Create(p).Error
	})
}

// catatAdmin mencatat akses admin tanpa token, query, maupun isi data.
func (a *app) catatAdmin(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if err := next(c); err != nil {
			c.Error(err)
		}
		log.Printf("admin ip=%s metode=%q path=%q status=%d", pengunjung(c), c.Request().Method, c.Request().URL.Path, c.Response().Status)
		return nil
	}
}

func (a *app) wajibAdmin(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if a.cfg.AdminToken == "" {
			return echo.ErrNotFound
		}
		got, ok := strings.CutPrefix(c.Request().Header.Get(echo.HeaderAuthorization), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(got), []byte(a.cfg.AdminToken)) != 1 {
			return echo.ErrUnauthorized
		}
		c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
		return next(c)
	}
}

func (a *app) daftarPenawaran(c echo.Context) error {
	q := a.db.Order("id desc").Limit(100)
	if v := c.QueryParam("status"); v != "" {
		if !statusSah[v] {
			return echo.ErrBadRequest
		}
		q = q.Where("status = ?", v)
	}
	if v := c.QueryParam("sebelum_id"); v != "" {
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return echo.ErrBadRequest
		}
		q = q.Where("id < ?", n)
	}
	list := []Penawaran{}
	if err := q.Find(&list).Error; err != nil {
		return err
	}
	return c.JSON(http.StatusOK, echo.Map{"data": list, "total": len(list)})
}

func (a *app) ubahStatus(c echo.Context) error {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return echo.ErrBadRequest
	}
	var in struct {
		Status string `json:"status"`
	}
	if err := c.Bind(&in); err != nil {
		return err
	}
	if !statusSah[in.Status] {
		return echo.ErrBadRequest
	}
	return selesai(c, a.db.Model(&Penawaran{}).Where("id = ?", id).Update("status", in.Status))
}

func (a *app) hapusPenawaran(c echo.Context) error {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		return echo.ErrBadRequest
	}
	return selesai(c, a.db.Where("id = ?", id).Delete(&Penawaran{}))
}

func selesai(c echo.Context, r *gorm.DB) error {
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected == 0 {
		return echo.ErrNotFound
	}
	return c.NoContent(http.StatusNoContent)
}

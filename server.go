package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"errors"
	"io/fs"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"golang.org/x/time/rate"
	"gorm.io/gorm"
)

//go:embed all:web
var webFS embed.FS

type app struct {
	db    *gorm.DB
	token string
	now   func() time.Time
}

var (
	jenisSah  = map[string]string{"scissor": "Scissor lift", "boom": "Boom lift", "forklift": "Forklift", "belum-tahu": "Belum tahu"}
	lamaSah   = map[string]bool{"harian": true, "mingguan": true, "bulanan": true}
	statusSah = map[string]bool{"baru": true, "dihubungi": true, "selesai": true}
	nomorHP   = regexp.MustCompile(`^(?:\+?62|0)8[0-9]{7,11}$`)
	pemisah   = strings.NewReplacer(" ", "", "-", "", ".", "", "(", "", ")", "")
	wib       = time.FixedZone("WIB", 7*3600)
)

func newServer(db *gorm.DB, token string, now func() time.Time) (*echo.Echo, error) {
	a := &app{db: db, token: token, now: now}
	e := echo.New()
	e.HideBanner = true
	// Alamat koneksi langsung, supaya batas permintaan tidak bisa diakali lewat header.
	e.IPExtractor = echo.ExtractIPDirect()
	e.HTTPErrorHandler = errorJSON
	e.Use(middleware.Recover())
	e.Use(middleware.BodyLimit("16K"))
	e.Use(middleware.SecureWithConfig(middleware.SecureConfig{
		ContentTypeNosniff:    "nosniff",
		XFrameOptions:         "DENY",
		ReferrerPolicy:        "same-origin",
		ContentSecurityPolicy: "default-src 'self'; style-src 'self' https://fonts.googleapis.com; font-src https://fonts.gstatic.com; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'",
	}))

	api := e.Group("/api")
	api.GET("/health", func(c echo.Context) error { return c.JSON(http.StatusOK, echo.Map{"status": "ok"}) })
	api.GET("/units", a.daftarUnit)
	api.GET("/units/:slug", a.detailUnit)
	batas := func(perMenit float64, burst int) echo.MiddlewareFunc {
		return middleware.RateLimiter(middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{
			Rate: rate.Limit(perMenit / 60), Burst: burst, ExpiresIn: 10 * time.Minute,
		}))
	}
	api.POST("/penawaran", a.buatPenawaran, batas(5, 5))

	admin := api.Group("/admin", batas(60, 30), a.wajibAdmin)
	admin.GET("/penawaran", a.daftarPenawaran)
	admin.PATCH("/penawaran/:id", a.ubahStatus)
	admin.DELETE("/penawaran/:id", a.hapusPenawaran)
	api.Any("/*", func(echo.Context) error { return echo.ErrNotFound })

	web, err := fs.Sub(webFS, "web")
	if err != nil {
		return nil, err
	}
	e.GET("/*", echo.WrapHandler(http.FileServerFS(web)))
	return e, nil
}

func errorJSON(err error, c echo.Context) {
	if c.Response().Committed {
		return
	}
	code, msg := http.StatusInternalServerError, "Ada gangguan di server. Coba lagi sebentar."
	var he *echo.HTTPError
	if errors.As(err, &he) {
		code = he.Code
		switch code {
		case http.StatusNotFound:
			msg = "Data tidak ditemukan."
		case http.StatusTooManyRequests:
			msg = "Terlalu banyak permintaan. Coba lagi beberapa menit lagi."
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
		if v != "dalam" && v != "luar" {
			return echo.ErrBadRequest
		}
		q = q.Where("lokasi = ?", v)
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

func (a *app) periksa(in *isian) (map[string]string, error) {
	salah := map[string]string{}
	in.Kota, in.Nama = strings.TrimSpace(in.Kota), strings.TrimSpace(in.Nama)
	if n := utf8.RuneCountInString(in.Kota); n < 2 || n > 80 {
		salah["kota"] = "Isi kota proyek, 2 sampai 80 huruf."
	}
	if n := utf8.RuneCountInString(in.Nama); n < 2 || n > 80 {
		salah["nama"] = "Isi nama, 2 sampai 80 huruf."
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
	p := Penawaran{Kode: kode, Alat: in.Alat, UnitSlug: in.UnitSlug, Kota: in.Kota, Mulai: in.Mulai,
		LamaSewa: in.LamaSewa, Nama: in.Nama, WhatsApp: in.WhatsApp, Status: "baru"}
	if err := a.db.Create(&p).Error; err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, echo.Map{"kode": p.Kode})
}

func (a *app) wajibAdmin(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if a.token == "" {
			return echo.ErrNotFound
		}
		got, ok := strings.CutPrefix(c.Request().Header.Get(echo.HeaderAuthorization), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(got), []byte(a.token)) != 1 {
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

package main

import (
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

// Unit adalah alat yang tampil di katalog.
type Unit struct {
	ID     uint   `gorm:"primaryKey" json:"-"`
	Slug   string `gorm:"uniqueIndex;not null" json:"slug"`
	Nama   string `json:"nama"`
	Jenis  string `gorm:"index" json:"jenis"`
	Tinggi int    `json:"tinggi_m"`
	Beban  int    `json:"beban_kg"`
	Tenaga string `json:"tenaga"`
	Lokasi string `gorm:"index" json:"lokasi"`
	Guna   string `json:"guna"`
	Urutan int    `json:"-"`
}

// Penawaran adalah permintaan dari formulir.
type Penawaran struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Kode      string    `gorm:"uniqueIndex;not null" json:"kode"`
	Alat      string    `json:"alat"`
	UnitSlug  string    `json:"unit_slug"`
	Kota      string    `json:"kota"`
	Mulai     string    `json:"mulai"`
	LamaSewa  string    `json:"lama_sewa"`
	Nama      string    `json:"nama"`
	WhatsApp  string    `json:"whatsapp"`
	Status    string    `gorm:"index" json:"status"`
	CreatedAt time.Time `json:"dibuat_pada"`
}

// Spesifikasi di bawah adalah contoh, bukan data stok perusahaan.
var unitContoh = []Unit{
	{Slug: "scissor-lift-10m", Nama: "Scissor lift 10 m", Jenis: "scissor", Tinggi: 10, Beban: 230, Tenaga: "Listrik", Lokasi: "dalam", Guna: "Pasang lampu, plafon, dan instalasi di gudang atau mal.", Urutan: 1},
	{Slug: "scissor-lift-14m", Nama: "Scissor lift 14 m", Jenis: "scissor", Tinggi: 14, Beban: 320, Tenaga: "Listrik", Lokasi: "dalam", Guna: "Pekerjaan atap gudang tinggi dengan lantai yang rata.", Urutan: 2},
	{Slug: "boom-lift-16m", Nama: "Boom lift 16 m", Jenis: "boom", Tinggi: 16, Beban: 230, Tenaga: "Diesel", Lokasi: "luar", Guna: "Fasad dan struktur baja yang terhalang benda di bawahnya.", Urutan: 3},
	{Slug: "boom-lift-20m", Nama: "Boom lift 20 m", Jenis: "boom", Tinggi: 20, Beban: 230, Tenaga: "Diesel", Lokasi: "luar", Guna: "Titik tinggi di area proyek dengan jangkauan ke samping.", Urutan: 4},
	{Slug: "forklift-2-5-ton", Nama: "Forklift 2,5 ton", Jenis: "forklift", Tinggi: 3, Beban: 2500, Tenaga: "Listrik", Lokasi: "dalam", Guna: "Pindah palet harian di gudang tanpa asap knalpot.", Urutan: 5},
	{Slug: "forklift-5-ton", Nama: "Forklift 5 ton", Jenis: "forklift", Tinggi: 3, Beban: 5000, Tenaga: "Diesel", Lokasi: "luar", Guna: "Bongkar muat material berat di halaman pabrik.", Urutan: 6},
}

func openDB(path string) (*gorm.DB, error) {
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1) // SQLite cuma punya satu penulis
	if err := db.AutoMigrate(&Unit{}, &Penawaran{}); err != nil {
		return nil, err
	}
	seed := append([]Unit(nil), unitContoh...)
	err = db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "slug"}}, DoNothing: true}).Create(&seed).Error
	return db, err
}

package main

import (
	"os"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

// Unit adalah alat yang tampil di katalog.
type Unit struct {
	ID     uint    `gorm:"primaryKey" json:"-"`
	Slug   string  `gorm:"uniqueIndex;not null" json:"slug"`
	Nama   string  `json:"nama"`
	Jenis  string  `gorm:"index" json:"jenis"`
	Tinggi float64 `json:"tinggi_m"` // tinggi kerja untuk lift, tinggi angkat untuk forklift
	Beban  int     `json:"beban_kg"`
	Tenaga string  `json:"tenaga"`
	Dalam  bool    `json:"dalam_ruangan"`
	Luar   bool    `json:"luar_ruangan"`
	Guna   string  `json:"guna"`
	Model  string  `json:"model"`       // diisi kalau modelnya terbaca di foto
	Sumber string  `json:"sumber_spek"` // halaman spesifikasi pabrik
	Urutan int     `json:"-"`
}

// Penawaran adalah permintaan dari formulir.
type Penawaran struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Kode      string    `gorm:"uniqueIndex;not null" json:"kode"`
	Alat      string    `json:"alat"`
	UnitSlug  string    `json:"unit_slug"`
	Tinggi    *int      `json:"tinggi_kerja_m"` // kosong kalau tidak diisi atau forklift
	Kota      string    `json:"kota"`
	Mulai     string    `json:"mulai"`
	LamaSewa  string    `json:"lama_sewa"`
	Nama      string    `json:"nama"`
	WhatsApp  string    `json:"whatsapp"`
	Status    string    `gorm:"index" json:"status"`
	CreatedAt time.Time `json:"dibuat_pada"`
}

// Unit yang punya Sumber memakai angka pabrik. Sisanya angka contoh.
// Tiap server nyala, isi tabel unit disamakan dengan daftar ini.
var unitContoh = []Unit{
	{Slug: "scissor-lift-7-8m", Nama: "Scissor lift 7,8 m", Jenis: "scissor", Tinggi: 7.85, Beban: 227, Tenaga: "Listrik", Dalam: true, Luar: true, Guna: "Pasang lampu, plafon, dan instalasi di lantai yang rata dan keras.", Model: "Genie GS-1930", Sumber: "https://www.genielift.com/en/aerial-lifts/slab-scissor-lifts/gs1930", Urutan: 1},
	{Slug: "scissor-lift-14m", Nama: "Scissor lift 14 m", Jenis: "scissor", Tinggi: 14, Beban: 320, Tenaga: "Listrik", Dalam: true, Luar: true, Guna: "Pekerjaan atap gudang dan dinding luar di lantai yang rata.", Urutan: 2},
	{Slug: "boom-lift-20m", Nama: "Boom lift 20 m", Jenis: "boom", Tinggi: 20, Beban: 230, Tenaga: "Diesel", Luar: true, Guna: "Titik tinggi di area proyek dengan jangkauan ke samping.", Urutan: 3},
	{Slug: "boom-lift-25-7m", Nama: "Boom lift 25,7 m", Jenis: "boom", Tinggi: 25.77, Beban: 227, Tenaga: "Diesel", Luar: true, Guna: "Fasad dan struktur baja yang terhalang benda di bawahnya.", Model: "Genie Z-80/60", Sumber: "https://genielift.com/en-in/aerial-lifts/articulated-boom-lifts/z-80-60", Urutan: 4},
	{Slug: "forklift-1-5-ton", Nama: "Forklift 1,5 ton", Jenis: "forklift", Tinggi: 3, Beban: 1500, Tenaga: "LPG", Dalam: true, Luar: true, Guna: "Pindah palet harian di gudang yang ventilasinya baik.", Urutan: 5},
	{Slug: "forklift-5-ton", Nama: "Forklift 5 ton", Jenis: "forklift", Tinggi: 3, Beban: 5000, Tenaga: "Diesel", Luar: true, Guna: "Bongkar muat material berat di halaman pabrik.", Urutan: 6},
}

func openDB(path string) (*gorm.DB, error) {
	// File database berisi data pelanggan, jadi cuma pemiliknya yang boleh baca.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, err
	}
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
	return db, samakanUnit(db)
}

func samakanUnit(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		slugs := make([]string, len(unitContoh))
		for i, u := range unitContoh {
			slugs[i] = u.Slug
		}
		if err := tx.Where("slug NOT IN ?", slugs).Delete(&Unit{}).Error; err != nil {
			return err
		}
		isi := append([]Unit(nil), unitContoh...)
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "slug"}},
			DoUpdates: clause.AssignmentColumns([]string{"nama", "jenis", "tinggi", "beban", "tenaga",
				"dalam", "luar", "guna", "model", "sumber", "urutan"}),
		}).Create(&isi).Error
	})
}

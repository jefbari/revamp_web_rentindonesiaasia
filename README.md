# Konsep revamp Rentcorp

> [!IMPORTANT]
> **Disclaimer: ini mock up, hanya contoh.**
>
> - Konsep ini dibuat untuk portofolio, **bukan website resmi Rentcorp / PT Rent Indonesia Asia**, dan tidak dikomersialkan.
> - Project ini tidak berafiliasi dengan, disponsori, atau disetujui oleh perusahaan tersebut. Nama dan merek dagang adalah milik pemiliknya masing-masing.
> - Spesifikasi unit, alur sewa, dan kontak di sini data contoh, bukan informasi asli perusahaan.
> - Foto hanya mewakili jenis alat, bukan unit milik Rentcorp.

## Isi

- Backend Go (Echo, GORM, SQLite), sekaligus menyajikan halaman web
- Halaman di `web/`: beranda, pilihan unit, detail unit, form penawaran, kredit foto

## Cara jalanin

Butuh Go versi di `go.mod` atau lebih baru.

```sh
cp .env.example .env
go run .
```

Buka http://127.0.0.1:8090. Tes: `go test ./...`

## API

| Alamat | Fungsi |
|---|---|
| `GET /api/units?jenis=&lokasi=&tinggi_min=` | Daftar unit |
| `GET /api/units/:slug` | Detail unit |
| `POST /api/penawaran` | Kirim permintaan, maksimal 5 per menit per alamat IP |
| `GET /api/admin/penawaran?status=&sebelum_id=` | Daftar permintaan, 100 terbaru |
| `PATCH /api/admin/penawaran/:id` | Ubah status: `baru`, `dihubungi`, `selesai` |
| `DELETE /api/admin/penawaran/:id` | Hapus permintaan |

API admin mati sampai `ADMIN_TOKEN` diisi di `.env`. Kirim token lewat header `Authorization: Bearer <token>`.

## Aturan key dan data

- Key, token, dan password asli cuma ditaruh di `.env`. File itu sudah diabaikan git.
- `.env.example` cuma boleh berisi nilai palsu atau kosong.
- Jangan taruh rahasia di `web/`, karena semua isinya bisa dibaca pengunjung.
- Permintaan yang masuk berisi nama dan nomor HP, tersimpan di `data/`. Folder itu juga nggak ikut git.
- Kalau dipasang di belakang reverse proxy, atur dulu `IPExtractor` di `server.go`, karena sekarang batas kirim memakai alamat koneksi langsung.

## Foto

Foto diambil dari Wikimedia Commons dan mewakili jenis alat, bukan unit milik Rentcorp.
Pembuat dan lisensinya ada di `web/foto.js` dan halaman `/kredit.html`.
`scissor-lift-14m.jpg` berlisensi CC BY-SA 4.0, jadi kreditnya wajib tetap tampil.

## Hak cipta

Hak Cipta © 2026 [jefbari](https://github.com/jefbari). Semua hak dilindungi.

Kode dan desain asli di repo ini boleh dilihat sebagai portofolio, tapi **nggak boleh disalin, diubah, disebarkan, atau dipakai tanpa izin tertulis**.
Foto, nama dan merek Rentcorp, serta library pihak ketiga nggak termasuk, dan tetap mengikuti pemilik dan lisensinya masing-masing. Teks lengkapnya ada di [LICENSE](LICENSE).

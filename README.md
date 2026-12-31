# Konsep revamp Rentcorp

> [!IMPORTANT]
> **Disclaimer: ini mock up, hanya contoh.**
>
> - Konsep ini dibuat untuk portofolio, **bukan website resmi Rentcorp / PT Rent Indonesia Asia**, dan tidak dikomersialkan.
> - Project ini tidak berafiliasi dengan, disponsori, atau disetujui oleh perusahaan tersebut. Nama dan merek dagang adalah milik pemiliknya masing-masing.
> - Daftar unit dan alur sewa di sini data contoh, bukan stok atau informasi asli perusahaan.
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

Go otomatis mengunduh versi yang diminta `go.mod` kalau versi di komputermu lebih lama.

## API

| Alamat | Fungsi |
|---|---|
| `GET /api/units?jenis=&lokasi=&tinggi_min=` | Daftar unit. `lokasi`: `dalam` atau `luar` |
| `GET /api/units/:slug` | Detail unit |
| `POST /api/penawaran` | Kirim permintaan, maksimal 5 yang berhasil per menit per pengunjung |
| `GET /api/admin/penawaran?status=&sebelum_id=` | Daftar permintaan, 100 terbaru |
| `PATCH /api/admin/penawaran/:id` | Ubah status: `baru`, `dihubungi`, `selesai` |
| `DELETE /api/admin/penawaran/:id` | Hapus permintaan |

API admin mati sampai `ADMIN_TOKEN` diisi di `.env`. Kirim token lewat header `Authorization: Bearer <token>`.

## Aturan key dan data

- Key, token, dan password asli cuma ditaruh di `.env`. File itu sudah diabaikan git.
- `.env.example` cuma boleh berisi nilai palsu atau kosong.
- Jangan taruh rahasia di `web/`, karena semua isinya bisa dibaca pengunjung.
- Permintaan tersimpan di `data/`. Folder itu juga nggak ikut git.
- `MODE=demo` (bawaan) nggak menyimpan nama dan nomor WhatsApp. `MODE=biasa` menyimpan semuanya. Data yang sudah tersimpan sebelumnya nggak ikut terhapus.
- Akses ke API admin tercatat di log server, tanpa token dan tanpa data pribadi.
- Kalau dipasang di belakang reverse proxy, isi `PROXY_TEPERCAYA` dengan alamat proxy itu, supaya batas kirim dihitung per pengunjung.

## Data unit

Daftar unit ada di `unitContoh` (`models.go`), dan tabel unit di database disamakan dengan daftar itu tiap server nyala.
Unit yang modelnya terbaca di foto memakai angka tinggi dan beban dari pabriknya. Sisanya angka contoh.

## Foto

Foto diambil dari Wikimedia Commons dan mewakili jenis alat, bukan unit milik Rentcorp.
Pembuat dan lisensinya ada di `web/foto.js` dan halaman `/kredit.html`.
`scissor-lift-14m.jpg` berlisensi CC BY-SA 4.0, jadi kreditnya wajib tetap tampil.

## Hak cipta

Hak Cipta © 2026 [jefbari](https://github.com/jefbari). Semua hak dilindungi.

Kode dan desain asli di repo ini boleh dilihat sebagai portofolio, tapi **nggak boleh disalin, diubah, disebarkan, atau dipakai tanpa izin tertulis**.
Foto, nama, logo dan merek Rentcorp, serta library pihak ketiga nggak termasuk, dan tetap mengikuti pemilik dan lisensinya masing-masing. Teks lengkapnya ada di [LICENSE](LICENSE).

import { FOTO } from './foto.js';

const $ = (s) => document.querySelector(s);
const JENIS = { scissor: 'Scissor lift', boom: 'Boom lift', forklift: 'Forklift', 'belum-tahu': 'Belum tahu' };
const LAMA = { harian: 'Harian', mingguan: 'Mingguan', bulanan: 'Bulanan' };
const lokasi = (u) => (u.dalam_ruangan && u.luar_ruangan ? 'Dalam dan luar ruangan' : u.luar_ruangan ? 'Luar ruangan' : 'Dalam ruangan');
const labelTinggi = (u) => (u.jenis === 'forklift' ? 'Tinggi angkat' : 'Tinggi kerja');
const angka = (n) => n.toLocaleString('id-ID');
// Tombol Back mengembalikan isian tanpa memicu event input, jadi tampilan dihitung ulang di sini.
const saatTampil = (f) => addEventListener('pageshow', f);
const param = new URLSearchParams(location.search);

// Semua teks dari server dipasang lewat textContent, bukan HTML.
function el(tag, attrs = {}, ...anak) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v);
  e.append(...anak);
  return e;
}
function pakaiCadangan(img) {
  const ganti = () => {
    if (img.dataset.cadangan) {
      img.src = img.dataset.cadangan;
      delete img.dataset.cadangan;
      img.classList.add('gambar-cadangan');
    }
  };
  img.addEventListener('error', ganti);
  if (img.complete && !img.naturalWidth && img.loading !== 'lazy') ganti();
  return img;
}
const foto = (u) => pakaiCadangan(el('img', { src: FOTO[u.slug]?.file ?? `/foto/${u.jenis}.svg`, 'data-cadangan': `/foto/${u.jenis}.svg`, alt: FOTO[u.slug]?.alt ?? u.nama, width: 640, height: 480 }));
const daftarSpek = (rows) => el('dl', {}, ...rows.map(([a, b]) => el('div', {}, el('dt', {}, a), el('dd', {}, b))));

async function api(path, opsi) {
  let r;
  try { r = await fetch('/api' + path, opsi); } catch { throw new Error('Server tidak bisa dihubungi. Cek koneksi lalu coba lagi.'); }
  const isi = await r.json().catch(() => ({}));
  if (!r.ok) throw Object.assign(new Error(isi.pesan ?? 'Ada gangguan di server.'), { kolom: isi.kolom, status: r.status });
  return isi;
}

function beranda() {
  document.querySelectorAll('img[data-cadangan]').forEach(pakaiCadangan);
  const geser = $('#tinggi');
  const gambar = () => {
    // Batas 14 m mengikuti scissor lift tertinggi di katalog. Satu meter = 21 satuan gambar.
    const h = Number(geser.value), fy = 600 - (h - 2) * 21, scissor = h <= 14;
    const n = Math.max(1, Math.round((552 - fy) / 50)), d = (550 - fy) / n, ey = fy + (524 - fy) * 0.42;
    let p = '';
    for (let i = 0; i < n; i++) { const a = 560 - i * d, b = a - d; p += `M268 ${a} L372 ${b} M372 ${a} L268 ${b} `; }
    $('#g-scissor').toggleAttribute('hidden', !scissor);
    $('#g-boom').toggleAttribute('hidden', scissor);
    $('#sc-lengan').setAttribute('d', p.trim());
    $('#sc-keranjang').setAttribute('transform', `translate(320 ${fy}) scale(0.82)`);
    $('#bm-bawah').setAttribute('d', `M190 524 L130 ${ey}`);
    $('#bm-atas').setAttribute('d', `M130 ${ey} L374 ${fy + 8}`);
    $('#bm-keranjang').setAttribute('transform', `translate(400 ${fy}) scale(0.82)`);
    $('#pin').setAttribute('transform', `translate(0 ${600 - h * 21})`);
    $('#pin text').textContent = $('#angka').textContent = `${h} m`;
    $('#saran').replaceChildren(el('strong', {}, scissor ? 'Scissor lift.' : 'Boom lift.'), scissor ? ' Cukup naik tegak lurus dari lantai yang rata.' : ' Lebih tinggi dan bisa menjangkau ke samping.');
    $('#minta').href = `/penawaran.html?alat=${scissor ? 'scissor' : 'boom'}&tinggi=${h}`;
  };
  geser.addEventListener('input', gambar);
  saatTampil(gambar);
  gambar();
}

function katalog() {
  const form = $('#saring'), daftar = $('#daftar');
  for (const k of ['jenis', 'lokasi']) for (const r of form.elements[k]) if (r.value && r.value === param.get(k)) r.checked = true;
  let giliran = 0, terakhir;
  const saringan = () => new URLSearchParams([...new FormData(form)].filter(([, v]) => v)).toString();
  const muat = async () => {
    const saya = ++giliran, q = terakhir = saringan();
    history.replaceState(null, '', q ? `?${q}` : location.pathname);
    try {
      const { data } = await api(`/units?${q}`);
      if (saya !== giliran) return;
      $('#jumlah').textContent = `${data.length} unit cocok`;
      if (!data.length) {
        const b = el('button', { type: 'button', class: 'tombol garis' }, 'Tampilkan semua unit');
        b.onclick = () => { form.elements.jenis[0].checked = form.elements.lokasi[0].checked = true; muat(); };
        daftar.replaceChildren(el('div', { class: 'kosong' }, el('p', {}, 'Belum ada unit dengan kombinasi ini. Coba lokasi lain atau tampilkan semuanya.'), b));
        return;
      }
      daftar.replaceChildren(...data.map((u) => el('article', { class: 'alat' }, foto(u), el('h2', {}, u.nama),
        daftarSpek([[labelTinggi(u), `${angka(u.tinggi_m)} m`], ['Beban maksimal', `${angka(u.beban_kg)} kg`], ['Lokasi', lokasi(u)]]),
        el('a', { class: 'tombol garis', href: `/detail.html?unit=${encodeURIComponent(u.slug)}`, 'aria-label': `Lihat detail ${u.nama}` }, 'Lihat detail'))));
    } catch (e) {
      if (saya !== giliran) return;
      $('#jumlah').textContent = e.message;
      daftar.replaceChildren();
    }
  };
  form.addEventListener('change', muat);
  saatTampil(() => { if (saringan() !== terakhir) muat(); });
  muat();
}

function sumberSpek(u) {
  const p = el('p', { class: 'redup' });
  if (u.sumber_spek) p.append('Tinggi dan beban mengikuti ', el('a', { href: u.sumber_spek, rel: 'noopener' }, `spesifikasi pabrik ${u.model}`), '. ');
  else p.append('Spesifikasi contoh. ');
  p.append('Biaya bergantung pada lokasi dan lama sewa.');
  return p;
}

async function detail() {
  const kotak = $('#detail');
  try {
    const { data: u } = await api(`/units/${encodeURIComponent(param.get('unit') ?? '')}`);
    document.title = `${u.nama} | Konsep revamp Rentcorp`;
    const f = FOTO[u.slug], ket = el('figcaption', {});
    if (f) ket.append('Foto mewakili jenis alat, bukan unit Rentcorp. ', el('a', { href: f.sumber, rel: 'noopener' }, `${f.oleh}, ${f.lisensi}`), '.');
    kotak.replaceChildren(el('figure', {}, foto(u), ket), el('div', {}, el('h1', {}, u.nama), el('p', { class: 'besar' }, u.guna),
      daftarSpek([[`${labelTinggi(u)} maksimal`, `${angka(u.tinggi_m)} m`], ['Beban maksimal', `${angka(u.beban_kg)} kg`], ['Tenaga', u.tenaga], ['Lokasi kerja', lokasi(u)]]),
      el('a', { class: 'tombol', href: `/penawaran.html?alat=${u.jenis}&unit=${encodeURIComponent(u.slug)}` }, 'Minta penawaran'),
      sumberSpek(u)));
  } catch (e) {
    kotak.replaceChildren(el('p', { class: 'tebal' }, e.status === 404 ? 'Unit ini tidak ditemukan.' : e.message));
  }
}

function penawaran() {
  const form = $('#formulir'), KOLOM = ['alat', 'tinggi', 'kota', 'mulai', 'lama_sewa', 'nama', 'whatsapp'];
  const kolom = (k) => form.elements[k] instanceof RadioNodeList ? form.elements[k][0] : form.elements[k];
  const tgl = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  form.elements.mulai.min = tgl(new Date());
  for (const r of form.elements.alat) if (r.value === param.get('alat')) r.checked = true;
  if (/^\d{1,2}$/.test(param.get('tinggi') ?? '')) form.elements.tinggi.value = param.get('tinggi');

  // Unit dari halaman detail tetap diingat, tapi cuma dipakai kalau jenis alatnya cocok.
  let unit = null, unitGagal = false;
  const slug = param.get('unit');
  const unitSiap = slug ? api(`/units/${encodeURIComponent(slug)}`).then(({ data }) => { unit = data; }, () => { unitGagal = true; }) : Promise.resolve();
  const nilai = () => {
    const v = Object.fromEntries(new FormData(form));
    if (v.alat === 'forklift') v.tinggi = '';
    v.unit_slug = unit?.jenis === v.alat ? unit.slug : '';
    return v;
  };
  const ringkas = () => {
    const v = nilai();
    $('#kolom-tinggi').hidden = v.alat === 'forklift';
    const baris = [['Alat', v.unit_slug ? unit.nama : JENIS[v.alat]]];
    if (v.alat !== 'forklift') baris.push(['Tinggi kerja', v.tinggi.trim() ? `${v.tinggi.trim()} m` : 'Belum diisi']);
    baris.push(['Kota', v.kota.trim() || 'Belum diisi'], ['Mulai', v.mulai ? v.mulai.split('-').reverse().join('/') : 'Belum diisi'], ['Lama sewa', LAMA[v.lama_sewa]]);
    $('#ringkas').replaceChildren(...daftarSpek(baris).children);
  };
  const tandai = (k, pesan = '') => {
    $(`#salah-${k}`).textContent = pesan;
    if (kolom(k).type !== 'radio') kolom(k).setAttribute('aria-invalid', String(Boolean(pesan)));
  };
  unitSiap.then(() => {
    if (unitGagal) $('#pesan').textContent = 'Unit pilihanmu gagal dimuat. Muat ulang halaman, atau kirim dengan jenis alatnya saja.';
    ringkas();
  });
  form.addEventListener('input', (ev) => {
    if (KOLOM.includes(ev.target.name)) tandai(ev.target.name);
    ringkas();
  });
  const tombol = form.querySelector('[type=submit]');
  form.addEventListener('submit', async (ev) => {
    ev.preventDefault();
    if (tombol.disabled) return;
    tombol.disabled = true;
    $('#pesan').textContent = 'Mengirim permintaan';
    try {
      const sudahTahu = unitGagal;
      await unitSiap;
      // Kalau unitnya baru ketahuan gagal, beri kesempatan membaca pesannya dulu.
      if (unitGagal && !sudahTahu) return;
      const { kode } = await api('/penawaran', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(nilai()) });
      $('#kode').textContent = kode;
      $('#isian').hidden = true;
      $('#selesai').hidden = false;
      $('#selesai h1').focus();
      scrollTo(0, 0);
    } catch (e) {
      const salah = e.kolom ?? {};
      for (const k of KOLOM) tandai(k, salah[k]);
      const pertama = KOLOM.find((k) => k in salah);
      if (pertama) kolom(pertama).focus();
      $('#pesan').textContent = e.message;
    } finally { tombol.disabled = false; }
  });
  tombol.disabled = false;
  saatTampil(() => { tombol.disabled = false; ringkas(); });
  ringkas();
}

function kredit() {
  $('#kredit').append(...Object.values(FOTO).map((f) => el('li', {}, el('a', { href: f.sumber, rel: 'noopener' }, f.judul), ` oleh ${f.oleh}. Lisensi: `, f.lisensiUrl ? el('a', { href: f.lisensiUrl, rel: 'license noopener' }, f.lisensi) : f.lisensi, '.')));
}

if ($('#tinggi')) beranda();
if ($('#saring')) katalog();
if ($('#detail')) detail();
if ($('#formulir')) penawaran();
if ($('#kredit')) kredit();

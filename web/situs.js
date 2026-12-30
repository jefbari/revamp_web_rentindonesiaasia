import { FOTO } from './foto.js';

const $ = (s) => document.querySelector(s);
const JENIS = { scissor: 'Scissor lift', boom: 'Boom lift', forklift: 'Forklift', 'belum-tahu': 'Belum tahu' };
const LAMA = { harian: 'Harian', mingguan: 'Mingguan', bulanan: 'Bulanan' };
const LOKASI = { dalam: 'Dalam ruangan', luar: 'Luar ruangan' };
const angka = (n) => n.toLocaleString('id-ID');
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
    const h = Number(geser.value), fy = 600 - (h - 2) * 26, scissor = h <= 14;
    const n = Math.max(1, Math.round((552 - fy) / 50)), d = (550 - fy) / n, ey = fy + (524 - fy) * 0.42;
    let p = '';
    for (let i = 0; i < n; i++) { const a = 560 - i * d, b = a - d; p += `M268 ${a} L372 ${b} M372 ${a} L268 ${b} `; }
    $('#g-scissor').toggleAttribute('hidden', !scissor);
    $('#g-boom').toggleAttribute('hidden', scissor);
    $('#sc-lengan').setAttribute('d', p.trim());
    $('#sc-keranjang').setAttribute('transform', `translate(320 ${fy})`);
    $('#bm-bawah').setAttribute('d', `M190 524 L130 ${ey}`);
    $('#bm-atas').setAttribute('d', `M130 ${ey} L374 ${fy + 8}`);
    $('#bm-keranjang').setAttribute('transform', `translate(400 ${fy})`);
    $('#pin').setAttribute('transform', `translate(0 ${600 - h * 26})`);
    $('#pin text').textContent = $('#angka').textContent = `${h} m`;
    $('#saran').replaceChildren(el('strong', {}, scissor ? 'Scissor lift.' : 'Boom lift.'), scissor ? ' Cukup naik tegak lurus dari lantai yang rata.' : ' Lebih tinggi dan bisa menjangkau ke samping.');
    $('#minta').href = `/penawaran.html?alat=${scissor ? 'scissor' : 'boom'}`;
  };
  geser.addEventListener('input', gambar);
  gambar();
}

function katalog() {
  const form = $('#saring'), daftar = $('#daftar');
  for (const k of ['jenis', 'lokasi']) for (const r of form.elements[k]) if (r.value && r.value === param.get(k)) r.checked = true;
  let giliran = 0;
  const muat = async () => {
    const saya = ++giliran, q = new URLSearchParams([...new FormData(form)].filter(([, v]) => v));
    history.replaceState(null, '', q.size ? `?${q}` : location.pathname);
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
        daftarSpek([['Tinggi', `${u.tinggi_m} m`], ['Beban maksimal', `${angka(u.beban_kg)} kg`], ['Lokasi', LOKASI[u.lokasi]]]),
        el('a', { class: 'tombol garis', href: `/detail.html?unit=${encodeURIComponent(u.slug)}`, 'aria-label': `Lihat detail ${u.nama}` }, 'Lihat detail'))));
    } catch (e) {
      if (saya !== giliran) return;
      $('#jumlah').textContent = e.message;
      daftar.replaceChildren();
    }
  };
  form.addEventListener('change', muat);
  muat();
}

async function detail() {
  const kotak = $('#detail');
  try {
    const { data: u } = await api(`/units/${encodeURIComponent(param.get('unit') ?? '')}`);
    document.title = `${u.nama} | Konsep revamp Rentcorp`;
    const f = FOTO[u.slug], ket = el('figcaption', {});
    if (f) ket.append('Foto mewakili jenis alat, bukan unit Rentcorp. ', el('a', { href: f.sumber, rel: 'noopener' }, `${f.oleh}, ${f.lisensi}`), '.');
    kotak.replaceChildren(el('figure', {}, foto(u), ket), el('div', {}, el('h1', {}, u.nama), el('p', { class: 'besar' }, u.guna),
      daftarSpek([['Tinggi maksimal', `${u.tinggi_m} m`], ['Beban maksimal', `${angka(u.beban_kg)} kg`], ['Tenaga', u.tenaga], ['Lokasi kerja', LOKASI[u.lokasi]]]),
      el('a', { class: 'tombol', href: `/penawaran.html?alat=${u.jenis}&unit=${encodeURIComponent(u.slug)}` }, 'Minta penawaran'),
      el('p', { class: 'redup' }, 'Spesifikasi contoh. Biaya bergantung pada lokasi dan lama sewa.')));
  } catch (e) {
    kotak.replaceChildren(el('p', { class: 'tebal' }, e.status === 404 ? 'Unit ini tidak ditemukan.' : e.message));
  }
}

function penawaran() {
  const form = $('#formulir'), KOLOM = ['alat', 'kota', 'mulai', 'lama_sewa', 'nama', 'whatsapp'];
  const tgl = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  form.elements.mulai.min = tgl(new Date());
  for (const r of form.elements.alat) if (r.value === param.get('alat')) r.checked = true;
  let unit = null;
  const nilai = () => Object.fromEntries(new FormData(form));
  const ringkas = () => {
    const v = nilai();
    if (unit && unit.jenis !== v.alat) unit = null;
    const mulai = v.mulai ? v.mulai.split('-').reverse().join('/') : '';
    $('#ringkas').replaceChildren(...daftarSpek([['Alat', unit?.nama ?? JENIS[v.alat]], ['Kota', v.kota.trim() || 'Belum diisi'], ['Mulai', mulai || 'Belum diisi'], ['Lama sewa', LAMA[v.lama_sewa]]]).children);
  };
  const tandai = (kolom = {}) => {
    for (const k of KOLOM) {
      $(`#salah-${k}`).textContent = kolom[k] ?? '';
      const i = document.getElementById(k);
      if (i) i.setAttribute('aria-invalid', String(k in kolom));
    }
    const p = KOLOM.find((k) => k in kolom);
    if (p) (document.getElementById(p) ?? form.elements[p][0]).focus();
  };
  if (param.get('unit')) api(`/units/${encodeURIComponent(param.get('unit'))}`).then(({ data }) => { unit = data; ringkas(); }).catch(() => {});
  form.addEventListener('input', ringkas);
  form.addEventListener('submit', async (ev) => {
    ev.preventDefault();
    const b = form.querySelector('[type=submit]');
    b.disabled = true;
    $('#pesan').textContent = 'Mengirim permintaan';
    try {
      const { kode } = await api('/penawaran', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ...nilai(), unit_slug: unit?.slug ?? '' }) });
      $('#kode').textContent = kode;
      $('#isian').hidden = true;
      $('#selesai').hidden = false;
      $('#selesai h1').focus();
      scrollTo(0, 0);
    } catch (e) {
      tandai(e.kolom);
      $('#pesan').textContent = e.message;
    } finally { b.disabled = false; }
  });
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

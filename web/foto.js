// Sumber dan lisensi tiap foto. Semuanya dari Wikimedia Commons, dipotong atau diperkecil.
const CC0 = ['CC0', 'https://creativecommons.org/publicdomain/zero/1.0/deed.id'];
const PD = ['Domain publik', ''];
const BYSA = ['CC BY-SA 4.0', 'https://creativecommons.org/licenses/by-sa/4.0/deed.id'];
const f = (slug, judul, oleh, [lisensi, lisensiUrl], alt) => [slug, { file: `/foto/${slug}.jpg`, judul, oleh, lisensi, lisensiUrl, alt, sumber: 'https://commons.wikimedia.org/wiki/File:' + encodeURIComponent(judul.replaceAll(' ', '_')) }];

export const FOTO = Object.fromEntries([
  f('scissor-lift-7-8m', 'GS1930 St Clair.jpg', 'PvOberstein', CC0, 'Scissor lift biru yang terlipat di dalam gedung'),
  f('scissor-lift-14m', 'Scherenarbeitsbühne.jpg', 'ParadoxxX8', BYSA, 'Scissor lift terangkat tinggi di samping gedung'),
  f('boom-lift-25-7m', 'Genie Z-80 articulating boom lift.png', 'McKaby', CC0, 'Boom lift biru menjangkau fasad gedung'),
  f('boom-lift-20m', 'Genie boom lift - Arlington, MA - DSC03076.jpg', 'Daderot', CC0, 'Boom lift dengan lengan terentang di luar ruangan'),
  f('forklift-1-5-ton', 'Toyota forklift vehicle.jpg', 'Leon Brooks', PD, 'Forklift oranye di gudang'),
  f('forklift-5-ton', 'A forklift.jpg', 'Plenumchamber', PD, 'Forklift biru besar di area terbuka'),
]);

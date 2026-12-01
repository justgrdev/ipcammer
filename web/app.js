const $ = (s) => document.querySelector(s);

function el(tag, attrs = {}, ...children) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k === 'class') e.className = v;
    else if (k.startsWith('on')) e[k] = v;
    else e.setAttribute(k, v);
  }
  e.append(...children.filter((c) => c != null));
  return e;
}

// ---------- icons (24px stroke icons, drawn here to avoid any dependency) ----------

const ICONS = {
  qr: '<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><path d="M14 14h3v3h-3zM20 14v.01M14 20.5h.01M17.5 20.5H21V17"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  pencil: '<path d="M4 20h4L19 9l-4-4L4 16z"/><path d="M13.5 6.5l4 4"/>',
  refresh: '<path d="M20 11a8 8 0 1 0-2.34 5.66"/><path d="M20 4v7h-7"/>',
  chevL: '<path d="M15 6l-6 6 6 6"/>',
  chevR: '<path d="M9 6l6 6-6 6"/>',
  play: { fill: true, d: '<path d="M8 5.5v13a1 1 0 0 0 1.5.86l10.5-6.5a1 1 0 0 0 0-1.72L9.5 4.64A1 1 0 0 0 8 5.5z"/>' },
  skipBack: '<path d="M18 6l-8 6 8 6z"/><path d="M6 6v12"/>',
  skipFwd: '<path d="M6 6l8 6-8 6z"/><path d="M18 6v12"/>',
  volume: '<path d="M4 9.5h3.5L12 6v12l-4.5-3.5H4z"/><path d="M16 9.5a3.5 3.5 0 0 1 0 5M18.5 7a7 7 0 0 1 0 10"/>',
  mute: '<path d="M4 9.5h3.5L12 6v12l-4.5-3.5H4z"/><path d="M16.5 9.5l5 5M21.5 9.5l-5 5"/>',
  maximize: '<path d="M4 9V4h5M20 9V4h-5M4 15v5h5M20 15v5h-5"/>',
  grid: '<rect x="4" y="4" width="7" height="7" rx="1.5"/><rect x="13" y="4" width="7" height="7" rx="1.5"/><rect x="4" y="13" width="7" height="7" rx="1.5"/><rect x="13" y="13" width="7" height="7" rx="1.5"/>',
  zoomIn: '<circle cx="11" cy="11" r="6.5"/><path d="M20 20l-4.2-4.2M8.5 11h5M11 8.5v5"/>',
  zoomOut: '<circle cx="11" cy="11" r="6.5"/><path d="M20 20l-4.2-4.2M8.5 11h5"/>',
  fit: '<path d="M3 12h18M7 8l-4 4 4 4M17 8l4 4-4 4"/>',
  x: '<path d="M6 6l12 12M18 6L6 18"/>',
  live: '<circle cx="12" cy="12" r="2.5"/><path d="M7.05 7.05a7 7 0 0 0 0 9.9M16.95 7.05a7 7 0 0 1 0 9.9"/>',
  clock: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/>',
  alert: '<path d="M12 3.5l9.5 16.5h-19z"/><path d="M12 10v4.5M12 17.5v.01"/>',
  trash: '<path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3"/>',
  image: '<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M3 16l5-5 4 4 3-3 6 6"/><circle cx="15.5" cy="8.5" r="1.5"/>',
};

function icon(name) {
  const def = ICONS[name];
  const fill = typeof def === 'object' && def.fill;
  const tpl = document.createElement('template');
  tpl.innerHTML = `<svg class="i${fill ? ' fill' : ''}" viewBox="0 0 24 24" aria-hidden="true">${fill ? def.d : def}</svg>`;
  return tpl.content.firstChild;
}

// layoutIcon draws an n×n grid for the layout picker.
function layoutIcon(n) {
  const k = Math.sqrt(n), g = 1.5, s = (18 - g * (k - 1)) / k;
  let r = '';
  for (let y = 0; y < k; y++) for (let x = 0; x < k; x++) r += `<rect x="${3 + x * (s + g)}" y="${3 + y * (s + g)}" width="${s}" height="${s}" rx="1"/>`;
  const tpl = document.createElement('template');
  tpl.innerHTML = `<svg class="i fill" viewBox="0 0 24 24" aria-hidden="true">${r}</svg>`;
  return tpl.content.firstChild;
}

function hydrateIcons(root = document) {
  for (const i of root.querySelectorAll('i[data-icon]')) i.replaceWith(icon(i.dataset.icon));
}

// ---------- helpers ----------

async function api(method, path, body) {
  const opt = { method, headers: {} };
  if (body instanceof FormData) opt.body = body;
  else if (body !== undefined) {
    opt.body = JSON.stringify(body);
    opt.headers['Content-Type'] = 'application/json';
  }
  const r = await fetch(path, opt);
  if (r.status === 204) return null;
  const data = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(data.error || `HTTP ${r.status}`);
  return data;
}

const pad = (n) => String(n).padStart(2, '0');
const hms = (s) => `${pad(Math.floor(s / 3600))}:${pad(Math.floor(s / 60) % 60)}:${pad(Math.floor(s) % 60)}`;
const hm = (s) => `${pad(Math.floor(s / 3600))}:${pad(Math.floor(s / 60) % 60)}`;
const isoDay = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
const today = () => isoDay(new Date());
const shiftDay = (iso, n) => { const d = new Date(iso + 'T12:00:00'); d.setDate(d.getDate() + n); return isoDay(d); };
const codecName = (c) => ({ H265: 'H.265', H264: 'H.264' })[c] || '';
const DAY = 86400;

const state = {
  cams: [],
  cur: null,
  mode: 'live',
  layout: Number(localStorage.layout) || 4,
  page: 0,
  focus: null, // channel shown alone, in high quality
  quality: 'main',
  renderId: 0,
  recSeq: 0,
  rec: { ch: null, date: today(), start: null, now: null, segs: [], q: 'main' },
};

// ---------- player ----------

// mountStream puts a go2rtc <video-stream> into box (replacing any previous
// one). The element picks WebRTC or MSE by itself and reconnects on drops.
function mountStream(box, stream, controls) {
  box.querySelector('video-stream')?.remove();
  box.querySelector('.msg')?.remove();
  const v = document.createElement('video-stream');
  v.src = new URL('/go2rtc/api/ws?src=' + encodeURIComponent(stream), location.href);
  box.prepend(v);
  if (v.video) {
    v.video.controls = controls;
    v.video.muted = true;
  }
  return v;
}

// setMsg shows a message over a tile: a spinner while loading, an error with
// an optional retry button, or nothing.
function setMsg(box, text, kind, retry) {
  box.querySelector('.msg')?.remove();
  if (!text) return;
  const m = el('div', { class: kind === 'bad' ? 'msg bad' : 'msg' });
  if (kind === 'load') m.append(el('div', { class: 'spin' }));
  m.append(el('span', {}, text));
  if (retry) m.append(el('button', { class: 'retry small', onclick: retry }, icon('refresh'), 'Reintentar'));
  box.append(m);
}

const LIVE_HINT = 'Sin imagen. Puede que el canal no tenga cámara, o que el navegador no reproduzca este códec (prueba la calidad Baja).';
const recHint = () => 'No llegó imagen. Puede que no haya grabación de este canal a esa hora o que el equipo no la entregue'
  + ($('#recQ').hidden ? '; prueba otra hora.' : '; prueba otra hora o la otra calidad.');

// watchStart waits for a picture. If none arrives it stops connecting (so no
// spinner is left) and offers a retry.
function watchStart(box, v, hint, retry) {
  setMsg(box, 'Conectando…', 'load');
  const video = v.video;
  if (!video) return;
  video.addEventListener('playing', () => setMsg(box, ''), { once: true });
  setTimeout(() => {
    // v may have been replaced (new playback, other channel) in the meantime.
    if (v.isConnected && video.readyState < 2) {
      v.remove();
      setMsg(box, hint, 'bad', retry);
    }
  }, 15000);
}

// ---------- camera list ----------

function health(c) {
  const k = c.caps;
  if (k.checking) return 'checking';
  if (k.error || (!k.live && !k.play)) return 'bad';
  if (!k.live || !k.play) return 'warn';
  return 'ok';
}

function renderList() {
  const ul = $('#camList');
  ul.replaceChildren();
  for (const c of state.cams) {
    const h = health(c);
    const sub = h === 'checking' ? `Comprobando… · ${c.host}`
      : h === 'bad' && c.caps.error ? c.caps.error
        : `${c.channels.length} ${c.channels.length === 1 ? 'canal' : 'canales'} · ${c.host}`;
    const edit = el('button', { class: 'icon-btn edit', title: 'Editar', onclick: (e) => { e.stopPropagation(); openCamDialog(c); } }, icon('pencil'));
    const li = el('li', { class: c.id === state.cur?.id ? 'cam on' : 'cam', title: c.host },
      el('span', { class: `dot ${h}` }),
      el('div', { class: 'name' }, c.name),
      el('div', { class: h === 'bad' ? 'sub bad' : 'sub' }, sub),
      edit);
    li.onclick = () => select(c.id);
    ul.append(li);
  }
  $('#empty').hidden = !!state.cur;
  $('#view').hidden = !state.cur;
}

async function loadCams() {
  state.cams = await api('GET', '/api/cameras');
  if (state.cur) state.cur = state.cams.find((c) => c.id === state.cur.id) || null;
  renderList();
}

function select(id) {
  state.cur = state.cams.find((c) => c.id === id);
  localStorage.cam = id;
  state.page = 0;
  state.focus = null;
  state.rec.ch = state.cur?.channels[0] ?? null;
  renderList();
  renderView();
}

// ensureChecked waits for the device check (added devices are saved at once
// and checked in the background) and refreshes the list and view when done.
const pendingChecks = new Map();
function ensureChecked(id) {
  if (pendingChecks.has(id)) return pendingChecks.get(id);
  const p = api('POST', `/api/cameras/${id}/probe`)
    .then((c) => {
      replaceCam(c);
      renderList();
      if (state.cur?.id === id) { state.cur = c; renderView(); }
    })
    .catch(() => {})
    .finally(() => pendingChecks.delete(id));
  pendingChecks.set(id, p);
  return p;
}

function replaceCam(c) {
  const i = state.cams.findIndex((x) => x.id === c.id);
  if (i >= 0) state.cams[i] = c; else state.cams.push(c);
  state.cams.sort((a, b) => a.name.localeCompare(b.name));
}

// ---------- view ----------

// chip says how a feature is reached (RTSP or the Hikvision SDK) or why not.
function capChip(label, via, why) {
  const c = el('span', { class: 'chip', title: via ? `${label} por ${via === 'sdk' ? 'el SDK de Hikvision (puerto del QR)' : 'RTSP'}` : (why || 'No disponible') },
    el('span', { class: `dot ${via ? 'ok' : 'bad'}` }));
  if (via) c.append(label + ' · ', el('b', {}, via.toUpperCase()));
  else c.append(`Sin ${label.toLowerCase()}`);
  return c;
}

function renderHead(c) {
  $('#camTitle').textContent = c.name;
  document.title = `${c.name} · IPCammer`;
  const meta = $('#camMeta');
  meta.replaceChildren(el('span', {}, c.host));
  if (c.caps.model) meta.append(el('span', {}, '·'), el('span', { title: 'Modelo o número de serie' }, c.caps.model));
  if (!c.caps.checking) meta.append(capChip('Directo', c.caps.live, c.caps.liveError), capChip('Grabaciones', c.caps.play, c.caps.playError));
  const codec = [...new Set([codecName(c.caps.codecMain), codecName(c.caps.codecSub)].filter(Boolean))].join(' / ');
  if (codec) meta.append(el('span', { class: 'chip', title: 'Códec de vídeo' }, codec));

  const msg = problems(c);
  $('#banner').hidden = !msg;
  $('#bannerText').textContent = msg;
}

// What the banner says: a blocking error, or what is missing (many sites
// expose only live or only recordings).
function problems(c) {
  const k = c.caps;
  if (k.error) return k.error;
  const out = [];
  if (!k.live && k.liveError) out.push(`Directo no disponible: ${k.liveError}`);
  if (!k.play && k.playError) out.push(`Grabaciones no disponibles: ${k.playError}`);
  return out.join(' ');
}

function renderView() {
  const c = state.cur;
  stopPlayers();
  if (!c) {
    document.title = 'IPCammer';
    return;
  }
  renderHead(c);
  $('#checkingPane').hidden = !c.caps.checking;
  if (c.caps.checking) {
    $('#banner').hidden = true;
    $('#live').hidden = $('#rec').hidden = true;
    for (const b of $('#modeSeg').children) b.disabled = true;
    ensureChecked(c.id);
    return;
  }

  // Only offer what the device can do; fall back to the other tab.
  const can = { live: !!c.caps.live, rec: !!c.caps.play };
  if (!can[state.mode] && can[state.mode === 'live' ? 'rec' : 'live']) state.mode = state.mode === 'live' ? 'rec' : 'live';
  for (const b of $('#modeSeg').children) {
    const m = b.dataset.mode;
    b.classList.toggle('on', m === state.mode && can[m]);
    b.disabled = !can[m];
    b.title = can[m] ? '' : (m === 'live' ? c.caps.liveError : c.caps.playError) || 'No disponible en este equipo';
  }
  const none = !can.live && !can.rec;
  $('#live').hidden = none || state.mode !== 'live';
  $('#rec').hidden = none || state.mode !== 'rec';
  if (none) return;
  if (state.mode === 'live') renderLive(); else renderRec();
}

function stopPlayers() {
  state.renderId++;
  clearInterval(state.clockTimer);
  $('#grid').replaceChildren();
  $('#player').replaceChildren();
}

// ---------- live ----------

const SIZES = [1, 4, 9, 16];

// A size is offered only if it shows more than the previous one would: with
// 4 channels there is no point in 9 or 16.
function allowedSizes(n) {
  return SIZES.filter((s, i) => i === 0 || n > SIZES[i - 1]);
}

function layoutFor(c) {
  const ok = allowedSizes(c.channels.length);
  return ok.includes(state.layout) ? state.layout : ok[ok.length - 1];
}

function pageChannels() {
  const chs = state.cur.channels;
  const size = layoutFor(state.cur);
  const pages = Math.max(1, Math.ceil(chs.length / size));
  state.page = Math.min(state.page, pages - 1);
  return { list: chs.slice(state.page * size, (state.page + 1) * size), pages };
}

// tileTools: audio (only one tile sounds at a time) and open in large view.
function tileTools(tile, ch, focus) {
  const audio = el('button', { title: 'Activar el sonido de este canal' }, icon('mute'));
  audio.onclick = (e) => {
    e.stopPropagation();
    const v = tile.querySelector('video-stream')?.video;
    if (!v) return;
    const turnOn = v.muted;
    for (const t of document.querySelectorAll('#grid .tile')) {
      const tv = t.querySelector('video-stream')?.video;
      if (tv) tv.muted = true;
      const b = t.querySelector('.tools .audio');
      if (b) { b.replaceChildren(icon('mute')); b.classList.remove('on'); b.title = 'Activar el sonido de este canal'; }
      t.querySelector('.tools')?.classList.remove('keep');
    }
    if (turnOn) {
      v.muted = false;
      audio.replaceChildren(icon('volume'));
      audio.classList.add('on');
      audio.title = 'Silenciar';
      tile.querySelector('.tools').classList.add('keep');
    }
  };
  audio.classList.add('audio');
  const tools = el('div', { class: 'tools' }, audio);
  if (!focus) tools.append(el('button', { title: 'Ver en grande', onclick: (e) => { e.stopPropagation(); openFocus(ch); } }, icon('maximize')));
  tools.ondblclick = (e) => e.stopPropagation();
  return tools;
}

function openFocus(ch) {
  state.focus = ch;
  state.quality = 'main';
  renderView();
}

function renderLayoutSeg(allowed, layout) {
  const seg = $('#layoutSeg');
  seg.replaceChildren(...allowed.map((n) => {
    const b = el('button', { title: n === 1 ? '1 canal' : `${n} canales`, class: n === layout ? 'on' : '' }, layoutIcon(n));
    b.onclick = () => { state.layout = n; localStorage.layout = n; state.page = 0; renderView(); };
    return b;
  }));
}

function renderLive() {
  const c = state.cur;
  const grid = $('#grid');
  const id = state.renderId;
  grid.replaceChildren();

  const focus = state.focus;
  const { list, pages } = pageChannels();
  const chs = focus ? [focus] : list;
  const layout = layoutFor(c);
  const allowed = allowedSizes(c.channels.length);
  grid.style.setProperty('--cols', focus ? 1 : Math.ceil(Math.sqrt(layout)));

  renderLayoutSeg(allowed, layout);
  $('#layoutSeg').hidden = !!focus || allowed.length < 2;
  $('#pager').hidden = !!focus || pages < 2;
  $('#focusBar').hidden = !focus;
  $('#liveHint').hidden = !!focus || !c.channels.length;
  for (const b of $('#qualitySeg').children) b.classList.toggle('on', b.dataset.q === state.quality);
  if (list.length) $('#pageInfo').textContent = `Canales ${list[0]}–${list[list.length - 1]} de ${c.channels.length}`;
  $('#prev').disabled = state.page === 0;
  $('#next').disabled = state.page >= pages - 1;

  if (!c.channels.length) {
    const t = el('div', { class: 'tile' });
    setMsg(t, 'Sin canales. Edita el equipo o vuelve a comprobarlo.');
    grid.append(t);
    return;
  }
  // Grid uses sub streams (little bandwidth); a single channel uses the chosen quality.
  const q = focus ? state.quality : 'sub';
  for (const ch of chs) {
    const tile = el('div', { class: 'tile' }, el('div', { class: 'label' }, el('span', { class: 'live' }), `Canal ${ch}`));
    tile.append(tileTools(tile, ch, !!focus));
    tile.ondblclick = () => (state.focus ? (state.focus = null, renderView()) : openFocus(ch));
    grid.append(tile);
    setMsg(tile, 'Conectando…', 'load');
    api('GET', `/api/cameras/${c.id}/live?ch=${ch}&q=${q}`)
      .then(({ stream }) => {
        if (id !== state.renderId) return;
        const v = mountStream(tile, stream, !!focus);
        watchStart(tile, v, LIVE_HINT, () => renderView());
      })
      .catch((e) => id === state.renderId && setMsg(tile, e.message, 'bad', () => renderView()));
  }
}

// ---------- recordings ----------

function dayLabel(iso) {
  const d = new Date(iso + 'T12:00:00');
  const txt = d.toLocaleDateString('es', { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric' });
  if (iso === today()) return `Hoy · ${txt}`;
  if (iso === shiftDay(today(), -1)) return `Ayer · ${txt}`;
  return txt;
}

function renderRec() {
  const c = state.cur;
  const r = state.rec;
  if (!c.channels.includes(r.ch)) r.ch = c.channels[0] ?? null;
  const sel = $('#recCh');
  sel.replaceChildren(...c.channels.map((ch) => el('option', { value: ch }, `Canal ${ch}`)));
  sel.value = r.ch;
  $('#recDate').value = r.date;
  $('#recDate').max = today();
  $('#dayLabel').textContent = dayLabel(r.date);
  $('#dayNext').disabled = r.date >= today();
  $('#dayToday').hidden = r.date === today();
  r.start = r.now = null;
  $('#recClock').replaceChildren('--:--:--');
  // Quality only makes sense over RTSP; the SDK has a single recorded stream.
  $('#recQ').hidden = c.caps.play !== 'rtsp' || !c.caps.playSub;
  if ($('#recQ').hidden) r.q = 'main';
  $('#recQ').value = r.q;
  setMsg($('#player'), c.caps.search ? 'Haz clic en la barra para reproducir desde ese momento' : 'Haz clic en la barra o elige una hora');
  updateTransport();
  tl.fit();
  loadSegments();
}

async function loadSegments() {
  const c = state.cur;
  const r = state.rec;
  r.segs = [];
  tl.draw();
  const note = $('#recNote');
  const seq = ++state.recSeq; // not renderId: starting playback must not discard this answer
  if (!c.caps.search) {
    note.textContent = c.caps.playNote
      || 'Este equipo no permite ver qué horas hay grabadas: la barra no muestra marcas, pero puedes reproducir cualquier hora.';
    return;
  }
  note.textContent = 'Buscando grabaciones…';
  try {
    const { segments } = await api('GET', `/api/cameras/${c.id}/recordings?ch=${r.ch}&date=${r.date}`);
    if (seq !== state.recSeq) return;
    r.segs = segments || [];
    note.textContent = r.segs.length ? '' : 'La búsqueda no encontró grabaciones este día. Puedes probar a reproducir una hora igualmente.';
  } catch (e) {
    if (seq === state.recSeq) note.textContent = 'No se pudo buscar en qué horas hay grabaciones: ' + e.message;
  }
  tl.draw();
  updateTransport();
}

async function playAt(sec) {
  const c = state.cur;
  const r = state.rec;
  sec = Math.max(0, Math.min(DAY - 1, Math.floor(sec)));
  // A moment with nothing recorded jumps to the next recorded span.
  const next = r.segs.find((s) => s.end > sec);
  if (next && sec < next.start) sec = next.start;
  r.start = r.now = sec;
  $('#recTime').value = hms(sec);
  updateClockText(sec);
  tl.reveal(sec);
  stopPlayersOnly();
  const box = $('#player');
  const id = state.renderId;
  setMsg(box, 'Conectando…', 'load');
  updateTransport();
  try {
    const q = c.caps.play === 'rtsp' ? `&q=${r.q}` : '';
    const { stream } = await api('POST', `/api/cameras/${c.id}/playback?ch=${r.ch}&start=${r.date}T${hms(sec)}${q}`);
    if (id !== state.renderId) return;
    const v = mountStream(box, stream, true);
    watchStart(box, v, recHint(), () => playAt(state.rec.start));
    // A picture is the proof: drop any "no recordings found" note left by the search.
    v.video?.addEventListener('playing', () => { $('#recNote').textContent = ''; }, { once: true });
    const fc = frameClock(v.video);
    state.clockTimer = setInterval(() => updateClock(v.video, fc, box), 250);
  } catch (e) {
    setMsg(box, e.message, 'bad', () => playAt(sec));
  }
}

function stopPlayersOnly() {
  state.renderId++;
  clearInterval(state.clockTimer);
  $('#player').querySelector('video-stream')?.remove();
}

// realTime converts "seconds played since `start`" to the time of day shown.
// Gaps between recordings are skipped, so walk the recorded spans.
function realTime(segs, start, played) {
  for (const s of segs) {
    if (s.end <= start) continue;
    const from = Math.max(start, s.start);
    if (played < s.end - from) return from + played;
    played -= s.end - from;
  }
  return start + played;
}

function updateClockText(t) {
  $('#recClock').replaceChildren(hms(t));
}

// frameClock follows the frames actually shown: `played` is the seconds of
// recording from the first frame to the latest one. video.currentTime can't
// be used for this: over WebRTC it runs with the wall clock even while the
// picture is frozen waiting for data.
function frameClock(video) {
  if (!video?.requestVideoFrameCallback) return null; // then currentTime it is
  const fc = { played: null, samples: [] };
  let prevT, prevNow;
  const onFrame = (now, m) => {
    if (!video.isConnected) return;
    // WebRTC frames carry their 90 kHz RTP time; MSE ones their media time.
    const t = m.rtpTimestamp ?? Math.round(m.mediaTime * 90000);
    if (prevT == null) fc.played = 0;
    else {
      const d = ((t - prevT) >>> 0) / 90000; // >>> 0: RTP time wraps at 2^32
      // Frames are shown at most at real speed, so a step larger than the
      // time that passed is a timestamp jump (a reconnection, a new clip):
      // count it as nothing rather than as hours played.
      if (d <= (now - prevNow) / 1000 + 1) fc.played += d;
    }
    prevT = t;
    prevNow = now;
    video.requestVideoFrameCallback(onFrame);
  };
  video.requestVideoFrameCallback(onFrame);
  return fc;
}

// arrivalSpeed is how many seconds of recording were shown per second over
// the last few seconds, or null while there isn't enough to tell.
function arrivalSpeed(fc, video) {
  const now = performance.now();
  if (fc.played == null || video.paused) {
    fc.samples = [];
    return null;
  }
  fc.samples.push([now, fc.played]);
  while (now - fc.samples[0][0] > 8000) fc.samples.shift();
  const [t0, p0] = fc.samples[0];
  if (now - t0 < 6000) return null;
  return (fc.played - p0) / ((now - t0) / 1000);
}

// showSlow tells why the picture keeps stopping when the recording arrives
// slower than it plays: no amount of buffering fixes that, only less data.
function showSlow(box, speed) {
  let n = box.querySelector('.slow');
  if (speed == null || speed > 0.85) {
    n?.remove();
    return;
  }
  if (speed > 0.6 && !n) return;
  if (!n) box.append(n = el('div', { class: 'slow' }));
  const pct = Math.max(1, Math.round(speed * 100));
  n.textContent = `Conexión lenta: la grabación llega al ${pct} % de su velocidad, así que se verá a saltos. `
    + 'El grabador la guarda con más calidad de la que su conexión a internet puede enviar.';
}

function updateClock(video, fc, box) {
  const r = state.rec;
  if (!video || r.start == null) return;
  const played = fc ? fc.played ?? 0 : video.currentTime || 0;
  r.now = realTime(r.segs, r.start, played);
  updateClockText(r.now);
  tl.follow(r.now);
  tl.draw();
  if (fc) showSlow(box, arrivalSpeed(fc, video));
}

function updateTransport() {
  const r = state.rec;
  const cur = r.now ?? r.start;
  const has = r.segs.length > 0;
  $('#segPrev').disabled = !has || cur == null || !r.segs.some((s) => s.start < cur - 3);
  $('#segNext').disabled = !has || !r.segs.some((s) => s.start > (cur ?? -1) + 1);
  $('#back30').disabled = cur == null;
  $('#fwd30').disabled = cur == null;
}

function gotoSegment(dir) {
  const r = state.rec;
  const cur = r.now ?? r.start ?? -1;
  if (dir < 0) {
    // Previous: the start of the span we are in if we are well into it, else the one before.
    const before = r.segs.filter((s) => s.start < cur - 3);
    if (before.length) playAt(before[before.length - 1].start);
  } else {
    const after = r.segs.find((s) => s.start > cur + 1);
    if (after) playAt(after.start);
  }
}

function changeDay(iso) {
  if (!iso || iso > today()) return;
  state.rec.date = iso;
  stopPlayersOnly();
  renderRec();
}

// ---------- timeline ----------
// A canvas showing one day: recorded spans, hour ticks and the playhead.
// The wheel zooms around the pointer, dragging pans, a click plays.

const tl = {
  a: 0, // visible window, seconds of the day
  b: DAY,
  hover: null, // seconds under the pointer
  drag: null,
  touched: 0, // last user pan/zoom, to pause auto-follow
  colors: null,

  canvas: () => $('#tl'),
  span() { return this.b - this.a; },
  xToSec(x) { return this.a + (x / this.canvas().clientWidth) * this.span(); },
  secToX(s) { return ((s - this.a) / this.span()) * this.canvas().clientWidth; },

  setView(a, span) {
    span = Math.max(300, Math.min(DAY, span));
    a = Math.max(0, Math.min(DAY - span, a));
    this.a = a;
    this.b = a + span;
    this.draw();
  },
  fit() { this.setView(0, DAY); },
  zoom(factor, pivot) {
    const span = this.span();
    const ns = Math.max(300, Math.min(DAY, span * factor));
    pivot ??= state.rec.now != null && state.rec.now >= this.a && state.rec.now <= this.b ? state.rec.now : (this.a + this.b) / 2;
    this.setView(pivot - (pivot - this.a) * (ns / span), ns);
  },
  // reveal makes sure s is visible.
  reveal(s) {
    if (s < this.a || s > this.b) this.setView(s - this.span() * 0.1, this.span());
  },
  // follow keeps the playhead in view while playing, unless the user just moved the view.
  follow(s) {
    if (Date.now() - this.touched < 6000 || this.drag) return;
    if (s > this.b - this.span() * 0.03 || s < this.a) this.setView(s - this.span() * 0.1, this.span());
  },

  draw() {
    const cv = this.canvas();
    if (!cv || !cv.clientWidth) return;
    const dpr = window.devicePixelRatio || 1;
    const w = cv.clientWidth, h = cv.clientHeight;
    if (cv.width !== Math.round(w * dpr) || cv.height !== Math.round(h * dpr)) {
      cv.width = Math.round(w * dpr);
      cv.height = Math.round(h * dpr);
    }
    const css = getComputedStyle(document.documentElement);
    const col = (n) => css.getPropertyValue(n).trim();
    const ctx = cv.getContext('2d');
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);

    const trackY = 8, trackH = 26;
    ctx.fillStyle = col('--panel-2');
    roundRect(ctx, 0, trackY, w, trackH, 6);
    ctx.fill();

    // recorded spans
    ctx.save();
    roundRect(ctx, 0, trackY, w, trackH, 6);
    ctx.clip();
    ctx.fillStyle = col('--accent');
    ctx.globalAlpha = 0.85;
    for (const s of state.rec.segs) {
      if (s.end < this.a || s.start > this.b) continue;
      const x0 = this.secToX(s.start), x1 = this.secToX(s.end);
      ctx.fillRect(x0, trackY, Math.max(1.5, x1 - x0), trackH);
    }
    ctx.restore();

    // ticks
    const span = this.span();
    const steps = [60, 120, 300, 600, 900, 1800, 3600, 7200, 10800, 21600];
    const maxLabels = Math.max(2, Math.floor(w / 64));
    const step = steps.find((st) => span / st <= maxLabels) || 21600;
    const minor = { 60: 15, 120: 30, 300: 60, 600: 120, 900: 300, 1800: 600, 3600: 900, 7200: 1800, 10800: 3600, 21600: 3600 }[step];
    ctx.fillStyle = col('--line-2');
    for (let t = Math.ceil(this.a / minor) * minor; t <= this.b; t += minor) {
      ctx.fillRect(Math.round(this.secToX(t)), trackY + trackH + 2, 1, t % step === 0 ? 7 : 4);
    }
    ctx.fillStyle = col('--muted');
    ctx.font = '11.5px "Segoe UI Variable Text", "Segoe UI", sans-serif';
    ctx.textBaseline = 'top';
    for (let t = Math.ceil(this.a / step) * step; t <= this.b; t += step) {
      const x = this.secToX(t);
      const label = t === DAY ? '24:00' : (step < 60 ? hms(t) : hm(t));
      const tw = ctx.measureText(label).width;
      ctx.fillText(label, Math.max(0, Math.min(w - tw, x - tw / 2)), trackY + trackH + 11);
    }

    // hover line
    if (this.hover != null && !this.drag) {
      const x = Math.round(this.secToX(this.hover)) + 0.5;
      ctx.strokeStyle = 'rgba(255,255,255,.35)';
      ctx.lineWidth = 1;
      ctx.beginPath(); ctx.moveTo(x, trackY - 4); ctx.lineTo(x, trackY + trackH + 4); ctx.stroke();
    }

    // playhead
    const now = state.rec.now;
    if (now != null && now >= this.a && now <= this.b) {
      const x = Math.round(this.secToX(now));
      ctx.fillStyle = '#fff';
      ctx.fillRect(x - 1, trackY - 5, 2, trackH + 10);
      ctx.beginPath(); ctx.moveTo(x - 5, trackY - 6); ctx.lineTo(x + 5, trackY - 6); ctx.lineTo(x, trackY - 1); ctx.closePath(); ctx.fill();
    }

    $('#zoomInfo').textContent = span >= DAY ? 'Día completo' : `${hm(this.a)} – ${this.b >= DAY ? '24:00' : hm(this.b)}`;
    $('#zoomIn').disabled = span <= 300;
    $('#zoomOut').disabled = $('#zoomFit').disabled = span >= DAY;
  },

  showHover(x) {
    const box = $('#tlHover');
    if (this.hover == null || this.drag) { box.hidden = true; return; }
    const s = this.hover;
    const recorded = state.rec.segs.some((g) => s >= g.start && s < g.end);
    box.replaceChildren(hms(s));
    if (state.cur?.caps.search) box.append(' · ', el('span', { class: recorded ? 'rec' : '' }, recorded ? 'grabado' : 'sin grabación'));
    box.hidden = false;
    box.style.left = `${Math.max(40, Math.min(this.canvas().clientWidth - 40, x))}px`;
  },

  wire() {
    const wrap = $('#timeline');
    const xOf = (e) => e.clientX - wrap.getBoundingClientRect().left;
    wrap.addEventListener('wheel', (e) => {
      e.preventDefault();
      this.touched = Date.now();
      if (Math.abs(e.deltaX) > Math.abs(e.deltaY) || e.shiftKey) { // horizontal scroll pans
        const d = (e.shiftKey ? e.deltaY : e.deltaX) / wrap.clientWidth * this.span();
        this.setView(this.a + d, this.span());
      } else {
        this.zoom(e.deltaY > 0 ? 1.3 : 1 / 1.3, this.xToSec(xOf(e)));
      }
      this.hover = this.xToSec(xOf(e));
      this.showHover(xOf(e));
    }, { passive: false });
    wrap.addEventListener('pointerdown', (e) => {
      if (e.button !== 0) return;
      wrap.setPointerCapture(e.pointerId);
      this.drag = { x: xOf(e), a: this.a, moved: false };
    });
    wrap.addEventListener('pointermove', (e) => {
      const x = xOf(e);
      if (this.drag) {
        const dx = x - this.drag.x;
        if (Math.abs(dx) > 4) this.drag.moved = true;
        if (this.drag.moved) {
          wrap.classList.add('dragging');
          this.touched = Date.now();
          this.setView(this.drag.a - (dx / wrap.clientWidth) * this.span(), this.span());
        }
      }
      this.hover = this.xToSec(Math.max(0, Math.min(wrap.clientWidth, x)));
      this.draw();
      this.showHover(x);
    });
    wrap.addEventListener('pointerup', (e) => {
      const d = this.drag;
      this.drag = null;
      wrap.classList.remove('dragging');
      if (d && !d.moved) playAt(this.xToSec(xOf(e)));
    });
    wrap.addEventListener('pointerleave', () => { if (!this.drag) { this.hover = null; this.draw(); this.showHover(0); } });
    new ResizeObserver(() => this.draw()).observe(wrap);
  },
};

function roundRect(ctx, x, y, w, h, r) {
  ctx.beginPath();
  ctx.roundRect(x, y, w, h, r);
}

// ---------- camera dialog ----------

let editing = null;

function openCamDialog(c) {
  editing = c || null;
  const f = $('#camForm');
  f.reset();
  $('#camFormTitle').textContent = c ? `Editar ${c.name}` : 'Añadir grabador';
  $('#camFormErr').textContent = '';
  $('#btnDelete').hidden = !c;
  f.pass.placeholder = c ? 'sin cambios' : '';
  f.querySelector('details').open = false;
  if (c) {
    f.name.value = c.name;
    f.host.value = c.host;
    f.user.value = c.user;
    f.rtspPort.value = c.rtspPort;
    f.httpPort.value = c.httpPort;
    f.sdkPort.value = c.sdkPort || '';
    f.channels.value = c.channelSpec === 'auto' ? '' : c.channelSpec;
  }
  $('#dlgCam').showModal();
}

function formBody(f) {
  return {
    name: f.name.value, host: f.host.value, user: f.user.value, pass: f.pass.value,
    rtspPort: Number(f.rtspPort.value), httpPort: Number(f.httpPort.value), sdkPort: Number(f.sdkPort.value) || 0, channels: f.channels.value,
  };
}

async function saveCam(e) {
  e.preventDefault();
  const f = $('#camForm');
  const btn = $('#btnSave');
  btn.disabled = true;
  btn.replaceChildren('Guardando…');
  $('#camFormErr').textContent = '';
  try {
    const c = editing
      ? await api('PUT', `/api/cameras/${editing.id}`, formBody(f))
      : await api('POST', '/api/cameras', formBody(f));
    replaceCam(c);
    $('#dlgCam').close();
    select(c.id); // shows "Comprobando…" until the background check ends
  } catch (err) {
    $('#camFormErr').textContent = err.message;
  } finally {
    btn.disabled = false;
    btn.replaceChildren('Guardar');
  }
}

async function deleteCam() {
  if (!editing || !confirm(`¿Eliminar "${editing.name}" de la lista?`)) return;
  await api('DELETE', `/api/cameras/${editing.id}`);
  if (state.cur?.id === editing.id) state.cur = null;
  $('#dlgCam').close();
  stopPlayers();
  await loadCams();
  document.title = 'IPCammer';
}

async function reprobe() {
  const b = $('#btnProbe');
  b.disabled = true;
  b.replaceChildren(el('span', { class: 'spin', style: 'width:16px;height:16px' }));
  try {
    const c = await api('POST', `/api/cameras/${state.cur.id}/probe`);
    replaceCam(c);
    if (state.cur?.id === c.id) state.cur = c;
    renderList();
    renderView();
  } catch (e) {
    alert(e.message);
  } finally {
    b.disabled = false;
    b.replaceChildren(icon('refresh'));
  }
}

// ---------- QR import ----------

let qrDevices = [];

function openQR() {
  $('#qrErr').textContent = '';
  $('#qrProgress').textContent = '';
  $('#qrResult').hidden = true;
  $('#qrAdd').hidden = true;
  $('#dlgQR').showModal();
  $('#drop').focus();
}

async function decodeQR(payload) {
  $('#qrErr').textContent = '';
  $('#qrProgress').textContent = 'Leyendo…';
  try {
    const res = payload instanceof Blob
      ? await api('POST', '/api/qr', (() => { const fd = new FormData(); fd.append('image', payload, 'qr'); return fd; })())
      : await api('POST', '/api/qr', { text: payload });
    showQR(res);
  } catch (e) {
    $('#qrErr').textContent = e.message;
  } finally {
    $('#qrProgress').textContent = '';
  }
}

function showQR(res) {
  qrDevices = res.devices;
  const meta = [];
  if (res.password) meta.push(`Contraseña del QR: ${res.password}`);
  if (res.created) meta.push(`creado ${res.created}`);
  if (res.warnings?.length) meta.push(res.warnings.join('; '));
  $('#qrMeta').textContent = meta.join(' · ');
  const tbody = $('#qrRows');
  tbody.replaceChildren();
  for (const d of qrDevices) {
    const dup = state.cams.some((c) => c.host === d.host && c.user === d.user);
    const input = (key) => {
      const inp = el('input', { value: d[key] });
      inp.oninput = () => { d[key] = inp.value; };
      return inp;
    };
    const cb = el('input', { type: 'checkbox' });
    cb.checked = !dup;
    cb.onchange = () => { d.selected = cb.checked; updateQRAdd(); };
    d.selected = !dup;
    tbody.append(el('tr', {},
      el('td', {}, cb),
      el('td', {}, input('name')),
      el('td', { title: d.sdkPort ? `Puerto SDK en el QR: ${d.sdkPort}` : '' }, input('host')),
      el('td', {}, input('user')),
      el('td', {}, input('pass')),
      el('td', { class: 'dup' }, dup ? 'ya guardado' : '')));
  }
  $('#qrResult').hidden = false;
  updateQRAdd();
}

function updateQRAdd() {
  const n = qrDevices.filter((d) => d.selected).length;
  $('#qrAdd').hidden = n === 0;
  $('#qrAdd').textContent = n === 1 ? 'Añadir 1 equipo' : `Añadir ${n} equipos`;
}

async function addFromQR() {
  const list = qrDevices.filter((d) => d.selected);
  const btn = $('#qrAdd');
  btn.disabled = true;
  let last = null;
  const failed = [];
  for (const [i, d] of list.entries()) {
    $('#qrProgress').textContent = `Añadiendo ${i + 1} de ${list.length}…`;
    try {
      last = await api('POST', '/api/cameras', { name: d.name, host: d.host, user: d.user, pass: d.pass, sdkPort: d.sdkPort });
      replaceCam(last);
      renderList();
      ensureChecked(last.id);
    } catch (e) {
      failed.push(`${d.name}: ${e.message}`);
    }
  }
  btn.disabled = false;
  if (failed.length) {
    $('#qrErr').textContent = failed.join(' · ');
    $('#qrProgress').textContent = '';
    return;
  }
  $('#dlgQR').close();
  if (last) select(last.id);
}

function onPaste(e) {
  if (!$('#dlgQR').open) return;
  for (const item of e.clipboardData.items) {
    if (item.type.startsWith('image/')) {
      e.preventDefault();
      decodeQR(item.getAsFile());
      return;
    }
  }
  const text = e.clipboardData.getData('text').trim();
  if (text && e.target.tagName !== 'INPUT') {
    e.preventDefault();
    decodeQR(text);
  }
}

// ---------- wiring ----------

function wire() {
  hydrateIcons();
  $('#btnAdd').onclick = () => openCamDialog(null);
  $('#btnQR').onclick = openQR;
  document.querySelector('[data-action=qr]').onclick = openQR;
  document.querySelector('[data-action=add]').onclick = () => openCamDialog(null);
  $('#btnEdit').onclick = () => state.cur && openCamDialog(state.cur);
  $('#btnProbe').onclick = reprobe;
  $('#camForm').onsubmit = saveCam;
  $('#btnDelete').onclick = deleteCam;
  for (const b of document.querySelectorAll('[data-close]')) b.onclick = () => b.closest('dialog').close();
  $('#qrAdd').onclick = addFromQR;
  $('#qrFile').onchange = (e) => e.target.files[0] && decodeQR(e.target.files[0]);
  document.addEventListener('paste', onPaste);
  const drop = $('#drop');
  drop.ondragover = (e) => { e.preventDefault(); drop.classList.add('over'); };
  drop.ondragleave = () => drop.classList.remove('over');
  drop.ondrop = (e) => {
    e.preventDefault();
    drop.classList.remove('over');
    const f = e.dataTransfer.files[0];
    if (f) decodeQR(f);
  };

  $('#modeSeg').onclick = (e) => {
    const m = e.target.closest('button')?.dataset.mode;
    if (m && m !== state.mode) { state.mode = m; renderView(); }
  };
  $('#qualitySeg').onclick = (e) => {
    const q = e.target.closest('button')?.dataset.q;
    if (q && q !== state.quality) { state.quality = q; renderView(); }
  };
  $('#prev').onclick = () => { state.page--; renderView(); };
  $('#next').onclick = () => { state.page++; renderView(); };
  $('#btnBack').onclick = () => { state.focus = null; renderView(); };
  $('#btnFocusRec').onclick = () => { state.rec.ch = state.focus; state.mode = 'rec'; renderView(); };
  $('#btnFull').onclick = () => (document.fullscreenElement ? document.exitFullscreen() : $('#live').requestFullscreen());
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && state.focus && !document.querySelector('dialog[open]') && !document.fullscreenElement) { state.focus = null; renderView(); }
  });

  $('#recQ').onchange = (e) => { state.rec.q = e.target.value; if (state.rec.start != null) playAt(state.rec.now ?? state.rec.start); };
  $('#recCh').onchange = (e) => { state.rec.ch = Number(e.target.value); stopPlayersOnly(); renderRec(); };
  $('#recDate').onchange = (e) => changeDay(e.target.value);
  $('#dayPrev').onclick = () => changeDay(shiftDay(state.rec.date, -1));
  $('#dayNext').onclick = () => changeDay(shiftDay(state.rec.date, 1));
  $('#dayToday').onclick = () => changeDay(today());
  $('#gotoForm').onsubmit = (e) => {
    e.preventDefault();
    const [h, m, s] = ($('#recTime').value || '00:00:00').split(':').map(Number);
    playAt(h * 3600 + m * 60 + (s || 0));
  };
  $('#segPrev').onclick = () => gotoSegment(-1);
  $('#segNext').onclick = () => gotoSegment(1);
  $('#back30').onclick = () => playAt((state.rec.now ?? 0) - 30);
  $('#fwd30').onclick = () => playAt((state.rec.now ?? 0) + 30);
  $('#zoomIn').onclick = () => { tl.touched = Date.now(); tl.zoom(1 / 2); };
  $('#zoomOut').onclick = () => { tl.touched = Date.now(); tl.zoom(2); };
  $('#zoomFit').onclick = () => tl.fit();
  tl.wire();
}

wire();
await customElements.whenDefined('video-stream');
await loadCams();
for (const c of state.cams) if (c.caps.checking) ensureChecked(c.id);
if (localStorage.cam && state.cams.some((c) => c.id === localStorage.cam)) select(localStorage.cam);

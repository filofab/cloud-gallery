'use strict';
// Pagina "Cerca": dove sta un file, su qualunque disco conosciuto. Usa le funzioni di app.js.

const domanda = { q: '', tipo: '', da: '', a: '', disco: '', salta: 0 };
let cercaTimer = null;
let cercaGiro = 0;
const TIPI_FILE = [['Foto', 'var(--foto)'], ['Video', 'var(--video)'], ['Altro', 'var(--altro)']];

async function caricaCerca() {
  $('#cerca-testo').focus();
  await cerca();
}

function cercaTraPoco() { clearTimeout(cercaTimer); cercaTimer = setTimeout(() => cerca().catch(avviso), 250); }

async function cerca(altri) {
  if (!altri) domanda.salta = 0;
  const giro = ++cercaGiro;
  const box = $('#cerca-risultati');
  if (!altri) box.classList.add('ricarica');
  let r;
  try { r = await api('/api/cerca?' + new URLSearchParams(domanda)); } finally { box.classList.remove('ricarica'); }
  if (giro !== cercaGiro) return; // nel frattempo si è scritto altro
  if (!altri) box.textContent = '';
  r.voci.forEach((v) => box.appendChild(rigaFile(v)));
  const visti = domanda.salta + r.voci.length;
  const vuota = !domanda.q && !domanda.tipo && !domanda.da && !domanda.a && !domanda.disco;
  $('#cerca-quanti').textContent = r.totale ? `${numero.format(r.totale)} file${vuota ? ' in tutto, dal più recente' : r.totale === 1 ? ' trovato' : ' trovati'}` : 'Nessun file con queste caratteristiche.';
  $('#cerca-altri').classList.toggle('nascosto', visti >= r.totale);
  $('#cerca-altri').textContent = `Mostra altri (${numero.format(r.totale - visti)})`;
  scegliDischi(r.elenchi);
}

function scegliDischi(elenchi) {
  const s = $('#cerca-disco');
  const disegno = JSON.stringify(elenchi.map((e) => [e.titolo, e.seriale]));
  if (s.dataset.disegno !== disegno) {
    s.dataset.disegno = disegno;
    s.replaceChildren(new Option('Tutti i dischi', ''), ...elenchi.map((e) => new Option(e.titolo, e.seriale)));
    s.value = domanda.disco;
  }
  const senza = elenchi.filter((e) => !e.creato).map((e) => e.titolo);
  const vecchio = elenchi.filter((e) => e.creato).map((e) => `${e.titolo}, elenco del ${data(e.creato, false)}`);
  $('#cerca-elenchi').textContent = (vecchio.length ? `Cerco in: ${vecchio.join('; ')}. Se hai aggiunto o spostato file a mano, aggiorna l'elenco nella pagina Dischi.` : '') +
    (senza.length ? ` Non so ancora cosa c'è su ${senza.join(', ')}: collegalo e leggi l'elenco nella pagina Dischi.` : '');
}

function quandoFile(v) {
  if (!v.quando) return 'senza data';
  const d = new Date(v.quando);
  return d.toLocaleDateString('it-IT', { day: 'numeric', month: 'short', year: 'numeric' }) + ', ' + d.toLocaleTimeString('it-IT', { hour: '2-digit', minute: '2-digit' }) + (v.scatto ? '' : ' (data del file)');
}

function rigaFile(v) {
  const li = testo('li', null, 'file');
  const [nomeTipo, colore] = TIPI_FILE[v.tipo];
  const segno = testo('span', nomeTipo, 'file-tipo');
  segno.style.setProperty('--colore', colore);
  const corpo = testo('div', null, 'file-corpo');
  const dove = testo('div', null, 'file-dove');
  const pill = testo('span', null, 'pillola' + (v.collegato ? ' acceso' : ''));
  pill.append(testo('span', null, 'punto'), testo('span', v.disco + (v.collegato ? '' : ', non collegato')));
  dove.append(pill, testo('span', v.cartella ? v.cartella.split('/').join(' › ') : 'nella cartella principale', 'secondario piccolo'));
  corpo.append(testo('div', v.nome, 'file-nome'), dove, testo('div', `${quandoFile(v)} · ${peso(v.byte)}`, 'secondario piccolo'));
  if (v.copie && v.copie.length) {
    const d = document.createElement('details');
    d.appendChild(testo('summary', v.copie.length === 1 ? 'Ce n\'è una copia' : `Ce ne sono ${v.copie.length} copie`));
    const ul = testo('ul', null, 'istruzioni');
    v.copie.forEach((c) => ul.appendChild(testo('li', c.disco + (c.collegato ? '' : ' (non collegato)') + ' › ' + (c.cartella ? c.cartella.split('/').join(' › ') : 'cartella principale'))));
    d.appendChild(ul);
    corpo.appendChild(d);
  }
  const az = testo('div', null, 'file-azioni');
  if (v.id) {
    const a = testo('a', 'Apri in Immich', 'pulsante');
    a.href = `http://localhost:${(stato && stato.porta) || 2284}/photos/${v.id}`;
    a.target = '_blank'; a.rel = 'noopener';
    az.appendChild(a);
  }
  if (v.collegato) az.appendChild(pulsante('Mostra nella cartella', async () => { try { await api('/api/cerca/mostra', { seriale: v.seriale, rel: v.rel }); } catch (e) { avviso(e); } }));
  li.append(segno, corpo, az);
  return li;
}

function collegaCerca() {
  $('#cerca-testo').addEventListener('input', (ev) => { domanda.q = ev.target.value; cercaTraPoco(); });
  $('#cerca-modulo').addEventListener('submit', (ev) => { ev.preventDefault(); clearTimeout(cercaTimer); cerca().catch(avviso); });
  $$('#cerca-tipo button').forEach((b) => b.addEventListener('click', () => { premi('#cerca-tipo', b); domanda.tipo = b.dataset.tipo; cerca().catch(avviso); }));
  [['#cerca-da', 'da'], ['#cerca-a', 'a'], ['#cerca-disco', 'disco']].forEach(([id, k]) => $(id).addEventListener('change', (ev) => { domanda[k] = ev.target.value; cerca().catch(avviso); }));
  $('#cerca-altri').addEventListener('click', () => { domanda.salta += 60; cerca(true).catch(avviso); });
  $('#cerca-azzera').addEventListener('click', () => {
    Object.assign(domanda, { q: '', tipo: '', da: '', a: '', disco: '', salta: 0 });
    ['#cerca-testo', '#cerca-da', '#cerca-a', '#cerca-disco'].forEach((id) => { $(id).value = ''; });
    premi('#cerca-tipo', $('#cerca-tipo button'));
    caricaCerca().catch(avviso);
  });
}

// ---------- quali cartelle di un altro HD si vedono in galleria ----------

const mostrate = { disco: null, scelte: new Set(), prima: [] };

function apriMostra(d) { mostrate.disco = d; mostrate.scelte = new Set(d.cartelle || []); mostrate.prima = [...(d.cartelle || [])]; mostra('mostra'); }

async function caricaMostra() {
  const d = mostrate.disco;
  if (!d) { mostra('dischi'); return; }
  $('#mostra-titolo').textContent = `Foto di "${d.titolo}" in galleria`;
  const ul = $('#mostra-albero');
  ul.textContent = 'Guardo cosa c\'è sul disco…';
  const r = await api('/api/dischi/cartelle?seriale=' + encodeURIComponent(d.seriale_volume));
  $('#mostra-senza').classList.toggle('nascosto', r.pronto);
  $('#mostra-con').classList.toggle('nascosto', !r.pronto);
  if (!r.pronto) return;
  ul.textContent = '';
  r.voci.forEach((c) => ul.appendChild(rigaCartella(c)));
  if (!r.voci.length) ul.appendChild(testo('li', 'Su questo disco non ci sono foto o video.'));
  riepilogoMostra();
}

function rigaCartella(c) {
  const li = testo('li');
  const lab = testo('label');
  const cb = document.createElement('input');
  cb.type = 'checkbox'; cb.dataset.rel = c.rel;
  const media = c.somma.file[0] + c.somma.file[1];
  Object.assign(cb.dataset, { media, gia: c.gia, byte: c.somma.byte[0] + c.somma.byte[1], video: c.somma.byte[1], nome: c.nome, vecchio: c.vecchio ? '1' : '' });
  const nome = testo('span');
  nome.append(testo('span', c.nome));
  if (c.gia === media) nome.append(testo('span', ' · già tutte in galleria', 'secondario piccolo'));
  else if (c.gia) nome.append(testo('span', ` · ${numero.format(c.gia)} già in galleria`, 'secondario piccolo'));
  if (c.vecchio) nome.append(testo('span', ' · vecchio Immich', 'secondario piccolo'));
  lab.append(cb, nome, testo('span', `${peso(c.somma.byte[0] + c.somma.byte[1])} · ${numero.format(c.somma.file[0])} foto, ${numero.format(c.somma.file[1])} video`, 'peso'));
  li.appendChild(lab);
  const sopra = () => [...mostrate.scelte].some((s) => c.rel !== s && c.rel.startsWith(s + '/'));
  const segna = () => { cb.checked = mostrate.scelte.has(c.rel) || sopra(); cb.disabled = sopra(); };
  segna();
  li.addEventListener('ridisegna', segna);
  cb.addEventListener('change', () => {
    if (cb.checked) { [...mostrate.scelte].forEach((s) => { if (s.startsWith(c.rel + '/')) mostrate.scelte.delete(s); }); mostrate.scelte.add(c.rel); } else mostrate.scelte.delete(c.rel);
    $$('#mostra-albero li').forEach((x) => x.dispatchEvent(new Event('ridisegna')));
    riepilogoMostra();
  });
  if (c.figlie) {
    const quante = c.figlie === 1 ? 'la sottocartella' : `${c.figlie} sottocartelle`;
    const apri = testo('button', 'mostra ' + quante, 'apri');
    let sotto = null;
    apri.addEventListener('click', async () => {
      if (!sotto) {
        const r = await api('/api/dischi/cartelle?seriale=' + encodeURIComponent(mostrate.disco.seriale_volume) + '&dentro=' + encodeURIComponent(c.rel)).catch(avviso);
        if (!r) return;
        sotto = testo('ul', null, 'albero nascosto');
        r.voci.forEach((f) => sotto.appendChild(rigaCartella(f)));
        li.appendChild(sotto);
      }
      sotto.classList.toggle('nascosto');
      apri.textContent = (sotto.classList.contains('nascosto') ? 'mostra ' : 'nascondi ') + quante;
    });
    li.appendChild(apri);
  }
  return li;
}

function riepilogoMostra() {
  const scelte = $$('#mostra-albero input').filter((x) => mostrate.scelte.has(x.dataset.rel));
  const tot = (k) => scelte.reduce((s, x) => s + Number(x.dataset[k]), 0);
  const frasi = [];
  const media = tot('media');
  const tolte = mostrate.prima.filter((p) => ![...mostrate.scelte].some((s) => p === s || p.startsWith(s + '/')));
  if (media) {
    frasi.push(`Scelti ${numero.format(media)} foto e video. Le anteprime occuperanno circa ${peso(media * 280000)} su questo PC; gli originali restano sul loro disco.`);
    if (tot('gia')) frasi.push(tot('gia') === media ? 'Sono già tutti in galleria: aggiungendoli li vedresti due volte.' : `${numero.format(tot('gia'))} sono già in galleria: li vedresti due volte.`);
    if (tot('video') > 20e9) frasi.push(`Immich legge ogni video per intero: con ${peso(tot('video'))} può volerci qualche ora. Nel frattempo la galleria si usa normalmente.`);
    if (scelte.some((x) => x.dataset.vecchio)) frasi.push('Qui c\'è un vecchio Immich: album, preferiti e volti non arrivano con le cartelle. Per portarli c\'è uno strumento apposta, vedi la Guida.');
  }
  if (tolte.length) frasi.push(`Tolte dalla galleria: ${tolte.map((t) => t.split('/').pop()).join(', ')}. Immich le mette nel cestino e dopo 30 giorni ne perde volti e nomi. Sul disco restano dove sono.`);
  const box = $('#mostra-riepilogo');
  box.textContent = frasi.join(' ') || 'Scegli le cartelle da vedere in galleria.';
  box.classList.toggle('avviso', tot('gia') > 0 || tolte.length > 0 || scelte.some((x) => x.dataset.vecchio));
  $('#mostra-salva').disabled = inCorso() || (!mostrate.scelte.size && !mostrate.prima.length);
}

async function salvaMostra() {
  const d = mostrate.disco;
  await avviaOp('/api/dischi/mostra', { seriale: d.seriale_volume, cartelle: [...mostrate.scelte] });
  if (inCorso() || (stato.operazione && stato.operazione.finita)) mostra('dischi');
}

function collegaMostra() {
  $('#mostra-salva').addEventListener('click', salvaMostra);
  $('#mostra-leggi').addEventListener('click', async () => { await avviaOp('/api/dischi/elenco', { seriale: mostrate.disco.seriale_volume }); });
}

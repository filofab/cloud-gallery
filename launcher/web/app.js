'use strict';
// Pagina del launcher: segue lo stato, guida i passi e avvia le operazioni.
// I nomi di cartelle e file arrivano dall'HD: si inseriscono sempre come testo, mai come HTML.

const gettone = document.querySelector('meta[name=gettone]').content;
const $ = (s) => document.querySelector(s);
const $$ = (s) => [...document.querySelectorAll(s)];
const { peso, numero } = Grafico;

async function api(percorso, corpo) {
  const opz = corpo === undefined ? {} : { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Gettone': gettone }, body: JSON.stringify(corpo) };
  const r = await fetch(percorso, opz);
  const j = await r.json().catch(() => ({}));
  if (!r.ok) throw new Error(j.errore || r.statusText);
  return j;
}

function testo(tag, t, classe) {
  const e = document.createElement(tag);
  if (t !== undefined && t !== null) e.textContent = t;
  if (classe) e.className = classe;
  return e;
}

function data(s, conOra = true) {
  if (!s) return '';
  const d = new Date(s);
  if (isNaN(d)) return '';
  const g = d.toLocaleDateString('it-IT', { day: 'numeric', month: 'long', year: 'numeric' });
  return conOra ? g + ' alle ' + d.toLocaleTimeString('it-IT', { hour: '2-digit', minute: '2-digit' }) : g;
}

function avviso(e) { alert(e.message || String(e)); }

// ---------- stato e passi ----------

let stato = null;
let vista = null;
let opNascosta = null;
let opPrecedente = null;

const SENZA_DISCO = ['dischi', 'copie', 'cerca', 'link', 'mostra', 'guida', 'diagnosi']; // si aprono anche con l'HD staccato

function mostra(nome) {
  if (!stato) return;
  if (!stato.presente && !SENZA_DISCO.includes(nome)) nome = 'nessun-disco';
  vista = nome;
  $$('section.vista').forEach((s) => s.classList.toggle('attiva', s.id === 'vista-' + nome));
  $$('nav.passi button').forEach((b) => b.classList.toggle('attivo', b.dataset.vista === (nome === 'mostra' ? 'dischi' : nome)));
  const carica = { controlli: caricaControlli, rete: caricaReti, cartelle: caricaCartelle, anteprima: caricaAnteprima, avvio: aggiornaAvvio, telefono: caricaTelefono, pannello: aggiornaPannello, dischi: caricaDischi, mostra: caricaMostra, copie: () => caricaCopie(true), cerca: caricaCerca, link: () => { linkDisegnati = ''; return caricaLink(); }, guida: aggiornaGuida, diagnosi: caricaDiagnosi }[nome];
  if (carica) Promise.resolve(carica()).catch(avviso);
  window.scrollTo(0, 0);
}

function inCorso() { return stato && stato.operazione && !stato.operazione.finita; }

async function aggiornaStato() {
  let s;
  try { s = await api('/api/stato'); } catch (e) { $('#pillola-immich').lastChild.textContent = 'launcher chiuso'; return; }
  const primo = !stato;
  const discoCambiato = stato && stato.presente !== s.presente;
  stato = s;
  testata();
  operazione();
  if (vista === 'guida') aggiornaGuida(); // anche se l'HD arriva o se ne va: la guida resta aperta mentre la si segue
  else if (vista === 'dischi') caricaDischi().catch(() => {});
  else if (vista === 'copie') caricaCopie().catch(() => {});
  else if (vista === 'link') caricaLink().catch(() => {});
  else if (vista === 'cerca' || vista === 'mostra') { /* si sta scrivendo o scegliendo: resta tutto com'è */ }
  else if (primo || discoCambiato) mostra(s.fase);
  else if (vista === 'avvio') aggiornaAvvio();
  else if (vista === 'pannello') aggiornaPannello();
  $$('[data-op]').forEach((b) => { b.disabled = inCorso() || b.dataset.attesa === '1'; });
}

function testata() {
  const s = stato;
  $('#dove').textContent = s.pc + (s.prova ? ' · PROVA' : '');
  const pd = $('#pillola-disco');
  pd.className = 'pillola ' + (s.presente ? 'acceso' : 'attesa');
  pd.lastChild.textContent = s.presente ? (s.titoloDisco || s.nomeDisco || s.radice) : 'HD non collegato';
  const pi = $('#pillola-immich');
  const nomi = { acceso: 'Galleria accesa', spento: 'Galleria spenta', 'in avvio': 'Si accende…', 'in arresto': 'Si spegne…', errore: 'Galleria: errore' };
  pi.className = 'pillola ' + ({ acceso: 'acceso', 'in avvio': 'attesa', 'in arresto': 'attesa', errore: 'errore' }[s.immich] || '');
  pi.lastChild.textContent = nomi[s.immich] || s.immich;
  const fatti = new Set(s.passi || []);
  if (s.preparato) fatti.add('cartelle');
  if (fatti.has('avvio')) fatti.add('anteprima');
  $$('nav.passi button').forEach((b) => { b.classList.toggle('fatto', fatti.has(b.dataset.vista)); b.disabled = !s.presente && !SENZA_DISCO.includes(b.dataset.vista); });
  $('#diag-versione').textContent = s.versione;
}

let opDisegnata = '';

function operazione() {
  const op = stato.operazione;
  const box = $('#operazione');
  if (!op || opNascosta === op.inizio) { box.classList.add('nascosto'); opDisegnata = ''; return; }
  box.classList.remove('nascosto');
  // si ridisegna solo se è cambiato qualcosa: ricreare i pulsanti a ogni giro faceva perdere i clic
  const disegno = JSON.stringify([op.inizio, op.passi, op.finita, op.errore, op.codice]);
  if (disegno !== opDisegnata) { opDisegnata = disegno; disegnaOperazione(op); }
  // a fine operazione si rinfresca la vista
  if (opPrecedente && opPrecedente.inizio === op.inizio && !opPrecedente.finita && op.finita) {
    if (vista && !['avvio', 'pannello', 'dischi', 'copie', 'cerca', 'link', 'guida'].includes(vista)) mostra(vista);
    if (!op.errore) { const inizio = op.inizio; setTimeout(() => { if (stato.operazione && stato.operazione.inizio === inizio && !stato.operazione.errore) nascondiOp(); }, op.nome.startsWith('Stacco') ? 15000 : 6000); }
  }
  opPrecedente = op;
}

function disegnaOperazione(op) {
  $('#op-nome').textContent = op.nome;
  $('#op-girella').classList.toggle('nascosto', op.finita);
  const ol = $('#op-passi');
  ol.textContent = '';
  (op.passi || []).forEach((p) => ol.appendChild(testo('li', p)));
  ol.scrollTop = ol.scrollHeight;
  const err = $('#op-errore');
  err.classList.toggle('nascosto', !op.errore);
  err.textContent = op.errore || '';
  const az = $('#op-azioni');
  az.textContent = '';
  if (op.finita) {
    if (op.codice === 'disco-in-uso') {
      const docker = /Docker|Linux/.test(op.errore || '');
      az.appendChild(testo('p', 'Il disco resta collegato e non è cambiato nulla. Chiudi le finestre e i programmi che lo usano e riprova.' + (docker ? ' Se non basta, si può spegnere Docker Desktop: si ferma anche la galleria, finché Docker non si riaccende.' : ''), 'piccolo'));
      az.appendChild(pulsante('Riprova a staccare', () => avviaOp(...(ultimoStacco || ['/api/stacca']))));
      if (docker) az.appendChild(pulsante('Spegni Docker Desktop', () => avviaOp('/api/spegni-docker')));
    }
    if (op.errore && op.codice !== 'disco-in-uso') az.appendChild(pulsante('Vai alla diagnosi', () => { nascondiOp(); mostra('diagnosi'); }));
    az.appendChild(pulsante('Chiudi', nascondiOp));
    az.classList.remove('nascosto');
  } else az.classList.add('nascosto');
}

function nascondiOp() { if (stato && stato.operazione) opNascosta = stato.operazione.inizio; $('#operazione').classList.add('nascosto'); }

function pulsante(t, f, classe = 'pulsante') { const b = testo('button', t, classe); b.addEventListener('click', f); return b; }

async function avviaOp(percorso, corpo = {}) {
  try {
    await api(percorso, corpo);
    opNascosta = null;
    await aggiornaStato();
  } catch (e) { avviso(e); }
}

// ---------- controlli ----------

async function caricaControlli(aggiorna) {
  $('#controlli-riepilogo').textContent = 'Controllo il PC… (una decina di secondi)';
  const r = await api('/api/controlli' + (aggiorna ? '?aggiorna=1' : ''));
  const ul = $('#controlli-lista');
  ul.textContent = '';
  const segni = { ok: '✓', attenzione: '!', blocca: '✕', info: 'i' };
  const parole = { ok: 'a posto', attenzione: 'attenzione', blocca: 'da risolvere', info: 'da sapere' };
  r.controlli.forEach((c) => {
    const li = testo('li', null, 'esito-' + c.esito);
    li.appendChild(testo('span', segni[c.esito], 'icona'));
    const t = testo('div');
    t.append(testo('span', c.titolo, 'titolo'), testo('span', c.valore, 'valore'), testo('span', parole[c.esito], 'etichetta-esito'));
    li.appendChild(t);
    if (c.spiegazione) li.appendChild(testo('div', c.spiegazione, 'testo'));
    if (c.rimedio) { const d = testo('div', null, 'rimedio'); d.append(testo('b', 'Cosa fare: '), document.createTextNode(c.rimedio)); li.appendChild(d); }
    ul.appendChild(li);
  });
  const frasi = { ok: 'Tutto a posto: questo PC può fare da galleria.', attenzione: 'Si può fare, con le attenzioni segnate in giallo.', blocca: 'Per ora questo PC non può fare da galleria: vedi le voci in rosso.' };
  $('#controlli-riepilogo').textContent = frasi[r.peggiore];
  $('#controlli-avanti').disabled = r.peggiore === 'blocca';
}

// ---------- rete ----------

async function caricaReti() {
  const box = $('#reti-lista');
  if (!box.children.length) box.textContent = 'Cerco le reti di questo PC…';
  const r = await api('/api/reti');
  const qui = (r.reti || []).filter((n) => !n.tailscale);
  box.textContent = '';
  if (!qui.length) box.appendChild(testo('p', 'Questo PC non è collegato a nessuna rete: collegalo alla Wi-Fi o al cavo, poi aggiorna l\'elenco.', 'messaggio'));
  qui.forEach((n) => {
    const d = testo('div', null, 'rete' + (n.autorizzata ? ' scelta' : ''));
    const info = testo('div');
    info.append(testo('div', n.nome, 'nome'), testo('div', `${n.interfaccia} · ${n.indirizzo || 'nessun indirizzo'}`, 'secondario piccolo'));
    if (!n.autorizzata) {
      info.appendChild(testo('div', n.privata
        ? 'Windows la considera già privata: la galleria qui risponde all\'indirizzo numerico. Autorizzala per usare anche il nome galleria.local.'
        : 'Per Windows è una rete pubblica: qui la galleria è chiusa.', 'piccolo'));
    }
    d.appendChild(info);
    if (n.autorizzata) d.appendChild(testo('span', '✓ autorizzata', 'distintivo'));
    else {
      const b = pulsante('Autorizza', () => avviaOp('/api/rete', { interfaccia: n.interfaccia }), 'pulsante primario');
      b.setAttribute('data-op', '');
      b.setAttribute('aria-label', 'Autorizza ' + n.nome);
      b.disabled = inCorso();
      d.appendChild(b);
    }
    box.appendChild(d);
  });
  const note = $('#reti-note');
  note.textContent = '';
  (r.note || []).forEach((n) => {
    const adesso = qui.find((x) => x.nome.toLowerCase() === n.nome.toLowerCase());
    const li = testo('li');
    li.append(testo('span', n.nome, 'nome'), testo('span', adesso ? (adesso.autorizzata ? ' · collegata adesso' : ' · ora Windows la considera pubblica: autorizzala di nuovo') : '', 'secondario'));
    note.appendChild(li);
  });
  if (!(r.note || []).length) note.appendChild(testo('li', 'Ancora nessuna.', 'secondario'));
  $('#rete-avanti').classList.toggle('nascosto', (stato.passi || []).includes('avvio') || !qui.some((n) => n.autorizzata));
  const msg = $('#rete-messaggio');
  const ts = (r.reti || []).some((n) => n.tailscale);
  msg.classList.toggle('nascosto', !ts);
  msg.textContent = ts ? 'Tailscale non va autorizzato, è già un collegamento privato: con Tailscale acceso sul telefono la galleria si raggiunge anche fuori casa.' : '';
}

// ---------- cartelle ----------

let vistaCartelle = null;

async function caricaCartelle() {
  vistaCartelle = await api('/api/cartelle');
  const v = vistaCartelle;
  const inp = $('#dest-percorso');
  inp.value = v.destinazione.percorso;
  inp.readOnly = !v.modificabile;
  $('#dest-sfoglia').disabled = !v.modificabile;
  $('#dest-prova').disabled = !v.modificabile;
  mostraProposta(v.destinazione, v.modificabile ? '' : ' Qui ci sono già foto del telefono: la cartella non si può più spostare.');
  $('#cartelle-indice').classList.toggle('nascosto', v.indicePronto);
  $('#cartelle-leggi').classList.toggle('nascosto', !v.raccolta);
  $('#cartelle-altrove').classList.toggle('nascosto', !v.altrove);
  $('#cartelle-albero').classList.toggle('nascosto', v.altrove);
  $('#cartelle-salva').classList.toggle('nascosto', v.altrove);
  disegnaAlbero();
}

function mostraProposta(p, extra = '') {
  const m = $('#dest-messaggio');
  m.textContent = p.messaggio + extra;
  m.classList.toggle('avviso', p.fuoriHD);
}

function compila(modello) {
  return modello.split('/').map((s) => new RegExp('^' + s.replace(/[.+^${}()|[\]\\]/g, '\\$&').replace(/\*/g, '[^/]*').replace(/\?/g, '.') + '$'));
}

function dentro(rel, modello) { // la cartella rel è il modello o sta sotto
  const seg = rel.split('/');
  const re = compila(modello);
  return seg.length >= re.length && re.every((r, i) => r.test(seg[i]));
}

function disegnaAlbero() {
  const v = vistaCartelle;
  const ul = $('#cartelle-albero');
  ul.textContent = '';
  const riga = (c, figlia) => {
    const li = testo('li');
    const lab = testo('label');
    const cb = document.createElement('input');
    cb.type = 'checkbox';
    cb.dataset.rel = c.rel; cb.dataset.modello = c.modello; cb.dataset.statoIniziale = c.stato;
    cb.checked = c.stato === 'galleria' || c.stato === 'nessuna-foto';
    cb.disabled = c.stato === 'servizio';
    if (figlia) cb.dataset.figlia = '1';
    const s = c.somma || { byte: [0, 0, 0], file: [0, 0, 0] };
    const nome = testo('span');
    nome.append(testo('span', c.nome));
    if (c.stato === 'servizio') nome.append(testo('span', ' · cartella della galleria', 'secondario piccolo'));
    else if (c.stato === 'nessuna-foto') nome.append(testo('span', ' · nessuna foto', 'secondario piccolo'));
    const pesi = v.indicePronto ? `${peso(Grafico.somma(s))} · ${numero.format(s.file[0])} foto, ${numero.format(s.file[1])} video` : '';
    lab.append(cb, nome, testo('span', pesi, 'peso'));
    li.appendChild(lab);
    cb.addEventListener('change', aggiornaAvvisoCartelle);
    if (!figlia && c.figlie && c.figlie.length) {
      const apri = testo('button', `mostra ${c.figlie.length} sottocartelle`, 'apri');
      const sotto = testo('ul', null, 'albero nascosto');
      c.figlie.forEach((f) => sotto.appendChild(riga(f, true)));
      apri.addEventListener('click', () => { sotto.classList.toggle('nascosto'); apri.textContent = sotto.classList.contains('nascosto') ? `mostra ${c.figlie.length} sottocartelle` : 'nascondi sottocartelle'; });
      cb.addEventListener('change', () => sotto.querySelectorAll('input').forEach((x) => { if (x.dataset.statoIniziale !== 'servizio') { x.disabled = !cb.checked; if (!cb.checked) x.checked = false; } }));
      if (!cb.checked) sotto.querySelectorAll('input').forEach((x) => { x.disabled = true; });
      li.append(apri, sotto);
    }
    return li;
  };
  (v.cartelle || []).forEach((c) => ul.appendChild(riga(c, false)));
  aggiornaAvvisoCartelle();
}

function esclusioniScelte() {
  const caselle = $$('#cartelle-albero input[type=checkbox]').filter((x) => x.dataset.statoIniziale !== 'servizio');
  const tolte = caselle.filter((x) => !x.checked && !(x.dataset.figlia && x.disabled));
  const vecchie = vistaCartelle.escluse || [];
  const nuove = new Set();
  // i modelli vecchi restano se tutte le cartelle mostrate che coprono sono ancora tolte
  vecchie.forEach((p) => {
    const coperte = caselle.filter((x) => dentro(x.dataset.rel, p));
    if (coperte.every((x) => !x.checked)) nuove.add(p);
  });
  tolte.forEach((x) => { if (![...nuove].some((p) => dentro(x.dataset.rel, p))) nuove.add(x.dataset.modello); });
  return [...nuove];
}

function aggiornaAvvisoCartelle() {
  const tolte = $$('#cartelle-albero input[type=checkbox]').filter((x) => !x.checked && x.dataset.statoIniziale === 'galleria');
  const box = $('#cartelle-avviso');
  box.classList.toggle('nascosto', tolte.length === 0);
  if (tolte.length) box.textContent = `Togli dalla galleria: ${tolte.map((x) => x.dataset.rel).join(', ')}. Alla prossima lettura Immich metterà quelle foto nel cestino e dopo 30 giorni ne perderà volti e nomi. I file sull'HD restano dove sono.`;
}

async function sfogliaCartella(percorso) {
  const box = $('#dest-elenco');
  const r = await api('/api/sfoglia?percorso=' + encodeURIComponent(percorso || ''));
  box.textContent = '';
  box.classList.remove('nascosto');
  if (r.su) box.appendChild(pulsante('⬆ ' + r.su, () => sfogliaCartella(r.su), ''));
  const qui = pulsante('✓ Scegli questa cartella: ' + r.percorso, async () => { $('#dest-percorso').value = r.percorso; box.classList.add('nascosto'); await provaDestinazione(); }, '');
  qui.style.fontWeight = '600';
  box.appendChild(qui);
  r.cartelle.forEach((c) => box.appendChild(pulsante('📁 ' + c.nome + (c.pronta ? ' (galleria)' : ''), () => sfogliaCartella(c.percorso), '')));
}

async function provaDestinazione() {
  const p = await api('/api/cartelle/prova', { percorso: $('#dest-percorso').value });
  $('#dest-percorso').value = p.percorso;
  mostraProposta(p);
  return p;
}

async function salvaCartelle() {
  const tolte = $$('#cartelle-albero input[type=checkbox]').filter((x) => !x.checked && x.dataset.statoIniziale === 'galleria');
  if (tolte.length && !confirm('Togliere dalla galleria ' + tolte.map((x) => x.dataset.rel).join(', ') + '?\nI file sull\'HD non vengono toccati.')) return;
  try {
    const eraPreparato = stato.preparato;
    const r = await api('/api/cartelle', { destinazione: $('#dest-percorso').value, escluse: esclusioniScelte() });
    $('#cartelle-esito').textContent = r.avviso || ('Salvato sull\'HD.' + (r.raccolta ? ' Immich vedrà il cambiamento quando gli fai leggere le cartelle:' : ''));
    await aggiornaStato();
    if (!eraPreparato) { mostra('rete'); return; }
    await caricaCartelle();
  } catch (e) { avviso(e); }
}

// ---------- anteprima ----------

let anteprima = null;
const sel = { da: '', a: '', forma: 'colonne', galleria: '0' };

async function caricaAnteprima() {
  anteprima = await api('/api/anteprima');
  const a = anteprima;
  $('#anteprima-vuota').classList.toggle('nascosto', a.pronta);
  $('#anteprima-piena').classList.toggle('nascosto', !a.pronta);
  if (a.scansione) $('#anteprima-progresso').textContent = `Letti ${numero.format(a.scansione.file)} file (${peso(a.scansione.byte)}) in ${numero.format(a.scansione.cartelle)} cartelle…`;
  if (!a.pronta) return;
  tessere(a);
  Grafico.segmentata($('#segmentata'), $('#segmentata-legenda'), [
    { nome: 'Foto', valore: a.tutti.byte[0], colore: 'var(--foto)' },
    { nome: 'Video', valore: a.tutti.byte[1], colore: 'var(--video)' },
    { nome: 'Altri file', valore: a.tutti.byte[2] + a.sistema, colore: 'var(--altro)' },
    { nome: 'Copie della galleria', valore: a.servizio, colore: 'var(--servizio)', scuro: true },
    { nome: 'Libero', valore: a.libero, colore: 'var(--libero)', scuro: true },
  ]);
  const nota = [];
  nota.push(a.dateImmich ? 'Per foto e video la data è quella di scatto, presa da Immich.' : 'Le date sono quelle dei file: quelle di scatto arrivano da Immich quando la galleria è accesa.');
  if (a.dataFile) nota.push(`${numero.format(a.dataFile)} foto e video che Immich non conosce usano la data del file.`);
  const senza = Grafico.file(a.senzaData);
  if (senza) nota.push(`${numero.format(senza)} file senza una data credibile (${peso(Grafico.somma(a.senzaData))}) non sono nella linea del tempo.`);
  $('#linea-nota').textContent = nota.join(' ');
  $('#anteprima-quando').textContent = `Elenco letto il ${data(a.creato)} da ${a.pc}, in ${numero.format(Math.round(a.durata))} secondi.`;
  if (!sel.da) { sel.da = a.da; sel.a = a.a; }
  await disegnaLinea();
}

function tessere(a) {
  const box = $('#tessere');
  box.textContent = '';
  const t = (etichetta, valore, sotto, colore) => {
    const d = testo('div', null, 'tessera');
    const e = testo('div', null, 'etichetta');
    if (colore) { const c = testo('i', null, 'campione'); c.style.background = colore; e.appendChild(c); }
    e.appendChild(document.createTextNode(etichetta));
    d.append(e, testo('div', valore, 'valore'), testo('div', sotto, 'sotto'));
    box.appendChild(d);
  };
  t('Spazio sull\'HD', peso(a.totale), `${peso(a.libero)} liberi`);
  t('Foto', peso(a.tutti.byte[0]), `${numero.format(a.tutti.file[0])} file`, 'var(--foto)');
  t('Video', peso(a.tutti.byte[1]), `${numero.format(a.tutti.file[1])} file`, 'var(--video)');
  t('Altri file', peso(a.tutti.byte[2]), `${numero.format(a.tutti.file[2])} file`, 'var(--altro)');
  t('In galleria', numero.format(a.galleria.file[0] + a.galleria.file[1]), `foto e video, ${peso(a.galleria.byte[0] + a.galleria.byte[1])}`);
}

let lineaDati = null;

async function disegnaLinea() {
  const g = $('#grafico');
  g.classList.add('ricarica');
  try {
    lineaDati = await api(`/api/linea?da=${sel.da}&a=${sel.a}&galleria=${sel.galleria}`);
  } finally { g.classList.remove('ricarica'); }
  $('#linea-da').value = lineaDati.da;
  $('#linea-a').value = lineaDati.a;
  Grafico.legenda($('#linea-legenda'), sel.forma);
  Grafico.linea(g, lineaDati, { forma: sel.forma, ingrandisci: (c) => { sel.da = c.da; sel.a = c.a; premi('#preset', null); disegnaLinea(); } });
  const t = lineaDati.totale;
  const unita = { giorno: 'Una colonna per giorno', mese: 'Una colonna per mese', anno: 'Una colonna per anno' }[lineaDati.granularita];
  $('#linea-totale').textContent = `Nel periodo: ${peso(Grafico.somma(t))} in ${numero.format(Grafico.file(t))} file (foto ${peso(t.byte[0])}, video ${peso(t.byte[1])}, altri file ${peso(t.byte[2])}). ${unita}.`;
  if (anteprima && anteprima.panoramica && anteprima.panoramica.colonne) {
    Grafico.panoramica($('#panoramica'), anteprima.panoramica, { da: lineaDati.da, a: lineaDati.a }, (r) => { sel.da = r.da; sel.a = r.a; premi('#preset', null); disegnaLinea(); });
  }
  if (!$('#tabella').classList.contains('nascosto')) Grafico.tabella($('#tabella'), lineaDati);
}

function premi(gruppo, bottone) {
  $$(gruppo + ' button').forEach((b) => b.setAttribute('aria-pressed', b === bottone ? 'true' : 'false'));
}

function oggiMeno(giorni) {
  const d = new Date();
  d.setDate(d.getDate() - giorni);
  return d.toISOString().slice(0, 10);
}

// ---------- avvio ----------

function aggiornaAvvio() {
  if (!stato) return;
  const acceso = stato.immich === 'acceso';
  $('#avvio-stato').textContent = acceso ? 'La galleria è accesa.' : stato.immich === 'in avvio' ? 'La galleria si sta accendendo…' : 'La galleria è spenta.';
  $('#avvio-accendi').classList.toggle('nascosto', acceso);
  $('#avvio-accendi').disabled = inCorso();
  const apri = $('#avvio-apri');
  apri.classList.toggle('nascosto', !acceso);
  apri.href = `http://localhost:${stato.porta || 2284}`;
  $('#avvio-telefono').classList.toggle('nascosto', !acceso);
}

// ---------- telefono ----------

async function caricaTelefono() {
  const t = await api('/api/telefono');
  const figura = (box, chiave, didascalia) => {
    const q = t.qr[chiave];
    if (!q) return;
    const f = document.createElement('figure');
    const d = document.createElement('div');
    d.innerHTML = q.svg; // SVG generato dal launcher, non dall'HD
    f.append(d, testo('figcaption', didascalia));
    box.appendChild(f);
  };
  const app = $('#qr-app'); app.textContent = '';
  figura(app, 'appstore', 'iPhone: App Store');
  figura(app, 'play', 'Android: Google Play');
  const gal = $('#qr-galleria'); gal.textContent = '';
  if (!t.qr.galleria) gal.appendChild(testo('p', 'Prima autorizza la rete a cui è collegato il PC: il QR per la prova compare qui.', 'messaggio'));
  figura(gal, 'galleria', t.principale);
  figura(gal, 'numerico', t.numerico + ' (se il primo non si apre)');
  if (!t.acceso) gal.appendChild(testo('p', 'La galleria è spenta: accendila prima di provare.', 'messaggio avviso'));
  $('#tel-indirizzo').textContent = t.principale || 'prima autorizza la rete';
  const alt = [];
  if (t.numerico && t.numerico !== t.principale) alt.push(`Se l'app non lo trova, usa l'indirizzo numerico ${t.numerico}: può cambiare se il router lo riassegna, quindi conviene riservarlo nel router.`);
  if (t.indirizzi.tailscale && t.indirizzi.tailscale.length) alt.push(`Fuori casa, con Tailscale acceso sul telefono: ${t.indirizzi.tailscale[0]}.`);
  $('#tel-alternativa').textContent = alt.join(' ');
  const ts = (t.indirizzi.tailscale || [])[0];
  const est = $('#tel-esterni');
  est.textContent = '';
  [t.principale, ts].filter(Boolean).forEach((x) => est.appendChild(testo('li', x)));
  if (!est.children.length) est.appendChild(testo('li', 'gli indirizzi compaiono qui quando la galleria è accesa'));
  $('#tel-esterni-ts').classList.toggle('nascosto', !ts);
  $('#tel-esterni-nota').textContent = ts
    ? 'Così sulle reti autorizzate il telefono usa la Wi-Fi, e altrove Tailscale. Fuori casa può metterci qualche secondo in più, perché prova prima il nome di casa.'
    : 'Così il telefono trova la galleria su ogni rete autorizzata. Per usarla anche fuori casa serve Tailscale, sul PC e sul telefono: il suo indirizzo comparirà qui.';
}

// ---------- pannello ----------

function aggiornaPannello() {
  if (!stato) return;
  const s = stato;
  const acceso = s.immich === 'acceso';
  $('#pan-stato').textContent = acceso ? 'Accesa' : s.immich === 'errore' ? 'Non è partita' : s.immich === 'in avvio' ? 'Si accende…' : 'Spenta';
  const ind = s.indirizzi || {};
  const ts = (ind.tailscale || [])[0];
  $('#pan-indirizzi').textContent = [ind.nome, ...(ind.casa || [])].filter(Boolean).join(' · ') || (ts ? `Adesso solo con Tailscale: ${ts}` : 'Adesso nessun indirizzo per il telefono.');
  const fuori = ind.fuori || [];
  $('#pan-fuori').classList.toggle('nascosto', !fuori.length);
  $('#pan-fuori-testo').textContent = fuori.length ? `Il PC è collegato a ${fuori.join(', ')}, che non è tra le reti autorizzate. ` + (ind.privata
    ? 'Per usare qui il nome galleria.local, autorizzala.'
    : 'Se ti fidi di questa rete, autorizzala: così il telefono arriva alla galleria anche da qui, senza Tailscale.') : '';
  $('#pan-avvia').classList.toggle('nascosto', acceso);
  $('#pan-ferma').classList.toggle('nascosto', !acceso);
  $('#pan-apri').href = `http://localhost:${s.porta || 2284}`;
  const c = s.ultimaCopia;
  $('#pan-copia').textContent = c ? `Ultima copia: ${data(c.ora)}, fatta da ${c.nome_pc} (${numero.format(c.impronta.foto)} foto, ${numero.format(c.impronta.video)} video, ${numero.format(c.impronta.persone)} persone).` : 'Ancora nessuna copia sull\'HD.';
  $('#pan-avvio-auto').checked = s.avvioAutomatico;
  $('#pan-rete').textContent = (ind.reti || []).length ? `Rete di adesso: ${ind.reti.join(', ')}, autorizzata.` : fuori.length ? `Rete di adesso: ${fuori.join(', ')}, non autorizzata.` : 'Il PC non è collegato a nessuna rete.';
  const volti = { cuda: 'Volti e ricerca: con la scheda NVIDIA.', cpu: 'Volti e ricerca: con il processore.', no: 'Volti e ricerca: spenti, per la poca memoria.' }[s.volti] || '';
  const pv = $('#pan-volti');
  const disegno = [s.volti, s.nvidia].join();
  if (pv.dataset.disegno === disegno) return; // non ricreare il pulsante a ogni giro: si perderebbero i clic
  pv.dataset.disegno = disegno;
  pv.textContent = volti;
  if (s.nvidia && s.volti !== 'no') {
    const altro = s.volti === 'cuda' ? 'cpu' : 'cuda';
    pv.appendChild(document.createTextNode(' '));
    const b = pulsante(altro === 'cpu' ? 'Usa il processore' : 'Usa la scheda NVIDIA', async () => { try { await api('/api/volti', { volti: altro }); await avviaOp('/api/avvia'); } catch (e) { avviso(e); } }, 'pulsante');
    pv.appendChild(b);
  }
}

// ---------- guida ----------

// Il testo cambia solo se serve: riscriverlo a ogni giro toglierebbe la selezione a chi sta copiando un indirizzo.
function aggiornaGuida() {
  const immich = `http://localhost:${stato.porta || 2284}`;
  const metti = (id, t) => { if ($(id).textContent !== t) $(id).textContent = t; };
  metti('#guida-dashboard', location.origin);
  metti('#guida-immich', immich);
  $('#guida-apri').href = immich;
  $('#guida-spenta').classList.toggle('nascosto', stato.immich === 'acceso');
  metti('#guida-spenta-testo', stato.immich === 'in avvio' ? 'La galleria si sta accendendo: aspetta un paio di minuti.' : 'La galleria adesso è spenta.');
  const ind = stato.indirizzi || {};
  const voci = [
    [ind.nome, 'sulla stessa Wi-Fi del PC'],
    [(ind.casa || [])[0], ind.nome ? 'se il primo non si apre' : 'sulla stessa Wi-Fi del PC'],
    [(ind.tailscale || [])[0], 'anche fuori casa, con Tailscale acceso'],
  ].filter((v) => v[0]);
  const ul = $('#guida-indirizzi');
  const disegno = JSON.stringify(voci);
  if (ul.dataset.disegno === disegno) return;
  ul.dataset.disegno = disegno;
  ul.textContent = '';
  voci.forEach(([indirizzo, quando]) => { const li = testo('li'); li.append(testo('b', indirizzo, 'da-copiare'), testo('span', ' ' + quando)); ul.appendChild(li); });
  if (!voci.length) ul.appendChild(testo('li', 'Gli indirizzi compaiono qui quando l\'HD è collegato e la rete è autorizzata.'));
}

// ---------- diagnosi ----------

async function caricaDiagnosi() {
  const d = await api('/api/diagnosi');
  const box = $('#diag-problemi');
  box.textContent = '';
  if (!d.problemi || !d.problemi.length) box.appendChild(testo('div', 'Nessun problema riconosciuto.', 'scheda'));
  (d.problemi || []).forEach((p) => {
    const div = testo('div', null, 'problema');
    div.append(testo('b', p.titolo), testo('p', p.spiegazione, 'piccolo'));
    if (p.vai) div.appendChild(pulsante(p.pulsante, () => mostra(p.vai)));
    if (p.rimedio) div.appendChild(pulsante(p.pulsante || 'Risolvi', () => avviaOp('/api/rimedio', { codice: p.rimedio })));
    box.appendChild(div);
  });
  const t = $('#diag-contenitori');
  t.textContent = '';
  const testa = t.createTHead().insertRow();
  ['Contenitore', 'Stato', 'Immagine'].forEach((h) => { const th = document.createElement('th'); th.textContent = h; testa.appendChild(th); });
  const corpo = t.createTBody();
  (d.contenitori || []).forEach((c) => { const r = corpo.insertRow(); [c.Nome, c.Stato, c.Immagine].forEach((v) => { r.insertCell().textContent = v; }); });
  if (!(d.contenitori || []).length) corpo.insertRow().insertCell().textContent = d.docker ? 'Nessun contenitore della galleria.' : 'Docker non risponde.';
  $('#diag-registro').textContent = (d.registro || []).slice().reverse().join('\n');
}

// ---------- collegamenti ----------

function collega() {
  $$('nav.passi button').forEach((b) => b.addEventListener('click', () => mostra(b.dataset.vista)));
  document.addEventListener('click', (ev) => { const v = ev.target.closest('[data-vai]'); if (v) mostra(v.dataset.vai); });
  $('#controlli-aggiorna').addEventListener('click', () => caricaControlli(true).catch(avviso));
  $('#controlli-avanti').addEventListener('click', async () => { await api('/api/controlli/visti', {}).catch(avviso); await aggiornaStato(); mostra(stato.preparato ? 'rete' : 'cartelle'); });
  $('#rete-aggiorna').addEventListener('click', () => caricaReti().catch(avviso));
  $('#rete-avanti').addEventListener('click', () => mostra(stato.preparato ? 'anteprima' : 'cartelle'));
  $('#dest-sfoglia').addEventListener('click', () => sfogliaCartella($('#dest-percorso').value).catch(avviso));
  $('#dest-prova').addEventListener('click', () => provaDestinazione().catch(avviso));
  $('#cartelle-salva').addEventListener('click', salvaCartelle);
  $('#cartelle-leggi').addEventListener('click', () => avviaOp('/api/raccolta/leggi'));
  $('#anteprima-leggi').addEventListener('click', () => avviaOp('/api/scansiona'));
  $('#anteprima-rileggi').addEventListener('click', () => { if (confirm('Rileggere l\'elenco dei file dell\'HD? Legge solo nomi e pesi, ma su un HD lento può volerci qualche minuto.')) avviaOp('/api/scansiona'); });
  $$('#preset button').forEach((b) => b.addEventListener('click', () => {
    premi('#preset', b);
    const oggi = oggiMeno(0);
    const p = b.dataset.preset;
    if (p === 'tutto') { sel.da = anteprima.da; sel.a = anteprima.a; }
    else { sel.a = oggi; sel.da = oggiMeno(p === 'anno' ? 364 : p === '3mesi' ? 91 : 30); }
    disegnaLinea().catch(avviso);
  }));
  ['#linea-da', '#linea-a'].forEach((id) => $(id).addEventListener('change', () => {
    if (!$('#linea-da').value || !$('#linea-a').value) return;
    sel.da = $('#linea-da').value; sel.a = $('#linea-a').value; premi('#preset', null); disegnaLinea().catch(avviso);
  }));
  $$('#forma button').forEach((b) => b.addEventListener('click', () => { premi('#forma', b); sel.forma = b.dataset.forma; disegnaLinea().catch(avviso); }));
  $$('#filtro-galleria button').forEach((b) => b.addEventListener('click', () => { premi('#filtro-galleria', b); sel.galleria = b.dataset.galleria; disegnaLinea().catch(avviso); }));
  $('#tabella-mostra').addEventListener('click', (ev) => {
    const t = $('#tabella');
    const apri = t.classList.contains('nascosto');
    t.classList.toggle('nascosto', !apri);
    ev.target.textContent = apri ? 'Nascondi la tabella' : 'Mostra come tabella';
    ev.target.setAttribute('aria-expanded', String(apri));
    if (apri && lineaDati) Grafico.tabella(t, lineaDati);
  });
  $('#avvio-accendi').addEventListener('click', () => avviaOp('/api/avvia'));
  $('#telefono-fatto').addEventListener('click', async () => { await api('/api/telefono/visto', {}).catch(avviso); await aggiornaStato(); mostra('pannello'); });
  $('#pan-avvia').addEventListener('click', () => avviaOp('/api/avvia'));
  $('#pan-ferma').addEventListener('click', () => { if (confirm('Spegnere la galleria? Il telefono non potrà fare il backup finché non la riaccendi.')) avviaOp('/api/ferma'); });
  $('#pan-stacca').addEventListener('click', () => { ultimoStacco = ['/api/stacca']; avviaOp('/api/stacca'); });
  $('#pan-salva').addEventListener('click', () => avviaOp('/api/salva-ora'));
  $('#pan-avvio-auto').addEventListener('change', async (ev) => { try { await api('/api/avvio-automatico', { attivo: ev.target.checked }); await aggiornaStato(); } catch (e) { ev.target.checked = !ev.target.checked; avviso(e); } });
  $('#diag-rapporto').addEventListener('click', async () => { try { const r = await api('/api/rapporto', {}); $('#diag-rapporto-esito').textContent = 'Scritto in ' + r.file; } catch (e) { avviso(e); } });
  ['#avvio-accendi', '#cartelle-leggi', '#pan-avvia', '#pan-ferma', '#pan-stacca', '#pan-salva', '#anteprima-leggi', '#anteprima-rileggi'].forEach((id) => $(id).setAttribute('data-op', ''));
  let timer = null;
  window.addEventListener('resize', () => { clearTimeout(timer); timer = setTimeout(() => { if (vista === 'anteprima' && lineaDati) disegnaLinea().catch(() => {}); }, 200); });
}

collega();
collegaCerca();
collegaMostra();
collegaOrdine();
collegaCopie();
collegaLink();
aggiornaStato();
setInterval(() => { aggiornaStato(); if (vista === 'anteprima' && anteprima && !anteprima.pronta) caricaAnteprima().catch(() => {}); }, 2000);

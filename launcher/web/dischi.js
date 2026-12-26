'use strict';
// Pagina "Dischi": tutti gli HD e SSD conosciuti, collegati o no. Usa le funzioni di app.js.

let dischiDisegnati = '';
let ultimoStacco = null; // per "Riprova", se Windows dice che il disco è in uso

const GB = 1e9;
function grandezza(n) { // come la scrive chi vende i dischi: 1 TB, 512 GB
  const gb = n / GB;
  return gb >= 950 ? numeroCorto(gb / 1000) + ' TB' : Math.max(1, Math.round(gb)) + ' GB';
}
function numeroCorto(x) { return x.toLocaleString('it-IT', { maximumFractionDigits: 1 }); }

async function caricaDischi() {
  const r = await api('/api/dischi');
  if ($('#dischi-elenco form')) return; // si sta scrivendo un nome: non ridisegnare sotto le dita
  const disegno = JSON.stringify([r, inCorso()], (k, v) => (k === 'libero' ? Math.round(v / 1e8) : k === 'visto' && r.dischi.some((d) => d.collegato && d.visto === v) ? 0 : v));
  if (disegno === dischiDisegnati) return;
  dischiDisegnati = disegno;
  const box = $('#dischi-elenco');
  box.textContent = '';
  r.dischi.filter((d) => !d.ignorato).forEach((d) => box.appendChild(schedaDisco(d)));
  if (!box.children.length) box.appendChild(testo('p', 'Nessun disco esterno collegato.', 'scheda'));
  const ignorati = r.dischi.filter((d) => d.ignorato);
  const el = $('#dischi-ignorati');
  el.classList.toggle('nascosto', !ignorati.length);
  const ul = $('#dischi-ignorati ul');
  ul.textContent = '';
  ignorati.forEach((d) => {
    const li = testo('li');
    li.append(testo('span', d.titolo + (d.collegato ? ' (collegato) ' : ' ')), pulsante('Usalo di nuovo', () => suDisco('aggiungi', d), 'link'));
    ul.appendChild(li);
  });
  vistiDischi = r;
  disegnaOrdine();
  $('#dischi-pc').textContent = r.pc ? `Anteprime e database della galleria stanno su questo PC, sul disco ${r.pc.radice.slice(0, 2)}: ${peso(r.pc.libero)} liberi su ${grandezza(r.pc.grandezza || r.pc.totale)}.` : '';
}

// ---------- in che ordine riempire i dischi ----------

let vistiDischi = null;
let bozza = null; // l'elenco che si sta modificando, finché non si salva

function disegnaOrdine() {
  const r = vistiDischi;
  const per = new Map(r.dischi.map((d) => [d.seriale_volume, d]));
  const possibili = r.dischi.filter((d) => !d.nuovo && !d.ignorato && !d.gemelloDi && (d.esterno || d.inUso || d.casa) && (d.casa || !d.galleria));
  $('#dischi-ordine').classList.toggle('nascosto', !r.piuHD || possibili.length < 2);
  const ordine = bozza ? bozza.ordine : r.ordinati;
  const ol = $('#ordine-lista');
  ol.textContent = '';
  ordine.forEach((s, i) => {
    const d = per.get(s);
    if (!d) return;
    const li = testo('li');
    const nome = testo('div', null, 'ordine-nome');
    nome.append(testo('b', d.titolo), testo('span', ` · ${peso(d.libero)} liberi`, 'secondario piccolo'));
    if (d.inUso && r.accesa) nome.append(testo('span', 'riceve adesso', 'distintivo'));
    else if (!d.collegato) nome.append(testo('span', 'non collegato', 'distintivo'));
    const az = testo('div', null, 'riga');
    const muovi = (t, etichetta, da, a) => { const b = pulsante(t, () => { const o = [...ordine]; o.splice(a, 0, o.splice(da, 1)[0]); modifica(o); }, 'pulsante mini'); b.setAttribute('aria-label', etichetta + ' ' + d.titolo); return b; };
    if (i > 0) az.appendChild(muovi('↑', 'Sposta su', i, i - 1));
    if (i < ordine.length - 1) az.appendChild(muovi('↓', 'Sposta giù', i, i + 1));
    if (ordine.length > 1) az.appendChild(pulsante('Togli', () => modifica(ordine.filter((x) => x !== s)), 'link'));
    li.append(nome, az);
    ol.appendChild(li);
  });
  const agg = $('#ordine-aggiungi');
  const fuori = possibili.filter((d) => !ordine.includes(d.seriale_volume));
  agg.replaceChildren(new Option('Aggiungi un disco…', ''), ...fuori.map((d) => new Option(d.titolo + (d.collegato ? '' : ' (non collegato)'), d.seriale_volume)));
  agg.classList.toggle('nascosto', !fuori.length);
  if (document.activeElement !== $('#ordine-soglia')) $('#ordine-soglia').value = Math.round((bozza ? bozza.soglia : r.soglia) / 1e9);
  $('#ordine-salva').classList.toggle('nascosto', !bozza);
  $('#ordine-annulla').classList.toggle('nascosto', !bozza);
  $('#ordine-salva').disabled = inCorso() || !r.accesa;
  const nuovi = ordine.map((s) => per.get(s)).filter((d) => d && !d.casa);
  const nota = $('#ordine-nota');
  const frasi = [];
  if (nuovi.length) frasi.push(`Su ${nuovi.map((d) => d.titolo).join(' e ')} creo le cartelle "immich" e "_cloud-gallery". I file che ci sono già non si toccano.`);
  if (bozza && !r.accesa) frasi.push('Per salvare serve la galleria accesa.');
  nota.textContent = frasi.join(' ');
  nota.classList.toggle('nascosto', !bozza || !frasi.length);
}

function modifica(ordine, soglia) {
  bozza = { ordine: ordine || (bozza ? bozza.ordine : vistiDischi.ordinati), soglia: soglia || (bozza ? bozza.soglia : vistiDischi.soglia) };
  disegnaOrdine();
}

function collegaOrdine() {
  $('#ordine-aggiungi').addEventListener('change', (ev) => { if (ev.target.value) modifica([...(bozza ? bozza.ordine : vistiDischi.ordinati), ev.target.value]); });
  $('#ordine-soglia').addEventListener('input', (ev) => { const gb = Number(ev.target.value); if (gb > 0) modifica(null, gb * 1e9); });
  $('#ordine-annulla').addEventListener('click', () => { bozza = null; disegnaOrdine(); });
  $('#ordine-salva').addEventListener('click', async () => {
    try { await api('/api/ordine', bozza); bozza = null; dischiDisegnati = ''; await caricaDischi(); } catch (e) { avviso(e); }
  });
}

function schedaDisco(d) {
  const s = testo('article', null, 'scheda disco' + (d.collegato ? '' : ' staccato') + (d.nuovo ? ' nuovo' : ''));
  const testa = testo('div', null, 'disco-testa');
  const nome = testo('div');
  nome.append(testo('h3', d.titolo), testo('div', [d.modello, grandezza(d.totale), d.fs].filter(Boolean).join(' · '), 'secondario piccolo'));
  const pill = testo('span', null, 'pillola' + (d.collegato ? ' acceso' : ''));
  pill.append(testo('span', null, 'punto'), testo('span', d.collegato ? 'Collegato come ' + d.radice.replace(/\\$/, '') : 'Non collegato'));
  testa.append(nome, pill);
  s.appendChild(testa);

  const usato = d.totale > 0 ? 1 - d.libero / d.totale : 0;
  const barra = testo('div', null, 'barra' + (usato > 0.9 ? ' piena' : ''));
  const parte = testo('i');
  parte.style.width = Math.max(usato * 100, 0.5).toFixed(1) + '%';
  barra.appendChild(parte);
  barra.setAttribute('role', 'img');
  barra.setAttribute('aria-label', `Occupato al ${Math.round(usato * 100)} per cento`);
  const riga = testo('p', null, 'disco-spazio');
  riga.append(testo('b', peso(d.libero) + ' liberi'), testo('span', ` su ${peso(d.totale)}` + (usato > 0.9 ? ', è quasi pieno' : '') + (d.collegato ? '' : ', l\'ultima volta'), 'secondario'));
  s.append(barra, riga);

  const frasi = testo('ul', null, 'disco-usi');
  const frase = (t, c) => frasi.appendChild(testo('li', t, c));
  const mie = d.telefono ? ` Ce ne sono già ${numero.format(d.telefono)}.` : '';
  if (d.inUso) frase('Adesso le foto del telefono arrivano qui.' + mie);
  else if (d.casa) frase((d.ordine ? `È il ${d.ordine}º dell\'elenco di chi riceve le foto nuove.` : 'Non riceve più foto nuove.') + (d.telefono ? ` Ci sono ${numero.format(d.telefono)} foto e video del telefono.` : ''));
  else if (d.galleria) frase('Dentro c\'è un\'altra galleria: per aprirla fai doppio clic sul suo Avvia Galleria, dopo aver staccato questa.');
  if (d.gemelloDi) frase(`È il gemello di ${d.gemelloDi}: una copia uguale, che può prendere il suo posto.`);
  (d.copie || []).forEach((c) => frase(`Ha una copia su ${c.su}, aggiornata il ${data(c.quando, false)}.`));
  if (d.problema) frase(`Le foto nuove non possono andare qui: ${d.problema}. Riprovo tra un\'ora, o quando lo ricolleghi.`, 'avviso-testo');
  if (d.nuovo) frase('Non l\'ho mai visto prima. Sul disco non cambio nulla finché non scegli tu.');
  if (d.salute === 'buona') frase('Salute: buona, secondo Windows.');
  else if (d.salute === 'da controllare') frase('Salute: Windows lo segna da controllare. Vedi i Controlli.', 'avviso-testo');
  else if (d.salute === 'cattiva') frase('Salute: Windows dice che il disco si sta rompendo. Copia subito ciò che c\'è sopra.', 'avviso-testo');
  if (!d.collegato) frase('Visto l\'ultima volta il ' + data(d.visto) + '.');
  const cart = d.cartelle || [];
  if (d.tutto && d.inGalleria && !d.inUso) frase(`In galleria anche le sue vecchie foto: ${numero.format(d.inGalleria.foto)} foto e ${numero.format(d.inGalleria.video)} video.` + (d.collegato ? '' : ' Adesso si vedono le anteprime; gli originali tornano quando lo ricolleghi.'));
  if (cart.length) {
    const g = d.inGalleria;
    const quante = g ? `${numero.format(g.foto)} foto e ${numero.format(g.video)} video` : 'le foto';
    frase(`In galleria: ${quante} di ${cart.length === 1 ? 'una cartella' : cart.length + ' cartelle'}.` + (g && g.daLeggere ? ` ${numero.format(g.daLeggere)} ancora da leggere${d.collegato ? '' : ' quando lo ricolleghi'}.` : '') + (d.collegato ? '' : ' Adesso si vedono le anteprime; gli originali tornano quando lo ricolleghi.'));
  }
  if (!d.nuovo) frase(d.elencoDel ? `Cerca trova i suoi ${numero.format(d.file)} file, anche quando non è collegato. Elenco del ${data(d.elencoDel, false)}.` : 'Cerca non conosce ancora i suoi file.');
  if (frasi.children.length) s.appendChild(frasi);

  const az = testo('div', null, 'riga');
  const aggiungi = (t, f, classe) => { const b = pulsante(t, f, classe); if (classe !== 'link') { b.setAttribute('data-op', ''); b.disabled = inCorso(); } az.appendChild(b); return b; };
  if (d.nuovo) {
    aggiungi('Aggiungi ai miei dischi', () => suDisco('aggiungi', d), 'pulsante primario');
    aggiungi('Ignora', () => suDisco('ignora', d));
  }
  if (d.collegato && d.esterno) aggiungi('Stacca', () => stacca(d));
  if (!d.nuovo && d.collegato && !d.tutto && (d.casa || !d.galleria) && !d.gemelloDi) aggiungi((d.cartelle || []).length ? 'Foto in galleria' : 'Mostra le sue foto in galleria', () => apriMostra(d));
  if (!d.nuovo && d.collegato && !d.gemelloDi) aggiungi('Copia o sposta', () => apriCopia(d));
  if (!d.nuovo && d.collegato) aggiungi('Aggiorna l\'elenco', () => avviaOp('/api/dischi/elenco', { seriale: d.seriale_volume }), 'link');
  if (!d.nuovo) aggiungi('Cambia nome', () => rinomina(s, nome, d), 'link');
  if (!d.nuovo && !d.collegato && !d.inUso) aggiungi('Dimentica', () => { if (confirm(`Togliere "${d.titolo}" dall'elenco? Sul disco non cambia nulla, e se lo ricolleghi lo ritrovi come nuovo.`)) suDisco('dimentica', d); }, 'link');
  s.appendChild(az);
  return s;
}

async function suDisco(azione, d, altro = {}) {
  try {
    await api('/api/dischi/' + azione, { seriale: d.seriale_volume, ...altro });
    dischiDisegnati = '';
    await caricaDischi();
  } catch (e) { avviso(e); }
}

function stacca(d) {
  const altri = (vistiDischi ? vistiDischi.dischi : []).filter((x) => x.ordine && !x.inUso && x.collegato);
  if (d.inUso && !confirm(altri.length && vistiDischi.accesa
    ? `Le foto nuove passano su ${altri.sort((a, b) => a.ordine - b.ordine)[0].titolo}. La galleria si ferma qualche secondo e poi resta accesa. Continuo?`
    : 'Adesso le foto arrivano su questo HD: salvo la galleria e la spengo, poi lo stacco. Riparte da sola quando lo ricolleghi. Continuo?')) return;
  ultimoStacco = ['/api/dischi/stacca', { seriale: d.seriale_volume }];
  avviaOp(...ultimoStacco);
}

function rinomina(scheda, dove, d) {
  const f = document.createElement('form');
  f.className = 'campo';
  const i = document.createElement('input');
  i.type = 'text'; i.value = d.titolo; i.maxLength = 40;
  i.setAttribute('aria-label', 'Nome del disco');
  const chiudi = () => { f.remove(); dischiDisegnati = ''; caricaDischi().catch(avviso); };
  const annulla = pulsante('Annulla', chiudi);
  annulla.type = 'button';
  const salva = testo('button', 'Salva', 'pulsante primario');
  f.append(i, salva, annulla);
  f.addEventListener('submit', async (ev) => {
    ev.preventDefault();
    try { await api('/api/dischi/nome', { seriale: d.seriale_volume, titolo: i.value }); chiudi(); } catch (e) { avviso(e); }
  });
  dove.replaceChildren(f);
  i.focus(); i.select();
}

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
  $('#dischi-pc').textContent = r.pc ? `Anteprime e database della galleria stanno su questo PC, sul disco ${r.pc.radice.slice(0, 2)}: ${peso(r.pc.libero)} liberi su ${grandezza(r.pc.grandezza || r.pc.totale)}.` : '';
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
  if (d.inUso) frase('È l\'HD della galleria: qui arrivano le foto del telefono.');
  else if (d.galleria) frase('Dentro c\'è un\'altra galleria: per aprirla fai doppio clic sul suo Avvia Galleria, dopo aver staccato questa.');
  if (d.nuovo) frase('Non l\'ho mai visto prima. Sul disco non cambio nulla finché non scegli tu.');
  if (d.salute === 'buona') frase('Salute: buona, secondo Windows.');
  else if (d.salute === 'da controllare') frase('Salute: Windows lo segna da controllare. Vedi i Controlli.', 'avviso-testo');
  else if (d.salute === 'cattiva') frase('Salute: Windows dice che il disco si sta rompendo. Copia subito ciò che c\'è sopra.', 'avviso-testo');
  if (!d.collegato) frase('Visto l\'ultima volta il ' + data(d.visto) + '.');
  const cart = d.cartelle || [];
  if (cart.length && !d.inUso) {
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
  if (!d.nuovo && d.collegato && !d.inUso && !d.galleria) aggiungi((d.cartelle || []).length ? 'Foto in galleria' : 'Mostra le sue foto in galleria', () => apriMostra(d));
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
  if (d.inUso && !confirm('È l\'HD della galleria: la salvo e la spengo, poi lo stacco. Riparte da sola quando lo ricolleghi. Continuo?')) return;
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

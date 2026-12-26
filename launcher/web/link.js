'use strict';
// Pagina "Link": quali album condivisi si aprono anche da fuori casa. Usa le funzioni di app.js.
// Titoli e nomi arrivano da Immich: si inseriscono sempre come testo.

let linkDisegnati = '';
let vistiLink = null;

async function caricaLink() {
  const r = await api('/api/link');
  vistiLink = r;
  const disegno = JSON.stringify([r, inCorso()]);
  if (disegno === linkDisegnati) return; // non ridisegnare sotto le dita, o mentre si copia un indirizzo
  linkDisegnati = disegno;
  disegnaIngresso(r);
  const box = $('#link-elenco');
  const aperti = new Set([...box.querySelectorAll('details[open]')].map((d) => d.dataset.id));
  box.textContent = '';
  r.link.forEach((l) => box.appendChild(schedaLink(l, r, aperti.has(l.id))));
  if (!r.link.length) box.appendChild(testo('p', r.accesa ? 'In Immich non c\'è ancora nessun link condiviso: qui sotto c\'è scritto come si crea.' : 'Per vedere i link serve la galleria accesa.', 'scheda'));
  $('#link-gestisci').classList.toggle('nascosto', !r.gestisci);
  if (r.gestisci) $('#link-gestisci').href = r.gestisci;
  if (document.activeElement !== $('#link-limite')) $('#link-limite').value = r.limiteGB;
  $('#link-oggi').textContent = r.byteOggi ? ` Oggi: ${peso(r.byteOggi)}.` : '';
}

function disegnaIngresso(r) {
  const stati = {
    si: ['acceso', 'Raggiungibile da internet', 'Provato poco fa passando da internet.'],
    attesa: ['attesa', 'In attesa', 'Il nome nuovo può metterci qualche minuto ad arrivare su tutta internet. Questa pagina riprova da sola.'],
    no: ['errore', 'Non raggiungibile', ''],
  };
  const [colore, etichetta, frase] = r.attivo ? stati[r.daFuori] : ['', 'Spenti', 'Adesso da fuori casa non si apre nulla.'];
  $('#link-pillola').className = 'pillola ' + colore;
  $('#link-pillola').lastChild.textContent = etichetta;
  $('#link-indirizzo').textContent = r.attivo ? r.indirizzo : 'Nessuno';
  $('#link-spiega').textContent = frase + (r.attivo && !r.accesa ? ' La galleria è spenta: chi apre un link legge di riprovare più tardi.' : '');
  $('#link-problema').classList.toggle('nascosto', !r.problema);
  $('#link-problema').textContent = r.problema;
  $('#link-apri').classList.toggle('nascosto', r.attivo);
  $('#link-chiudi').classList.toggle('nascosto', !r.attivo);
  $('#link-apri').disabled = inCorso() || !!r.problema;
}

// cosaPuoFare: la stessa frase nella scheda e nella conferma, così si sa che cosa si sta aprendo.
function cosaPuoFare(l) {
  const f = ['vedere le foto'];
  if (l.scarica) f.push('scaricare gli originali');
  if (l.carica) f.push('caricarne altre');
  return f.length > 1 ? f.slice(0, -1).join(', ') + ' e ' + f[f.length - 1] : f[0];
}

function schedaLink(l, r, spiegato) {
  const s = testo('article', null, 'scheda disco' + (l.aperto && !l.scaduto ? '' : ' staccato'));
  const testa = testo('div', null, 'disco-testa');
  const nome = testo('div');
  const quante = `${numero.format(l.foto)} foto e video`;
  nome.append(testo('h3', l.titolo || (l.singole ? 'Foto scelte' : 'Album senza nome')), testo('div', `${quante} · creato il ${data(l.creato, false)}`, 'secondario piccolo'));
  const pill = testo('span', null, 'pillola' + (l.scaduto ? '' : l.aperto ? (r.attivo ? ' acceso' : ' attesa') : ''));
  pill.append(testo('span', null, 'punto'), testo('span', l.scaduto ? 'Scaduto' : l.aperto ? (r.attivo ? 'Aperto a chi è fuori casa' : 'Aperto, ma i link pubblici sono spenti') : 'Chiuso da fuori casa'));
  testa.append(nome, pill);
  s.appendChild(testa);

  const frasi = testo('ul', null, 'disco-usi');
  const frase = (t, c) => frasi.appendChild(testo('li', t, c));
  const facile = l.nome && !l.password;
  if (facile) frase(`Il nome "${l.nome}" si può indovinare e non c'è una password: aggiungila in Immich.`, 'avviso-testo');
  else frase(l.password ? 'Chiede la password.' : 'Senza password: chi ha il link entra.');
  frase('Chi lo apre può ' + cosaPuoFare(l) + '.');
  if (l.dati) frase('Vede anche la data e il luogo degli scatti, sulla mappa.');
  if (!l.scaduto) frase(new Date(l.scadenza).getFullYear() > 1 ? 'Scade il ' + data(l.scadenza) + '.' : 'Non scade.');
  const u = l.uso;
  if (u && u.visite) frase(`Aperto ${u.visite === 1 ? 'una volta' : numero.format(u.visite) + ' volte'}, l'ultima il ${data(u.ultima)}.`);
  if (u && u.scaricati) frase(`Scaricati: ${numero.format(u.scaricati)} file, ${peso(u.byte_scaricati)}.`);
  if (u && u.caricati) frase(`Caricati da fuori: ${numero.format(u.caricati)} file, ${peso(u.byte_caricati)}, l'ultimo il ${data(u.ultimo_carico)}.`);
  s.appendChild(frasi);

  if (l.indirizzo) {
    const riga = testo('div', null, 'campo indirizzo-link');
    const i = document.createElement('input');
    i.type = 'text'; i.readOnly = true; i.value = l.indirizzo;
    i.setAttribute('aria-label', 'Indirizzo da mandare');
    i.addEventListener('focus', () => i.select());
    const copia = pulsante('Copia', async () => {
      try { await navigator.clipboard.writeText(l.indirizzo); } catch (e) { i.focus(); document.execCommand('copy'); }
      copia.textContent = 'Copiato'; setTimeout(() => { copia.textContent = 'Copia'; }, 2000);
    }, 'pulsante primario');
    riga.append(i, copia);
    s.appendChild(riga);
    const d = document.createElement('details');
    d.dataset.id = l.id; d.open = spiegato;
    const q = testo('div', null, 'qr-link');
    q.innerHTML = l.qr; // SVG generato dal launcher
    d.append(testo('summary', 'Mostra il QR'), q);
    s.appendChild(d);
  }

  const az = testo('div', null, 'riga');
  const aggiungi = (t, f, classe) => { const b = pulsante(t, f, classe); b.setAttribute('data-op', ''); b.disabled = inCorso(); az.appendChild(b); };
  if (l.aperto) aggiungi('Chiudi da fuori casa', () => suLink('spegni', { id: l.id }));
  else if (!l.scaduto && r.attivo) aggiungi('Apri a chi è fuori casa', () => apriLink(l), 'pulsante primario');
  if (az.children.length) s.appendChild(az);
  return s;
}

function apriLink(l) {
  const righe = [`Da adesso chi ha questo link${l.password ? ' e la password' : ''} può ${cosaPuoFare(l)}, da qualunque posto.`];
  if (l.dati) righe.push('Vede anche data e luogo degli scatti. Per nasconderli, togli "Mostra metadati" al link in Immich.');
  if (l.carica) righe.push('Le foto caricate da altri entrano anche nella tua galleria.');
  if (l.nome && !l.password) righe.push(`ATTENZIONE: il nome "${l.nome}" si può indovinare e non c'è una password. Chiunque lo provi vede le foto.`);
  if (confirm(righe.join('\n\n') + '\n\nLo apro?')) suLink('accendi', { id: l.id });
}

async function suLink(azione, corpo) {
  try {
    await api('/api/link/' + azione, corpo);
    linkDisegnati = '';
    await caricaLink();
  } catch (e) { avviso(e); }
}

function collegaLink() {
  $('#link-apri').addEventListener('click', () => {
    if (confirm('Questo PC avrà un indirizzo su internet, tramite Tailscale. Si apriranno solo i link che accendi in questa pagina.\n\nLa galleria si ferma qualche secondo. Continuo?')) avviaOp('/api/link/apri');
  });
  $('#link-chiudi').addEventListener('click', () => {
    if (confirm('Da fuori casa non si aprirà più nessun link, nemmeno quelli già mandati. Riaccendendoli tornano a funzionare.\n\nLa galleria si ferma qualche secondo. Continuo?')) avviaOp('/api/link/chiudi');
  });
  $('#link-limite').addEventListener('change', (ev) => suLink('limite', { gb: Number(ev.target.value) }));
}

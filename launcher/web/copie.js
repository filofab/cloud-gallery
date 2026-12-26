'use strict';
// Pagina "Copie": seconda copia, gemello e spostamenti da un disco a un altro. Usa le funzioni di app.js.

const nuova = { da: '', a: '', modo: 'copia', cosa: 'galleria', cartelle: new Set(), anni: new Set(), auto: true };
let copieDisegnate = '';
let copieDischi = [];
let stimaGiro = 0;

const NOMI_TIPO = { copia: 'Copia di', gemello: 'Gemello di', 'sposta-telefono': 'Foto spostate da', 'sposta-cartelle': 'Cartelle spostate da' };

function tempo(s) {
  if (!s) return '';
  if (s < 90) return 'circa un minuto';
  if (s < 3600) return `circa ${Math.round(s / 60)} minuti`;
  const h = s / 3600;
  return h < 1.5 ? 'circa un\'ora' : `circa ${numeroCorto(Math.round(h * 2) / 2)} ore`;
}

async function caricaCopie(prima) {
  const [c, d] = await Promise.all([api('/api/copie'), api('/api/dischi')]);
  copieDischi = d.dischi;
  disegnaAvanzamento(c.ora, c.lavori);
  const disegno = JSON.stringify([c.lavori, c.ora && c.ora.id, d.dischi.map((x) => [x.seriale_volume, x.titolo, x.collegato]), inCorso()]);
  if (disegno !== copieDisegnate) {
    copieDisegnate = disegno;
    const box = $('#copie-elenco');
    box.textContent = '';
    c.lavori.forEach((l) => box.appendChild(schedaCopia(l, c.ora)));
  }
  $('#copie-nuova').classList.toggle('nascosto', !!c.ora);
  if (prima === true) await disegnaNuova();
}

const titolo = (s) => (copieDischi.find((d) => d.seriale_volume === s) || { titolo: 'un disco non più in elenco' }).titolo;
const collegato = (s) => copieDischi.some((d) => d.seriale_volume === s && d.collegato);

function disegnaAvanzamento(ora, lavori) {
  const box = $('#copie-ora');
  box.classList.toggle('nascosto', !ora);
  if (!ora) return;
  const l = lavori.find((x) => x.id === ora.id);
  $('#copie-ora-titolo').textContent = l ? `${NOMI_TIPO[l.tipo]} ${titolo(l.da)} su ${titolo(l.a)}` : 'Copia in corso';
  const parte = ora.byteTot ? ora.byte / ora.byteTot : 0;
  $('#copie-ora-barra i').style.width = (parte * 100).toFixed(1) + '%';
  const frasi = [];
  if (ora.fase === 'copio') {
    frasi.push(ora.fileTot ? `${numero.format(ora.file)} di ${numero.format(ora.fileTot)} file, ${peso(ora.byte)} di ${peso(ora.byteTot)}` : 'È già tutto a posto');
    if (ora.secondi) frasi.push(`manca ${tempo(ora.secondi)}`);
  } else frasi.push(ora.fase.charAt(0).toUpperCase() + ora.fase.slice(1) + '…');
  $('#copie-ora-testo').textContent = frasi.join(' · ');
  $('#copie-ora-file').textContent = ora.attesa || ora.corrente || '';
}

function schedaCopia(l, ora) {
  const s = testo('article', null, 'scheda disco');
  const testa = testo('div', null, 'disco-testa');
  const nome = testo('div');
  nome.append(testo('h3', `${NOMI_TIPO[l.tipo]} ${titolo(l.da)}`), testo('div', 'su ' + titolo(l.a) + (l.dove ? `, nella cartella "${l.dove}"` : ''), 'secondario piccolo'));
  const sposta = l.tipo.startsWith('sposta');
  const qui = ora && ora.id === l.id;
  const [stato, classe] = qui ? ['In corso', 'attesa'] : l.errore ? ['Non finita', 'errore'] : l.pausa ? ['Ferma', 'attesa'] : l.inCorso ? ['Da finire', 'attesa'] : [sposta ? 'Fatto' : 'Aggiornata', 'acceso'];
  const pill = testo('span', null, 'pillola ' + classe);
  pill.append(testo('span', null, 'punto'), testo('span', stato));
  testa.append(nome, pill);
  s.appendChild(testa);
  const ul = testo('ul', null, 'disco-usi');
  const frase = (t, c) => ul.appendChild(testo('li', t, c));
  const mai = !l.ultima || l.ultima.startsWith('0001');
  if (l.file) frase(`${numero.format(l.file)} file, ${peso(l.byte)}, tutti riletti e confrontati.` + (l.giaLi ? ` ${numero.format(l.giaLi)} c'erano già su quel disco, uguali: non li ho ricopiati.` : ''));
  if (l.anni && l.anni.length) frase('Foto del telefono: ' + l.anni.join(', ') + '.');
  if (l.cartelle && l.cartelle.length) frase(([...l.cartelle].sort().join('|') === '_cloud-gallery|immich' ? 'Solo la galleria: foto del telefono, account, album e volti.' : 'Cartelle: ' + l.cartelle.join(', ') + '.'));
  if (!mai) frase((sposta ? 'Finito il ' : 'Ultimo aggiornamento: ') + data(l.ultima) + '.');
  if (!sposta && !l.riletta.startsWith('0001')) frase('Riletta tutta il ' + data(l.riletta) + (l.rovinati ? `: ${numero.format(l.rovinati)} file rovinati, ricopiati dall'originale.` : ': nessun file rovinato.'));
  if (l.tolti) frase(`${numero.format(l.tolti)} file non ci sono più sull'originale: nella copia restano.`);
  if (l.liberabili) frase(`Gli originali sono ancora su ${titolo(l.da)}: ${numero.format(l.liberabili)} file, ${peso(l.liberaByte)}. La galleria non li usa più.`);
  if (l.errore) frase(l.errore.charAt(0).toUpperCase() + l.errore.slice(1) + '.', 'avviso-testo');
  if (l.inCorso && !qui && !l.pausa) frase('Riprende da sola quando i due dischi sono collegati.');
  s.appendChild(ul);
  if (l.nonLettiN) {
    const d = document.createElement('details');
    d.appendChild(testo('summary', l.nonLettiN === 1 ? 'Un file non copiato' : `${numero.format(l.nonLettiN)} file non copiati`, 'avviso-testo'));
    d.style.marginBottom = '12px';
    const e = testo('ul', null, 'istruzioni');
    (l.nonLetti || []).forEach((x) => e.appendChild(testo('li', x, 'piccolo')));
    d.appendChild(e);
    s.appendChild(d);
  }
  const az = testo('div', null, 'riga');
  const pronti = collegato(l.da) && collegato(l.a) && !ora;
  const aggiungi = (t, f, classe) => { const b = pulsante(t, f, classe); if (classe !== 'link') b.disabled = inCorso() || !pronti; az.appendChild(b); return b; };
  if (!qui) {
    if (l.inCorso || l.pausa || l.errore) aggiungi('Riprendi', () => suCopia('aggiorna', l), 'pulsante primario');
    else if (!sposta) aggiungi('Aggiorna adesso', () => suCopia('aggiorna', l));
    if (l.liberabili) aggiungi(`Libera ${peso(l.liberaByte)} su ${titolo(l.da)}`, () => liberaOriginali(l), 'pulsante pericolo');
    if (l.tipo === 'gemello' && !mai) aggiungi('Usalo al posto dell\'originale', () => usaGemello(l)).disabled = inCorso() || !!ora || !collegato(l.a);
    if (!sposta && !mai) aggiungi('Rileggi tutta la copia', () => { if (confirm('Rileggo ogni file della copia e lo confronto. Con molte foto servono ore, e puoi fermarla quando vuoi. Comincio?')) suCopia('ricontrolla', l); }, 'link');
    aggiungi('Togli dall\'elenco', () => { if (confirm(sposta ? 'Tolgo questa voce dall\'elenco. I file restano dove sono' + (l.liberabili ? ', anche gli originali: da qui non potrai più liberarne lo spazio.' : '.') : 'Tolgo questa voce dall\'elenco. I file copiati restano dove sono, ma non verranno più aggiornati.')) suCopia('togli', l); }, 'link');
  }
  s.appendChild(az);
  if (!sposta) {
    const lab = testo('label', null, 'interruttore piccolo');
    const cb = document.createElement('input');
    cb.type = 'checkbox'; cb.checked = l.auto;
    cb.addEventListener('change', () => suCopia('auto', l));
    lab.append(cb, document.createTextNode(' Tienila aggiornata da sola quando i due dischi sono collegati'));
    lab.style.marginTop = '12px';
    s.appendChild(lab);
  }
  return s;
}

async function suCopia(azione, l, altro = {}) {
  try { await api('/api/copie/' + azione, { id: l.id, ...altro }); copieDisegnate = ''; await caricaCopie(); } catch (e) { avviso(e); }
}

function liberaOriginali(l) {
  if (!confirm(`Cancello da ${titolo(l.da)} ${numero.format(l.liberabili)} file (${peso(l.liberaByte)}).\n\nLe copie su ${titolo(l.a)} sono state rilette e sono identiche, e la galleria usa già quelle. Dopo, però, quelle foto staranno su un disco solo.\n\nNon si può annullare. Continuo?`)) return;
  avviaOp('/api/copie/libera', { id: l.id, quanti: l.liberabili });
}

function usaGemello(l) {
  const c = collegato(l.da);
  if (!confirm(`Da adesso la galleria userà ${titolo(l.a)} al posto di ${titolo(l.da)}.\n\n` + (c ? 'Prima copio le ultime novità e le rileggo. Se l\'originale è quello in uso, la galleria resta spenta per qualche minuto.' : `${titolo(l.da)} non è collegato: ciò che è arrivato dopo l'ultima copia non ci sarà.`) + ' Sull\'originale non cancello nulla.\n\nContinuo?')) return;
  avviaOp('/api/copie/usa', { id: l.id });
}

// ---------- nuova copia ----------

function apriCopia(d) { nuova.da = d.seriale_volume; nuova.cartelle.clear(); nuova.anni.clear(); mostra('copie'); }

async function disegnaNuova() {
  const buoni = copieDischi.filter((d) => d.collegato && !d.ignorato);
  const metti = (id, voci, valore) => { const s = $(id); s.replaceChildren(new Option('Scegli…', ''), ...voci.map((d) => new Option(`${d.titolo} (${peso(d.libero)} liberi)`, d.seriale_volume))); s.value = voci.some((d) => d.seriale_volume === valore) ? valore : ''; return s.value; };
  if (!nuova.da) nuova.da = (buoni.find((d) => d.inUso) || {}).seriale_volume || '';
  nuova.da = metti('#copia-da', buoni.filter((d) => !d.gemelloDi), nuova.da);
  const arrivi = buoni.filter((d) => d.seriale_volume !== nuova.da && d.esterno);
  if (!nuova.a && arrivi.length === 1) nuova.a = arrivi[0].seriale_volume;
  nuova.a = metti('#copia-a', arrivi, nuova.a);
  $('#copia-senza').classList.toggle('nascosto', arrivi.length > 0);
  const sposta = nuova.modo === 'sposta';
  if (sposta && !['anni', 'cartelle'].includes(nuova.cosa)) nuova.cosa = 'anni';
  if (!sposta && !['tutto', 'galleria', 'cartelle'].includes(nuova.cosa)) nuova.cosa = 'galleria';
  const partenza = copieDischi.find((d) => d.seriale_volume === nuova.da);
  const ha = partenza && (partenza.casa || partenza.inUso);
  if (!ha && nuova.cosa === 'galleria') nuova.cosa = 'tutto';
  if (!ha && nuova.cosa === 'anni') nuova.cosa = 'cartelle';
  $$('input[name=copia-modo]').forEach((r) => { r.checked = r.value === nuova.modo; });
  $$('input[name=copia-cosa]').forEach((r) => { r.checked = r.value === nuova.cosa; });
  $('#copia-scelte').classList.toggle('nascosto', nuova.modo === 'gemello');
  const vedi = { tutto: !sposta, galleria: !sposta && ha, anni: sposta && ha, cartelle: true };
  Object.entries(vedi).forEach(([k, v]) => $('#copia-cosa-' + k).classList.toggle('nascosto', !v));
  $('#copia-auto-riga').classList.toggle('nascosto', sposta);
  $('#copia-auto').checked = nuova.auto;
  $('#copia-albero').classList.toggle('nascosto', nuova.cosa !== 'cartelle' || nuova.modo === 'gemello');
  $('#copia-anni').classList.toggle('nascosto', nuova.cosa !== 'anni' || !sposta);
  if (nuova.da && nuova.modo !== 'gemello' && nuova.cosa === 'cartelle') await disegnaAlberoCopia($('#copia-albero'), '');
  if (nuova.da && sposta && nuova.cosa === 'anni') await disegnaAnni();
  await stimaCopia();
}

async function disegnaAnni() {
  const box = $('#copia-anni');
  const anni = await api('/api/copie/anni?seriale=' + encodeURIComponent(nuova.da));
  box.textContent = '';
  if (!anni.length) box.appendChild(testo('p', 'Su questo disco non ci sono foto del telefono.', 'secondario'));
  anni.forEach((x) => {
    const lab = testo('label', null, 'spunta');
    const cb = document.createElement('input');
    cb.type = 'checkbox'; cb.checked = nuova.anni.has(x.anno);
    cb.addEventListener('change', () => { if (cb.checked) nuova.anni.add(x.anno); else nuova.anni.delete(x.anno); stimaCopia().catch(avviso); });
    lab.append(cb, testo('b', x.anno), testo('span', `${numero.format(x.file)} file, ${peso(x.byte)}`, 'secondario piccolo'));
    box.appendChild(lab);
  });
}

async function disegnaAlberoCopia(ul, dentro) {
  const r = await api(`/api/copie/cartelle?seriale=${encodeURIComponent(nuova.da)}&dentro=${encodeURIComponent(dentro)}`);
  ul.textContent = '';
  if (!r.pronto) { ul.appendChild(testo('li', 'Prima serve l\'elenco dei file di questo disco: leggilo dalla pagina Dischi, con Aggiorna l\'elenco.')); return; }
  const mie = new Set(['immich', '_cloud-gallery']);
  r.voci.filter((v) => !(nuova.modo === 'sposta' && !dentro && mie.has(v.nome.toLowerCase()))).forEach((v) => {
    const li = testo('li');
    const lab = testo('label');
    const cb = document.createElement('input');
    cb.type = 'checkbox';
    const sopra = () => [...nuova.cartelle].some((s) => v.rel !== s && v.rel.startsWith(s + '/'));
    const segna = () => { cb.checked = nuova.cartelle.has(v.rel) || sopra(); cb.disabled = sopra(); };
    segna();
    li.addEventListener('ridisegna', segna);
    cb.addEventListener('change', () => {
      if (cb.checked) { [...nuova.cartelle].forEach((s) => { if (s.startsWith(v.rel + '/')) nuova.cartelle.delete(s); }); nuova.cartelle.add(v.rel); } else nuova.cartelle.delete(v.rel);
      $$('#copia-albero li').forEach((x) => x.dispatchEvent(new Event('ridisegna')));
      stimaCopia().catch(avviso);
    });
    lab.append(cb, testo('span', v.nome), testo('span', `${peso(v.byte)} · ${numero.format(v.file)} file`, 'peso'));
    li.appendChild(lab);
    if (v.dir) {
      const apri = testo('button', 'mostra le sottocartelle', 'apri');
      let sotto = null;
      apri.type = 'button';
      apri.addEventListener('click', async () => {
        if (!sotto) { sotto = testo('ul', null, 'albero nascosto'); li.appendChild(sotto); await disegnaAlberoCopia(sotto, v.rel).catch(avviso); }
        sotto.classList.toggle('nascosto');
        apri.textContent = sotto.classList.contains('nascosto') ? 'mostra le sottocartelle' : 'nascondi le sottocartelle';
      });
      li.appendChild(apri);
    }
    ul.appendChild(li);
  });
}

function richiesta() {
  const r = { da: nuova.da, a: nuova.a, auto: nuova.auto };
  if (nuova.modo === 'gemello') return { ...r, tipo: 'gemello' };
  if (nuova.modo === 'sposta') return nuova.cosa === 'anni' ? { ...r, tipo: 'sposta-telefono', anni: [...nuova.anni] } : { ...r, tipo: 'sposta-cartelle', cartelle: [...nuova.cartelle] };
  return { ...r, tipo: 'copia', cartelle: nuova.cosa === 'tutto' ? [] : nuova.cosa === 'galleria' ? ['immich', '_cloud-gallery'] : [...nuova.cartelle] };
}

async function stimaCopia() {
  const giro = ++stimaGiro;
  const box = $('#copia-riepilogo');
  const vai = $('#copia-vai');
  vai.disabled = true;
  box.classList.remove('avviso');
  const r = richiesta();
  const manca = !r.da || !r.a ? 'Scegli i due dischi.' : r.tipo === 'sposta-telefono' && !r.anni.length ? 'Scegli almeno un anno.' : (r.tipo === 'sposta-cartelle' || nuova.cosa === 'cartelle') && nuova.modo !== 'gemello' && !(r.cartelle || []).length ? 'Scegli almeno una cartella.' : '';
  if (manca) { box.textContent = manca; return; }
  box.textContent = 'Faccio i conti…';
  let s;
  try { s = await api('/api/copie/stima', r); } catch (e) { if (giro === stimaGiro) { box.textContent = e.message; box.classList.add('avviso'); } return; }
  if (giro !== stimaGiro) return;
  const frasi = [`${numero.format(s.file)} file, ${peso(s.byte)}.`];
  if (s.giaLi) frasi.push(`${numero.format(s.giaLi)} sembrano esserci già su ${titolo(r.a)}: li confronto e, se sono uguali, non li ricopio.`);
  frasi.push(`Da copiare: ${peso(s.daFare)}. Liberi: ${peso(s.libero)}.`);
  if (s.problema) frasi.push(s.problema.charAt(0).toUpperCase() + s.problema.slice(1) + '.');
  else if (s.byte > 100e9) frasi.push('Con un hard disk servono ore: puoi fermarla quando vuoi, riprende da dov\'era.');
  if (!s.problema && nuova.modo === 'copia' && s.vuoto && nuova.cosa === 'tutto') frasi.push('Quel disco è vuoto: con un gemello potrebbe anche prendere il posto dell\'originale.');
  box.textContent = frasi.join(' ');
  box.classList.toggle('avviso', !!s.problema);
  vai.disabled = !!s.problema || inCorso();
}

function collegaCopie() {
  $('#copia-da').addEventListener('change', (ev) => { nuova.da = ev.target.value; nuova.cartelle.clear(); nuova.anni.clear(); disegnaNuova().catch(avviso); });
  $('#copia-a').addEventListener('change', (ev) => { nuova.a = ev.target.value; stimaCopia().catch(avviso); });
  $$('input[name=copia-modo]').forEach((r) => r.addEventListener('change', () => { nuova.modo = r.value; disegnaNuova().catch(avviso); }));
  $$('input[name=copia-cosa]').forEach((r) => r.addEventListener('change', () => { nuova.cosa = r.value; disegnaNuova().catch(avviso); }));
  $('#copia-auto').addEventListener('change', (ev) => { nuova.auto = ev.target.checked; });
  $('#copia-vai').addEventListener('click', async () => {
    $('#copia-vai').disabled = true;
    try { await api('/api/copie/avvia', richiesta()); nuova.cartelle.clear(); nuova.anni.clear(); copieDisegnate = ''; await caricaCopie(); window.scrollTo(0, 0); } catch (e) { avviso(e); stimaCopia().catch(() => {}); }
  });
  $('#copie-ferma').addEventListener('click', async () => { const c = await api('/api/copie').catch(() => null); if (c && c.ora) await suCopia('ferma', { id: c.ora.id }); });
}

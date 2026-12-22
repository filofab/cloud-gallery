'use strict';
// Grafici del launcher, disegnati a mano in SVG (nessuna libreria da internet).
// Regole: colonne sottili (max 24 px) con angoli arrotondati solo in cima, 2 px di vuoto tra i pezzi,
// linee da 2 px, griglia sottile e piena, testo sempre nei colori del testo, suggerimento al passaggio.

const Grafico = (() => {
  const NS = 'http://www.w3.org/2000/svg';
  const TIPI = [
    { nome: 'Foto', colore: 'var(--foto)' },
    { nome: 'Video', colore: 'var(--video)' },
    { nome: 'Altri file', colore: 'var(--altro)' },
  ];
  const MESI = ['gen', 'feb', 'mar', 'apr', 'mag', 'giu', 'lug', 'ago', 'set', 'ott', 'nov', 'dic'];
  const numero = new Intl.NumberFormat('it-IT');
  const decimale = new Intl.NumberFormat('it-IT', { maximumFractionDigits: 1 });
  const UNITA = [['byte', 1], ['KB', 1024], ['MB', 1024 ** 2], ['GB', 1024 ** 3], ['TB', 1024 ** 4]];

  function el(tag, attr, padre) {
    const e = document.createElementNS(NS, tag);
    for (const k in attr) e.setAttribute(k, attr[k]);
    if (padre) padre.appendChild(e);
    return e;
  }

  function peso(b) {
    if (!b) return '0';
    let u = UNITA[0];
    for (const x of UNITA) if (b >= x[1]) u = x;
    const v = b / u[1];
    return (v >= 100 ? numero.format(Math.round(v)) : decimale.format(v)) + ' ' + u[0];
  }

  function somma(c) { return c.byte[0] + c.byte[1] + c.byte[2]; }
  function file(c) { return c.file[0] + c.file[1] + c.file[2]; }

  // scala dell'asse verticale: numeri tondi nell'unità giusta
  function scala(max) {
    if (max <= 0) max = 1024 ** 2;
    let u = UNITA[1];
    for (const x of UNITA) if (max >= x[1]) u = x;
    const v = max / u[1];
    const grezzo = v / 4;
    const p = Math.pow(10, Math.floor(Math.log10(grezzo)));
    const passo = [1, 2, 2.5, 5, 10].map((m) => m * p).find((s) => s >= grezzo);
    const tacche = [];
    for (let t = 0; t <= v + 1e-9 || tacche.length < 2; t += passo) tacche.push(t);
    if (tacche[tacche.length - 1] < v) tacche.push(tacche[tacche.length - 1] + passo);
    return { unita: u, tacche, massimo: tacche[tacche.length - 1] * u[1] };
  }

  function etichettaBreve(c, granularita, precedente) {
    const [a, m, g] = c.da.split('-').map(Number);
    if (granularita === 'anno') return String(a);
    if (granularita === 'mese') {
      const cambiaAnno = !precedente || precedente.slice(0, 4) !== c.da.slice(0, 4);
      return cambiaAnno ? MESI[m - 1] + ' ' + a : MESI[m - 1];
    }
    return g + ' ' + MESI[m - 1];
  }

  function testoPeriodo(c, granularita) {
    const [a, m, g] = c.da.split('-').map(Number);
    const [a2, m2, g2] = c.a.split('-').map(Number);
    if (granularita === 'giorno') return g + ' ' + MESI[m - 1] + ' ' + a;
    const intero = granularita === 'mese' ? g === 1 && (new Date(Date.UTC(a2, m2, 0)).getUTCDate() === g2) : (m === 1 && g === 1 && m2 === 12 && g2 === 31);
    const base = granularita === 'mese' ? MESI[m - 1] + ' ' + a : String(a);
    return intero ? base : base + ' (dal ' + g + ' ' + MESI[m - 1] + ' al ' + g2 + ' ' + MESI[m2 - 1] + ')';
  }

  // colonna con gli angoli arrotondati solo in cima, squadrata sulla linea di base
  function colonnaArrotondata(x, y, w, h, r) {
    r = Math.min(r, w / 2, h);
    return `M${x},${y + h}V${y + r}Q${x},${y} ${x + r},${y}H${x + w - r}Q${x + w},${y} ${x + w},${y + r}V${y + h}Z`;
  }

  function suggerimento(cont) {
    let s = cont.querySelector('.suggerimento');
    if (!s) { s = document.createElement('div'); s.className = 'suggerimento nascosto'; cont.appendChild(s); }
    return s;
  }

  function riempiSuggerimento(s, titolo, c) {
    s.textContent = '';
    const t = document.createElement('div'); t.className = 'periodo'; t.textContent = titolo; s.appendChild(t);
    TIPI.forEach((tipo, i) => {
      const r = document.createElement('div'); r.className = 'r';
      const k = document.createElement('span'); k.className = 'chiave-linea'; k.style.background = tipo.colore;
      const n = document.createElement('span'); n.textContent = tipo.nome + ' (' + numero.format(c.file[i]) + ')';
      const v = document.createElement('b'); v.textContent = peso(c.byte[i]);
      r.append(k, n, v); s.appendChild(r);
    });
    const tot = document.createElement('div'); tot.className = 'tot';
    const a = document.createElement('span'); a.textContent = 'Totale, ' + numero.format(file(c)) + ' file';
    const b = document.createElement('b'); b.textContent = peso(somma(c));
    tot.append(a, b); s.appendChild(tot);
  }

  // Linea del tempo: colonne impilate (foto, video, altro) o tre linee.
  function linea(cont, dati, opz) {
    const vecchio = cont.querySelector('svg'); if (vecchio) vecchio.remove();
    const W = Math.max(320, cont.clientWidth);
    const m = { s: 64, d: 14, a: 10, b: 30 };
    const H = 240;
    const pw = W - m.s - m.d;
    const col = dati.colonne;
    const n = col.length;
    const svg = el('svg', { viewBox: `0 0 ${W} ${H + m.a + m.b}`, height: H + m.a + m.b, role: 'img', 'aria-label': 'Peso dei file per ' + dati.granularita });
    cont.insertBefore(svg, cont.firstChild);
    const massimo = opz.forma === 'linea' ? Math.max(0, ...col.map((c) => Math.max(...c.byte))) : Math.max(0, ...col.map(somma));
    const sc = scala(massimo);
    const y = (v) => m.a + H - (v / sc.massimo) * H;
    // griglia e asse
    const griglia = el('g', { class: 'asse' }, svg);
    sc.tacche.forEach((t) => {
      const yy = Math.round(y(t * sc.unita[1])) + 0.5;
      el('line', { x1: m.s, x2: W - m.d, y1: yy, y2: yy, stroke: t === 0 ? 'var(--asse)' : 'var(--griglia)', 'stroke-width': 1 }, griglia);
      const tx = el('text', { x: m.s - 8, y: yy + 4, 'text-anchor': 'end' }, griglia);
      tx.textContent = t === 0 ? '0' : decimale.format(t) + ' ' + sc.unita[0];
    });
    const banda = pw / Math.max(1, n);
    const xc = (i) => m.s + banda * i + banda / 2;
    // etichette in basso: poche, mai sovrapposte
    const ogni = Math.max(1, Math.ceil(n / Math.max(1, Math.floor(pw / 74))));
    let prec = null;
    for (let i = 0; i < n; i += ogni) {
      const tx = el('text', { x: xc(i), y: m.a + H + 18, 'text-anchor': 'middle' }, griglia);
      tx.textContent = etichettaBreve(col[i], dati.granularita, prec);
      prec = col[i].da;
    }
    const sfondo = el('rect', { x: 0, y: m.a, width: banda, height: H, fill: 'var(--superficie-2)', opacity: 0 }, svg);
    const segni = el('g', {}, svg);
    if (opz.forma === 'linea') {
      TIPI.forEach((tipo, k) => {
        const punti = col.map((c, i) => `${xc(i).toFixed(1)},${y(c.byte[k]).toFixed(1)}`);
        if (n === 1) punti.push(punti[0]);
        el('path', { d: 'M' + punti.join('L'), fill: 'none', stroke: tipo.colore, 'stroke-width': 2, 'stroke-linejoin': 'round', 'stroke-linecap': 'round' }, segni);
        el('circle', { cx: xc(n - 1), cy: y(col[n - 1].byte[k]), r: 4, fill: tipo.colore, stroke: 'var(--superficie)', 'stroke-width': 2 }, segni);
      });
    } else {
      const bw = Math.max(1, Math.min(24, banda * 0.72));
      col.forEach((c, i) => {
        const x = xc(i) - bw / 2;
        let base = m.a + H;
        const pezzi = [0, 1, 2].filter((k) => c.byte[k] > 0);
        pezzi.forEach((k, j) => {
          const h = (c.byte[k] / sc.massimo) * H;
          const ultimo = j === pezzi.length - 1;
          const alto = base - h;
          const hv = ultimo ? h : Math.max(0.6, h - 2); // 2 px di vuoto sopra ogni pezzo che ne ha un altro sopra
          if (ultimo) el('path', { d: colonnaArrotondata(x, alto, bw, Math.max(0.6, h), 4), fill: TIPI[k].colore }, segni);
          else el('rect', { x, y: base - hv, width: bw, height: hv, fill: TIPI[k].colore }, segni);
          base = alto;
        });
      });
    }
    // strato del passaggio: una banda intera per colonna, più grande del segno
    const croce = el('line', { y1: m.a, y2: m.a + H, stroke: 'var(--asse)', 'stroke-width': 1, opacity: 0 }, svg);
    const puntiAttivi = TIPI.map((t) => el('circle', { r: 4, fill: t.colore, stroke: 'var(--superficie)', 'stroke-width': 2, opacity: 0 }, svg));
    const strato = el('rect', { x: m.s, y: m.a, width: pw, height: H, fill: 'transparent', style: 'cursor:zoom-in' }, svg);
    const sugg = suggerimento(cont);
    let attivo = -1;
    function mostra(i) {
      attivo = i;
      if (i < 0 || i >= n) { sugg.classList.add('nascosto'); sfondo.setAttribute('opacity', 0); croce.setAttribute('opacity', 0); puntiAttivi.forEach((p) => p.setAttribute('opacity', 0)); return; }
      const c = col[i];
      if (opz.forma === 'linea') {
        croce.setAttribute('x1', xc(i)); croce.setAttribute('x2', xc(i)); croce.setAttribute('opacity', 1);
        puntiAttivi.forEach((p, k) => { p.setAttribute('cx', xc(i)); p.setAttribute('cy', y(c.byte[k])); p.setAttribute('opacity', 1); });
      } else {
        sfondo.setAttribute('x', m.s + banda * i); sfondo.setAttribute('width', banda); sfondo.setAttribute('opacity', 1);
      }
      riempiSuggerimento(sugg, testoPeriodo(c, dati.granularita), c);
      sugg.classList.remove('nascosto');
      const scalaX = cont.clientWidth / W;
      let sx = xc(i) * scalaX + 14;
      if (sx + sugg.offsetWidth > cont.clientWidth) sx = xc(i) * scalaX - sugg.offsetWidth - 14;
      sugg.style.left = Math.max(0, sx) + 'px';
      sugg.style.top = '8px';
    }
    const indice = (ev) => {
      const r = svg.getBoundingClientRect();
      const x = (ev.clientX - r.left) * (W / r.width);
      return Math.min(n - 1, Math.max(0, Math.floor((x - m.s) / banda)));
    };
    strato.addEventListener('pointermove', (ev) => mostra(indice(ev)));
    strato.addEventListener('pointerleave', () => mostra(-1));
    strato.addEventListener('click', (ev) => { const i = indice(ev); if (opz.ingrandisci && dati.granularita !== 'giorno') opz.ingrandisci(col[i]); });
    cont.onkeydown = (ev) => {
      if (ev.key === 'ArrowRight') { mostra(Math.min(n - 1, attivo + 1)); ev.preventDefault(); }
      else if (ev.key === 'ArrowLeft') { mostra(Math.max(0, attivo < 0 ? n - 1 : attivo - 1)); ev.preventDefault(); }
      else if (ev.key === 'Enter' && attivo >= 0 && opz.ingrandisci && dati.granularita !== 'giorno') opz.ingrandisci(col[attivo]);
      else if (ev.key === 'Escape') mostra(-1);
    };
    cont.onblur = () => mostra(-1);
    if (massimo === 0) {
      const t = el('text', { x: m.s + pw / 2, y: m.a + H / 2, 'text-anchor': 'middle' }, svg);
      t.textContent = 'Nessun file in questo periodo';
    }
  }

  // Panoramica: tutto il periodo, mese per mese, con la finestra scelta da trascinare.
  function panoramica(cont, dati, sel, cambia) {
    cont.textContent = '';
    const col = dati.colonne;
    const n = col.length;
    if (!n) return;
    const W = Math.max(320, cont.clientWidth);
    const m = { s: 64, d: 14, a: 4 };
    const H = 46;
    const pw = W - m.s - m.d;
    const banda = pw / n;
    const svg = el('svg', { viewBox: `0 0 ${W} ${H + m.a + 20}`, height: H + m.a + 20 }, cont);
    const massimo = Math.max(1, ...col.map(somma));
    const x = (i) => m.s + banda * i;
    let iDa = Math.max(0, col.findIndex((c) => c.a >= sel.da));
    let iA = col.findIndex((c) => c.a >= sel.a);
    if (iA < 0) iA = n - 1;
    if (iA < iDa) iA = iDa;
    const asse = el('g', { class: 'asse' }, svg);
    el('line', { x1: m.s, x2: W - m.d, y1: m.a + H + 0.5, y2: m.a + H + 0.5, stroke: 'var(--asse)' }, asse);
    let ultimoX = -1e9;
    col.forEach((c, i) => {
      if (c.da.slice(5, 7) === '01' || i === 0) {
        if (x(i) - ultimoX < 36) return;
        const t = el('text', { x: x(i), y: m.a + H + 15 }, asse);
        t.textContent = c.da.slice(0, 4);
        ultimoX = x(i);
      }
    });
    const bw = Math.max(1, Math.min(24, banda - 2));
    const barre = col.map((c, i) => {
      const h = Math.max(somma(c) > 0 ? 1 : 0, (somma(c) / massimo) * H);
      return el('rect', { x: x(i) + (banda - bw) / 2, y: m.a + H - h, width: bw, height: h, rx: Math.min(2, bw / 2) }, svg);
    });
    const finestra = el('rect', { class: 'finestra', y: m.a - 2, height: H + 4, fill: 'var(--accento)', 'fill-opacity': 0.1, stroke: 'var(--accento)', 'stroke-width': 1, rx: 4 }, svg);
    const maniglie = [0, 1].map((k) => {
      const g = el('g', { class: 'maniglia', tabindex: 0, role: 'slider', 'aria-label': k === 0 ? 'Inizio del periodo' : 'Fine del periodo' }, svg);
      el('rect', { x: -5, y: m.a + 6, width: 10, height: H - 12, rx: 3, fill: 'var(--superficie)', stroke: 'var(--testo-2)', 'stroke-width': 1 }, g);
      el('line', { x1: -1.5, x2: -1.5, y1: m.a + H / 2 - 6, y2: m.a + H / 2 + 6, stroke: 'var(--testo-2)' }, g);
      el('line', { x1: 1.5, x2: 1.5, y1: m.a + H / 2 - 6, y2: m.a + H / 2 + 6, stroke: 'var(--testo-2)' }, g);
      return g;
    });
    function disegna() {
      finestra.setAttribute('x', x(iDa)); finestra.setAttribute('width', x(iA + 1) - x(iDa));
      maniglie[0].setAttribute('transform', `translate(${x(iDa)},0)`);
      maniglie[1].setAttribute('transform', `translate(${x(iA + 1)},0)`);
      maniglie[0].setAttribute('aria-valuetext', col[iDa].da);
      maniglie[1].setAttribute('aria-valuetext', col[iA].a);
      barre.forEach((b, i) => b.setAttribute('fill', i >= iDa && i <= iA ? 'var(--accento)' : 'var(--panoramica)'));
    }
    disegna();
    // un bordo non toccato resta preciso al giorno; uno spostato va all'inizio o alla fine del mese
    const iDa0 = iDa, iA0 = iA;
    const avvisa = () => cambia({ da: iDa === iDa0 ? sel.da : col[iDa].da, a: iA === iA0 ? sel.a : col[iA].a });
    const posizione = (ev) => { const r = svg.getBoundingClientRect(); return (ev.clientX - r.left) * (W / r.width); };
    let trascina = null;
    maniglie.forEach((g, k) => {
      g.addEventListener('pointerdown', (ev) => { trascina = { k }; g.setPointerCapture(ev.pointerId); ev.preventDefault(); });
      g.addEventListener('keydown', (ev) => {
        const passo = ev.shiftKey ? 12 : 1;
        if (ev.key !== 'ArrowLeft' && ev.key !== 'ArrowRight') return;
        const d = ev.key === 'ArrowLeft' ? -passo : passo;
        if (k === 0) iDa = Math.min(iA, Math.max(0, iDa + d)); else iA = Math.max(iDa, Math.min(n - 1, iA + d));
        disegna(); ev.preventDefault(); avvisaPresto();
      });
    });
    finestra.addEventListener('pointerdown', (ev) => { trascina = { finestra: true, inizio: posizione(ev), iDa, iA }; finestra.setPointerCapture(ev.pointerId); ev.preventDefault(); });
    svg.addEventListener('pointermove', (ev) => {
      if (!trascina) return;
      const px = posizione(ev);
      if (trascina.finestra) {
        const d = Math.round((px - trascina.inizio) / banda);
        const larg = trascina.iA - trascina.iDa;
        iDa = Math.min(n - 1 - larg, Math.max(0, trascina.iDa + d)); iA = iDa + larg;
      } else {
        const confine = Math.round((px - m.s) / banda);
        if (trascina.k === 0) iDa = Math.min(iA, Math.max(0, confine)); else iA = Math.max(iDa, Math.min(n - 1, confine - 1));
      }
      disegna();
    });
    const fine = () => { if (trascina) { trascina = null; avvisa(); } };
    svg.addEventListener('pointerup', fine);
    svg.addEventListener('pointercancel', fine);
    svg.addEventListener('dblclick', () => { iDa = 0; iA = n - 1; disegna(); cambia({ da: col[0].da, a: col[n - 1].a }); });
    let timer = null;
    function avvisaPresto() { clearTimeout(timer); timer = setTimeout(avvisa, 400); }
  }

  // Barra segmentata: un intero diviso in parti, con il valore dentro le parti abbastanza larghe.
  function segmentata(cont, legenda, parti) {
    cont.textContent = ''; legenda.textContent = '';
    const totale = parti.reduce((s, p) => s + p.valore, 0) || 1;
    const misura = document.createElement('canvas').getContext('2d');
    misura.font = '600 12.8px system-ui, "Segoe UI", sans-serif';
    const larghezza = cont.clientWidth || 600;
    cont.setAttribute('aria-label', parti.map((p) => `${p.nome}: ${peso(p.valore)} (${Math.round((p.valore / totale) * 100)}%)`).join(', '));
    parti.forEach((p) => {
      if (p.valore <= 0) return;
      const d = document.createElement('div');
      d.className = 'parte' + (p.scuro ? ' scuro' : '');
      d.style.flex = String(p.valore / totale);
      d.style.background = p.colore;
      d.title = `${p.nome}: ${peso(p.valore)} (${decimale.format((p.valore / totale) * 100)}%)`;
      const testo = Math.round((p.valore / totale) * 100) + '%';
      if (misura.measureText(testo).width + 16 < (p.valore / totale) * larghezza) d.textContent = testo;
      cont.appendChild(d);
      const v = document.createElement('span');
      const c = document.createElement('i'); c.className = 'campione'; c.style.background = p.colore;
      v.append(c, document.createTextNode(`${p.nome} ${peso(p.valore)}`));
      legenda.appendChild(v);
    });
  }

  function tabella(cont, dati) {
    cont.textContent = '';
    const t = document.createElement('table'); t.className = 'tabella';
    const testa = t.createTHead().insertRow();
    ['Periodo', 'Foto', 'Video', 'Altri file', 'Totale', 'File'].forEach((h) => { const th = document.createElement('th'); th.textContent = h; testa.appendChild(th); });
    const corpo = t.createTBody();
    dati.colonne.forEach((c) => {
      const r = corpo.insertRow();
      [testoPeriodo(c, dati.granularita), peso(c.byte[0]), peso(c.byte[1]), peso(c.byte[2]), peso(somma(c)), numero.format(file(c))].forEach((v) => { r.insertCell().textContent = v; });
    });
    cont.appendChild(t);
  }

  function legenda(cont, forma) {
    cont.textContent = '';
    TIPI.forEach((t) => {
      const s = document.createElement('span');
      const k = document.createElement('i');
      k.className = forma === 'linea' ? 'chiave-linea' : 'campione';
      k.style.background = t.colore;
      s.append(k, document.createTextNode(t.nome));
      cont.appendChild(s);
    });
  }

  return { linea, panoramica, segmentata, tabella, legenda, peso, numero, somma, file, MESI };
})();

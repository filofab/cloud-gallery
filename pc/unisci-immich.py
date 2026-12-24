#!/usr/bin/env python3
r"""Porta nella galleria di casa le foto di un vecchio Immich: file, date, album, preferiti, Live Photo e foto protette.

Il vecchio Immich non serve acceso: bastano la sua cartella (library, upload) e una copia del suo database in backups.
Dal vecchio disco si legge soltanto. Si può fermare e rilanciare in ogni momento: riparte da dove era arrivato.

    python pc\unisci-immich.py esamina E:\immich-upload    cosa c'è e cosa manca alla galleria: non cambia nulla
    python pc\unisci-immich.py chiave                      una volta, nel terminale della persona: chiede email e password
    python pc\unisci-immich.py copia                       porta foto e video, uno alla volta, poi gli album
    python pc\unisci-immich.py verifica                    rilegge ogni file dall'HD e confronta tutto
    python pc\unisci-immich.py cartella DA A               copia da una cartella all'altra solo i file che mancano
    python pc\unisci-immich.py superfluo                   mostra anteprime e video convertiti del vecchio Immich;
                                                           con --cancella li toglie, solo a verifica riuscita
    python pc\unisci-immich.py fine                        toglie la chiave e salva il registro sull'HD

Lo stato sta in pc\.unione, che non va su GitHub. Guida: docs/9-unire-vecchio-immich.md
"""
import argparse
import collections
import contextlib
import datetime
import getpass
import glob
import gzip
import hashlib
import http.client
import json
import os
import re
import shutil
import subprocess
import sys
import time
import uuid

QUI = os.path.dirname(os.path.abspath(__file__))
NOME_CHIAVE = "unione del vecchio Immich (temporanea)"
# Il minimo che serve: caricare, segnare i preferiti, riempire gli album, vedere le code. Non può cancellare foto.
PERMESSI = ["asset.upload", "asset.read", "asset.update", "album.read", "album.create", "albumAsset.create",
            "queue.read", "apiKey.delete"]
# Lavori di Immich che leggono l'HD: si aspetta che finiscano, così l'HD non salta da un file all'altro.
CODE_HD = {"metadataExtraction", "storageTemplateMigration", "thumbnailGeneration"}
RICHIESTE = {
    "asset": {"id", "type", "originalPath", "fileCreatedAt", "fileModifiedAt", "isFavorite", "checksum", "livePhotoVideoId",
              "originalFileName", "libraryId", "deletedAt", "localDateTime", "visibility"},
    "asset_exif": {"assetId", "fileSizeInByte"},
    "album": {"id", "albumName", "deletedAt"},
    "album_asset": {"albumId", "assetId"},
}
BLOCCO = 4 * 1024 * 1024


def esci(testo):
    print("\nMI FERMO: " + testo)
    sys.exit(1)


def gb(n):
    return f"{n / 1e9:.1f} GB".replace(".", ",") if n >= 1e8 else f"{n / 1e6:.1f} MB".replace(".", ",")


def numero(n):
    return f"{n:,}".replace(",", ".")


def durata(s):
    s = int(s)
    return f"{s} secondi" if s < 90 else f"{round(s / 60)} minuti" if s < 5400 else f"{s // 3600} ore e {s % 3600 // 60} minuti"


def impronta(percorso):
    h = hashlib.sha1()
    with open(percorso, "rb", buffering=0) as f:
        while True:
            b = f.read(BLOCCO)
            if not b:
                return h.hexdigest()
            h.update(b)


def scrivi_json(percorso, dati):
    os.makedirs(os.path.dirname(percorso), exist_ok=True)
    with open(percorso + ".nuovo", "w", encoding="utf-8") as f:
        json.dump(dati, f, ensure_ascii=False)
    os.replace(percorso + ".nuovo", percorso)


# ---------- la galleria di casa ----------

class Galleria:
    """La galleria accesa dal launcher: indirizzo, cartella sull'HD e contenitori vengono da _cloud-gallery/config.json."""

    def __init__(self, hd, stato):
        radici = [hd] if hd else [c + ":\\" for c in "DEFGHIJKLMNOPQRSTUVWXYZ"]
        for r in radici:
            f = os.path.join(r, "_cloud-gallery", "config.json")
            if os.path.isfile(f):
                with open(f, encoding="utf-8-sig") as g:
                    cfg = json.load(g)
                break
        else:
            esci("non trovo l'HD della galleria (manca _cloud-gallery\\config.json). È collegato?")
        self.radice = r
        self.casa = os.path.join(r, cfg.get("destinazione") or "immich")
        self.porta = cfg["porta"]
        self.database = cfg["prefisso_contenitori"] + "_database"
        self.file_chiave = os.path.join(stato, "chiave.json")

    def chiave(self):
        try:
            with open(self.file_chiave, encoding="utf-8") as f:
                return json.load(f)
        except FileNotFoundError:
            esci("manca la chiave della galleria. Nel terminale: python pc\\unisci-immich.py chiave")

    def chiama(self, metodo, percorso, corpo=None, intestazioni=None, tentativi=7):
        """Una richiesta alla galleria. Se non risponde (per esempio perché si riavvia) riprova per qualche minuto."""
        dati = None if corpo is None else json.dumps(corpo).encode()
        testa = {"Accept": "application/json", "Content-Type": "application/json"}
        testa.update(intestazioni if intestazioni is not None else {"x-api-key": self.chiave()["chiave"]})
        for n in range(tentativi):
            c = http.client.HTTPConnection("127.0.0.1", self.porta, timeout=120)
            try:
                c.request(metodo, "/api" + percorso, dati, testa)
                r = c.getresponse()
                t = r.read()
                try:
                    return r.status, json.loads(t) if t else None
                except ValueError:
                    return r.status, t[:300].decode("utf-8", "replace")
            except (OSError, http.client.HTTPException) as e:
                if n == tentativi - 1:
                    esci(f"la galleria non risponde ({e}). Quando è di nuovo accesa rilancia lo stesso comando.")
                time.sleep(5 * 2 ** n)
            finally:
                c.close()

    def carica(self, v, percorso, video_live):
        """Manda un file alla galleria come farebbe il telefono. Restituisce (id, nuova)."""
        confine = "cg" + uuid.uuid4().hex
        campi = {"fileCreatedAt": v["creata"], "fileModifiedAt": v["modificata"], "filename": v["nome"],
                 "isFavorite": "true" if v["preferita"] else "false", "visibility": v["vista"]}
        if video_live:
            campi["livePhotoVideoId"] = video_live
        testa = "".join(f'--{confine}\r\nContent-Disposition: form-data; name="{k}"\r\n\r\n{x}\r\n' for k, x in campi.items())
        # il nome vero viaggia nel campo "filename": qui basta l'estensione, senza accenti o virgolette da proteggere
        est = re.sub(r"[^.A-Za-z0-9]", "", os.path.splitext(v["nome"])[1])
        testa += (f'--{confine}\r\nContent-Disposition: form-data; name="assetData"; filename="file{est}"\r\n'
                  "Content-Type: application/octet-stream\r\n\r\n")
        testa, coda = testa.encode("utf-8"), f"\r\n--{confine}--\r\n".encode()
        c = http.client.HTTPConnection("127.0.0.1", self.porta, timeout=900)
        try:
            with open(percorso, "rb", buffering=0) as f:
                c.putrequest("POST", "/api/assets")
                c.putheader("x-api-key", self.chiave()["chiave"])
                c.putheader("x-immich-checksum", v["sha1"])
                c.putheader("Accept", "application/json")
                c.putheader("Content-Type", "multipart/form-data; boundary=" + confine)
                c.putheader("Content-Length", str(len(testa) + v["byte"] + len(coda)))
                c.endheaders(testa)
                while True:
                    b = f.read(BLOCCO)
                    if not b:
                        break
                    c.send(b)
                c.send(coda)
            r = c.getresponse()
            t = r.read()
        finally:
            c.close()
        if r.status not in (200, 201):
            raise RuntimeError(f"la galleria risponde {r.status}: {t[:200].decode('utf-8', 'replace')}")
        j = json.loads(t)
        return j["id"], j.get("status") == "created"

    def presenti(self, impronte):
        """Quali di queste impronte ci sono già: {impronta: (id, nel cestino)}."""
        s, r = self.chiama("POST", "/assets/bulk-upload-check", {"assets": [{"id": x, "checksum": x} for x in impronte]})
        if s != 200:
            esci(f"non riesco a chiedere alla galleria quali file ha già ({s}: {r})")
        return {x["id"]: (x["assetId"], bool(x.get("isTrashed"))) for x in r["results"] if x["action"] == "reject" and x.get("assetId")}

    def aspetta_code(self, massimo):
        while True:
            s, code = self.chiama("GET", "/queues")
            if s != 200:
                esci(f"non riesco a leggere le code della galleria ({s}: {code})")
            n = sum(q["statistics"]["active"] + q["statistics"]["waiting"] for q in code if q["name"] in CODE_HD)
            if n <= massimo:
                return
            time.sleep(0.5)

    def psql(self, query):
        """Legge il database della galleria, in sola lettura."""
        r = subprocess.run(["docker", "exec", "-e", "PGOPTIONS=-c default_transaction_read_only=on", self.database, "sh", "-c",
                            'psql -At -F "$2" -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "$1"', "_", query, "\t"],
                           stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        if r.returncode:
            esci("non leggo il database della galleria: è accesa? " + r.stderr.decode("utf-8", "replace").strip()[:300])
        return [x.split("\t") for x in r.stdout.decode("utf-8", "replace").splitlines() if x]


# ---------- il vecchio Immich ----------

def leggi_copia(percorso):
    """Legge da una copia del database solo le tabelle in RICHIESTE: mai utenti, password o sessioni."""
    speciali = {"t": "\t", "n": "\n", "r": "\r", "b": "\b", "f": "\f", "v": "\v"}

    def valore(x):
        if x == "\\N":
            return None
        return re.sub(r"\\(.)", lambda m: speciali.get(m.group(1), m.group(1)), x) if "\\" in x else x

    tabelle, tabella, colonne = {}, None, []
    with gzip.open(percorso, "rt", encoding="utf-8", newline="\n") as f:
        for riga in f:
            if tabella is None:
                m = re.match(r'COPY public\."?([A-Za-z0-9_]+)"? \((.*)\) FROM stdin', riga)
                if m:
                    tabella, colonne = m.group(1), [c.strip().strip('"') for c in m.group(2).split(",")]
                    if tabella in RICHIESTE:
                        tabelle[tabella] = []
            elif riga == "\\.\n":
                tabella = None
            elif tabella in RICHIESTE:
                tabelle[tabella].append(dict(zip(colonne, map(valore, riga.rstrip("\n").split("\t")))))
    return tabelle


def scegli_copia(cartella):
    """L'ultima copia del database che contiene davvero delle foto: una copia fatta da un Immich vuoto non serve."""
    def ora(f):
        m = re.search(r"(\d{8}T\d{6})", os.path.basename(f))
        return m.group(1) if m else time.strftime("%Y%m%dT%H%M%S", time.localtime(os.path.getmtime(f)))

    copie = sorted(glob.glob(os.path.join(cartella, "backups", "*.sql.gz")), key=ora, reverse=True)
    if not copie:
        esci(f"in {cartella}\\backups non c'è nessuna copia del vecchio database (*.sql.gz)")
    for f in copie:
        t = leggi_copia(f)
        if not t.get("asset"):
            print(f"  salto {os.path.basename(f)}: è vuota")
            continue
        for nome, colonne in RICHIESTE.items():
            if t.get(nome) and not colonne <= set(t[nome][0]):
                esci(f"non conosco questa versione di Immich: nella tabella {nome} mancano {sorted(colonne - set(t[nome][0]))}")
        return f, t
    esci("tutte le copie del vecchio database sono vuote")


def data_iso(s):
    """'2026-06-27 21:20:14.5+00' -> '2026-06-27T21:20:14.500Z'"""
    d = leggi_data(s)
    return d.strftime("%Y-%m-%dT%H:%M:%S.") + f"{d.microsecond // 1000:03d}Z"


def leggi_data(s):
    m = re.match(r"(\d{4,})-(\d\d)-(\d\d)[ T](\d\d):(\d\d):(\d\d)(?:\.(\d+))?(?:\+00(?::?00)?|Z)?$", s)
    if not m:
        raise ValueError("data non riconosciuta: " + s)
    g = [int(x) for x in m.groups()[:6]]
    return datetime.datetime(*g, int((m.group(7) or "0").ljust(6, "0")[:6]))


def prepara_piano(vecchio):
    file_copia, t = scegli_copia(vecchio)
    print(f"  uso {os.path.basename(file_copia)}")
    peso = {e["assetId"]: int(e["fileSizeInByte"] or -1) for e in t["asset_exif"]}
    nomi = {a["id"]: a["albumName"] for a in t.get("album", []) if a["deletedAt"] is None}
    album = collections.defaultdict(list)
    for x in t.get("album_asset", []):
        if x["albumId"] in nomi:
            album[x["assetId"]].append(nomi[x["albumId"]])
    voci, problemi, saltate = [], [], collections.Counter()
    for a in t["asset"]:
        if a["deletedAt"] is not None:
            saltate["nel cestino"] += 1
            continue
        if a["libraryId"] is not None:
            saltate["di raccolte esterne"] += 1
            continue
        rel = next((a["originalPath"][len(p):] for p in ("/usr/src/app/upload/", "/data/") if a["originalPath"].startswith(p)), None)
        f = os.path.join(vecchio, *rel.split("/")) if rel else None
        if not f or not os.path.isfile(f):
            problemi.append({"file": a["originalPath"], "motivo": "il file non c'è"})
            continue
        byte = os.path.getsize(f)
        if byte != peso.get(a["id"], byte):
            problemi.append({"file": a["originalPath"], "motivo": f"pesa {byte} byte invece di {peso[a['id']]}"})
            continue
        voci.append({"id": a["id"], "sha1": a["checksum"].replace("\\x", ""), "file": os.path.relpath(f, vecchio), "byte": byte,
                     "nome": a["originalFileName"], "tipo": a["type"], "vista": a["visibility"], "preferita": a["isFavorite"] == "t",
                     "creata": data_iso(a["fileCreatedAt"]), "modificata": data_iso(a["fileModifiedAt"]), "locale": a["localDateTime"],
                     "live": a["livePhotoVideoId"], "album": sorted(album.get(a["id"], []))})
    return {"vecchio": vecchio, "copia_database": os.path.basename(file_copia), "voci": in_ordine(voci),
            "album": sorted(nomi.values()), "saltate": dict(saltate), "problemi": problemi}


def in_ordine(voci):
    """Per data; il video di una Live Photo subito prima della sua foto. Per primi i video nascosti rimasti senza foto."""
    per_id = {v["id"]: v for v in voci}
    con_foto = {v["live"] for v in voci if v["live"]}
    ordine = [v for v in voci if v["vista"] == "hidden" and v["id"] not in con_foto]
    messi = {v["id"] for v in ordine}
    for v in sorted(voci, key=lambda v: (v["locale"], v["nome"])):
        if v["vista"] == "hidden":
            continue
        video = per_id.get(v["live"])
        if video and video["id"] not in messi:
            ordine.append(video)
            messi.add(video["id"])
        ordine.append(v)
        messi.add(v["id"])
    return ordine


# ---------- stato del lavoro ----------

class Stato:
    def __init__(self, cartella):
        self.cartella = cartella
        self.file_piano = os.path.join(cartella, "piano.json")
        self.file_fatte = os.path.join(cartella, "fatte.jsonl")
        self.file_verificate = os.path.join(cartella, "verificate.jsonl")
        self.file_esito = os.path.join(cartella, "esito.json")

    def piano(self):
        try:
            with open(self.file_piano, encoding="utf-8") as f:
                return json.load(f)
        except FileNotFoundError:
            esci("prima serve: python pc\\unisci-immich.py esamina <cartella del vecchio Immich>")

    @staticmethod
    def righe(percorso):
        """Una riga per file. Se il lavoro si è interrotto mentre scriveva, l'ultima riga può essere a metà: si salta."""
        fatte = {}
        if os.path.exists(percorso):
            with open(percorso, encoding="utf-8") as f:
                for r in f:
                    with contextlib.suppress(ValueError):
                        j = json.loads(r)
                        fatte[j["v"]] = j
        return fatte

    @contextlib.contextmanager
    def da_soli(self):
        """Un solo lavoro alla volta. Il blocco si toglie da sé quando il programma finisce, anche se viene chiuso."""
        os.makedirs(self.cartella, exist_ok=True)
        f = open(os.path.join(self.cartella, "in-corso"), "a+")
        try:
            if os.name == "nt":
                import msvcrt
                f.seek(0)
                msvcrt.locking(f.fileno(), msvcrt.LK_NBLCK, 1)
            else:
                import fcntl
                fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except OSError:
            f.close()
            esci("l'unione è già in corso in un'altra finestra")
        try:
            yield
        finally:
            f.close()


class Aggiunta:
    """Aggiunge righe a un file, subito su disco: se il PC si spegne si perde al massimo l'ultima."""

    def __init__(self, percorso):
        nuova_riga = False
        if os.path.exists(percorso) and os.path.getsize(percorso):
            with open(percorso, "rb") as f:
                f.seek(-1, 2)
                nuova_riga = f.read(1) != b"\n"
        self.f = open(percorso, "a", encoding="utf-8", newline="\n")
        if nuova_riga:
            self.f.write("\n")

    def scrivi(self, dati):
        self.f.write(json.dumps(dati, ensure_ascii=False) + "\n")
        self.f.flush()
        os.fsync(self.f.fileno())


class Avanzamento:
    def __init__(self, file, byte):
        self.file, self.byte, self.fatti, self.letti = file, byte, 0, 0
        self.inizio = self.ultima = time.time()

    def segna(self, byte, ora=False):
        self.fatti += 1
        self.letti += byte
        if ora or time.time() - self.ultima >= 30:
            self.ultima = time.time()
            passati = self.ultima - self.inizio
            resta = passati * (self.byte - self.letti) / self.letti if self.letti else 0
            print(f"  {time.strftime('%H:%M')}  {numero(self.fatti)} file su {numero(self.file)}, {gb(self.letti)} su {gb(self.byte)}, "
                  f"{self.letti / 1e6 / max(passati, 0.1):.0f} MB/s, mancano circa {durata(resta)}", flush=True)


# ---------- comandi ----------

def esamina(o, g, st):
    vecchio = os.path.abspath(o.cartella)
    print(f"Leggo il vecchio Immich in {vecchio} (sola lettura)")
    p = prepara_piano(vecchio)
    voci = p["voci"]
    n = collections.Counter("protette" if v["vista"] == "locked" else "video delle Live Photo" if v["vista"] == "hidden"
                            else "foto" if v["tipo"] == "IMAGE" else "video" for v in voci)
    print(f"  {numero(len(voci))} file, {gb(sum(v['byte'] for v in voci))}: " + ", ".join(f"{numero(x)} {k}" for k, x in n.most_common()))
    print(f"  {len(p['album'])} album, {sum(v['preferita'] for v in voci)} preferiti")
    for k, x in p["saltate"].items():
        print(f"  non porto {x} file {k}")
    ha = {r[0] for r in g.psql("select encode(checksum,'hex') from asset where \"libraryId\" is null")}
    manca = [v for v in voci if v["sha1"] not in ha]
    print(f"Nella galleria ce ne sono già {numero(len(voci) - len(manca))}. Da portare: {numero(len(manca))} file, {gb(sum(v['byte'] for v in manca))}.")
    libero = shutil.disk_usage(g.radice).free
    print(f"Sull'HD ci sono {gb(libero)} liberi: dopo ne restano circa {gb(libero - sum(v['byte'] for v in manca))}.")
    if p["problemi"]:
        print(f"ATTENZIONE: {len(p['problemi'])} file del vecchio database hanno un problema e non si possono portare:")
        for x in p["problemi"][:20]:
            print(f"  {x['motivo']}: {x['file']}")
    if os.path.exists(st.file_piano):
        prima = st.piano()
        if prima["vecchio"] != vecchio and os.path.exists(st.file_fatte):
            esci(f"in {st.cartella} c'è il lavoro su {prima['vecchio']}: finiscilo, o usa un'altra cartella con --stato")
    scrivi_json(st.file_piano, p)
    print("Piano pronto. Non ho cambiato nulla.")


def chiave(o, g, st):
    if os.path.exists(g.file_chiave):
        s, _ = g.chiama("GET", "/albums")
        if s == 200:
            print("La chiave c'è già e funziona: non serve altro.")
            return
    print("Creo una chiave temporanea per portare le vecchie foto nella galleria.")
    print("Con questa chiave si può caricare e riempire gli album, non cancellare foto. Alla fine la tolgo.")
    email = ""
    for _ in range(5):
        email = input(f"Email della galleria{f' (Invio per {email})' if email else ''}: ").strip() or email
        password = getpass.getpass("Password (mentre la scrivi non si vede), poi Invio: ")
        if not email or not password:
            print("Manca l'email o la password: riproviamo.\n")
            continue
        s, r = g.chiama("POST", "/auth/login", {"email": email, "password": password}, {})
        del password
        if s in (200, 201):
            break
        if s not in (400, 401):
            esci(f"accesso non riuscito ({s})")
        print("Email o password non giuste: riproviamo.\n")
    else:
        esci("troppi tentativi: rilancia il comando")
    accesso = {"Authorization": "Bearer " + r["accessToken"]}
    s, r = g.chiama("POST", "/api-keys", {"name": NOME_CHIAVE, "permissions": PERMESSI}, accesso)
    if s in (200, 201):
        scrivi_json(g.file_chiave, {"id": r["apiKey"]["id"], "chiave": r["secret"]})
    g.chiama("POST", "/auth/logout", {}, accesso)
    if s not in (200, 201):
        esci(f"la galleria non ha creato la chiave ({s}: {r})")
    print("Fatto: la chiave è salvata solo su questo PC. Ora le foto si possono portare.")


def copia(o, g, st):
    p = st.piano()
    voci, vecchio = p["voci"], p["vecchio"]
    g.chiave()
    if not os.path.isdir(vecchio):
        esci(f"non vedo {vecchio}: il vecchio disco è collegato?")
    with st.da_soli():
        fatte = st.righe(st.file_fatte)
        registro = Aggiunta(st.file_fatte)
        resto = [v for v in voci if v["id"] not in fatte]
        # quelle già arrivate dal telefono: si segnano e basta
        for i in range(0, len(resto), 500):
            pezzo = resto[i:i + 500]
            ha = g.presenti([v["sha1"] for v in pezzo])
            for v in pezzo:
                if v["sha1"] in ha:
                    id_, cestino = ha[v["sha1"]]
                    fatte[v["id"]] = {"v": v["id"], "n": id_, "s": "nel cestino" if cestino else "c'era"}
                    registro.scrivi(fatte[v["id"]])
        resto = [v for v in voci if v["id"] not in fatte]
        print(f"Già nella galleria: {numero(len(voci) - len(resto))}. Da portare adesso: {numero(len(resto))} file, {gb(sum(v['byte'] for v in resto))}.", flush=True)
        errori = {}
        for giro in range(3):  # chi non passa si riprova da solo: di solito è la galleria che si stava riavviando
            errori = porta(o, g, vecchio, resto, fatte, registro, {v["id"] for v in voci if v["vista"] == "hidden"})
            passati, resto = len(resto) - len(errori), [v for v in resto if v["id"] in errori]
            if not resto or not passati:
                break
            print(f"Riprovo {len(resto)} file non passati.", flush=True)
        g.aspetta_code(0)
        print(f"Foto e video: {numero(sum(x['s'] == 'portata' for x in fatte.values()))} portati, "
              f"{numero(sum(x['s'] != 'portata' for x in fatte.values()))} c'erano già, {len(errori)} non riusciti.")
        riempi_album(g, p, fatte)
        segna_gia_presenti(g, voci, fatte)
    if errori:
        for v in resto[:10]:
            print(f"  {v['file']}: {errori[v['id']]}")
        esci("alcuni file non sono passati: rilancia 'copia' per riprovarli.")
    print("Tutto portato. Adesso: python pc\\unisci-immich.py verifica")


def porta(o, g, vecchio, voci, fatte, registro, video_noti):
    """Un giro di copia, un file alla volta. Restituisce quelli non passati: {id: motivo}."""
    av, errori, di_fila = Avanzamento(len(voci), sum(v["byte"] for v in voci)), {}, 0
    for v in voci:
        f = os.path.join(vecchio, v["file"])
        if shutil.disk_usage(g.radice).free - v["byte"] < o.margine * 1e9:
            esci(f"sull'HD resterebbero meno di {o.margine} GB liberi: libera spazio e rilancia 'copia'")
        video = None
        if v["live"] in video_noti:
            video = fatte.get(v["live"], {}).get("n")
            if not video:  # senza il suo video una Live Photo diventerebbe una foto normale: si riprova insieme a lui
                errori[v["id"]] = "aspetta il suo video"
                continue
        try:
            if impronta(f) != v["sha1"]:
                raise RuntimeError("sul vecchio disco il file è rovinato: non lo porto")
            g.aspetta_code(o.code)
            id_, nuova = g.carica(v, f, video)
            fatte[v["id"]] = {"v": v["id"], "n": id_, "s": "portata" if nuova else "c'era"}
            registro.scrivi(fatte[v["id"]])
            di_fila = 0
        except FileNotFoundError:
            esci(f"non trovo più {f}: il vecchio disco è collegato?")
        except (OSError, http.client.HTTPException, RuntimeError, ValueError, KeyError) as e:
            errori[v["id"]] = str(e)
            di_fila += 1
            print(f"  non riuscito: {v['file']}: {e}", flush=True)
            if di_fila >= 5:
                esci("5 file di fila non riusciti. Controlla che la galleria sia accesa e rilancia 'copia'.")
            g.chiama("GET", "/server/ping")  # se la galleria si sta riavviando, la aspetta
        av.segna(v["byte"])
    return errori


def riempi_album(g, p, fatte):
    s, elenco = g.chiama("GET", "/albums")
    if s != 200:
        esci(f"non leggo gli album ({s}: {elenco})")
    esatti = {a["albumName"]: a["id"] for a in elenco}
    simili = {a["albumName"].strip().lower(): a["id"] for a in elenco}
    aggiunte = 0
    for nome in p["album"]:
        # nascosti e protetti non stanno negli album: Immich non li vuole
        ids = [fatte[v["id"]]["n"] for v in p["voci"] if nome in v["album"] and v["vista"] == "timeline"
               and v["id"] in fatte and fatte[v["id"]]["s"] != "nel cestino"]
        id_ = esatti.get(nome) or simili.get(nome.strip().lower())
        if not id_:
            s, a = g.chiama("POST", "/albums", {"albumName": nome})
            if s not in (200, 201):
                esci(f"non riesco a creare un album ({s}: {a})")
            id_ = a["id"]
        for i in range(0, len(ids), 300):
            s, r = g.chiama("PUT", f"/albums/{id_}/assets", {"ids": ids[i:i + 300]})
            if s != 200:
                esci(f"non riesco a riempire un album ({s}: {r})")
            aggiunte += sum(x["success"] for x in r)
            strani = collections.Counter(x.get("error") for x in r if not x["success"] and x.get("error") != "duplicate")
            if strani:
                print(f"  in un album non sono entrati alcuni file: {dict(strani)}")
    print(f"Album: {len(p['album'])}, con {numero(aggiunte)} aggiunte.")


def segna_gia_presenti(g, voci, fatte):
    """I file che c'erano già non sono stati caricati: se nel vecchio Immich erano preferiti, lo diventano anche qui."""
    ids = [fatte[v["id"]]["n"] for v in voci if v["preferita"] and v["vista"] != "locked" and fatte.get(v["id"], {}).get("s") == "c'era"]
    for i in range(0, len(ids), 300):
        s, r = g.chiama("PUT", "/assets", {"ids": ids[i:i + 300], "isFavorite": True})
        if s not in (200, 204):
            esci(f"non riesco a segnare i preferiti ({s}: {r})")
    print(f"Preferiti: {sum(v['preferita'] for v in voci)}, di cui {len(ids)} c'erano già.")
    visibili = [v for v in voci if v["vista"] == "locked" and fatte.get(v["id"], {}).get("s") == "c'era"]
    if visibili:
        print(f"NOTA: {len(visibili)} foto che nel vecchio Immich erano protette erano già nella galleria: controlla se vuoi proteggerle anche qui.")


def verifica(o, g, st):
    p = st.piano()
    voci, fatte = p["voci"], st.righe(st.file_fatte)
    print("Confronto la galleria con il vecchio Immich", flush=True)
    colonne = ("id", "sha1", "percorso", "vista", "preferita", "locale", "live", "tipo", "cestino")
    galleria = {r[0]: dict(zip(colonne, r)) for r in g.psql(
        "select id, encode(checksum,'hex'), \"originalPath\", visibility, \"isFavorite\", \"localDateTime\", "
        "coalesce(\"livePhotoVideoId\"::text,''), type, \"deletedAt\" is not null from asset where \"libraryId\" is null")}
    con_foto = {x["live"] for x in galleria.values() if x["live"]}
    negli_album = {tuple(r) for r in g.psql("select al.\"albumName\", aa.\"assetId\" from album_asset aa join album al on al.id=aa.\"albumId\" where al.\"deletedAt\" is null")}
    nomi = {n.strip().lower() for n, _ in negli_album}
    negli_album = {(n.strip().lower(), i) for n, i in negli_album}
    problemi, date, da_leggere, registro = [], [], [], []
    for v in voci:
        x = galleria.get(fatte.get(v["id"], {}).get("n"))
        if not x:
            problemi.append((v, "manca nella galleria"))
            continue
        c_era = fatte[v["id"]]["s"] != "portata"
        if x["cestino"] == "t":
            problemi.append((v, "è nel cestino della galleria"))
        if x["sha1"] != v["sha1"]:
            problemi.append((v, "la galleria ha registrato un'impronta diversa"))
        if x["tipo"] != v["tipo"] or (x["vista"] != v["vista"] and not c_era):
            problemi.append((v, f"è {x['tipo']} {x['vista']} invece di {v['tipo']} {v['vista']}"))
        if v["preferita"] and x["preferita"] != "t":
            problemi.append((v, "non è più tra i preferiti"))
        if v["live"] and galleria.get(x["live"], {}).get("vista") != "hidden":
            problemi.append((v, "la Live Photo non ha il suo video"))
        if v["vista"] == "timeline":
            fuori = [a for a in v["album"] if (a.strip().lower(), x["id"]) not in negli_album]
            if fuori:
                problemi.append((v, f"manca in {len(fuori)} album"))
        if abs((leggi_data(x["locale"]) - leggi_data(v["locale"])).total_seconds()) > 1:
            date.append((v, x["locale"]))
        # un video nascosto senza la sua foto Immich lo lascia nella cartella di arrivo: è al sicuro lo stesso
        if not x["percorso"].startswith("/data/library/") and not (x["vista"] == "hidden" and x["id"] not in con_foto):
            problemi.append((v, "non è ancora nella cartella del suo giorno"))
        da_leggere.append((x["percorso"], v, x))
        registro.append([v["sha1"], str(v["byte"]), os.path.join(p["vecchio"], v["file"]), x["percorso"], x["id"], fatte[v["id"]]["s"]])
    print(f"  {numero(len(galleria))} file nella galleria, {len(nomi)} album. Problemi finora: {len(problemi)}", flush=True)
    with st.da_soli():
        gia = st.righe(st.file_verificate)
        letti = Aggiunta(st.file_verificate)
        da_leggere = sorted((x for x in da_leggere if gia.get(x[1]["id"], {}).get("p") != x[0]), key=lambda x: x[0])
        print(f"Rileggo dall'HD {numero(len(da_leggere))} file ({gb(sum(v['byte'] for _, v, _ in da_leggere))}), {numero(len(gia))} li avevo già controllati", flush=True)
        av = Avanzamento(len(da_leggere), sum(v["byte"] for _, v, _ in da_leggere))
        for percorso, v, _ in da_leggere:
            f = os.path.join(g.casa, *percorso[len("/data/"):].split("/"))
            try:
                if os.path.getsize(f) != v["byte"]:
                    problemi.append((v, "sull'HD ha un peso diverso"))
                elif impronta(f) != v["sha1"]:
                    problemi.append((v, "sull'HD il contenuto è diverso"))
                else:
                    letti.scrivi({"v": v["id"], "p": percorso})
            except OSError as e:
                problemi.append((v, f"non si legge dall'HD: {e}"))
            av.segna(v["byte"])
    with gzip.open(os.path.join(st.cartella, "registro.tsv.gz"), "wt", encoding="utf-8", newline="\n") as f:
        f.write("sha1\tbyte\tvecchio\tgalleria\tid\tesito\n")
        f.writelines("\t".join(r) + "\n" for r in registro)
    ok = not problemi and len(registro) == len(voci)
    scrivi_json(st.file_esito, {"ok": ok, "ora": time.strftime("%Y-%m-%d %H:%M:%S"), "file": len(voci), "problemi": len(problemi), "vecchio": p["vecchio"]})
    if date:
        print(f"NOTA: {len(date)} file hanno una data diversa da prima. I primi:")
        for v, d in date[:5]:
            print(f"  {v['locale'][:19]} -> {d[:19]}  {v['nome']}")
    if not ok:
        print(f"\nCI SONO {len(problemi)} PROBLEMI:")
        for t, n in collections.Counter(m for _, m in problemi).most_common():
            print(f"  {n}: {t}")
        for v, m in problemi[:15]:
            print(f"    {v['file']}: {m}")
        esci("la verifica non è riuscita: dal vecchio disco non va tolto nulla")
    print(f"\nOK: {numero(len(voci))} file del vecchio Immich sono nella galleria, uguali agli originali. Album, preferiti e foto protette a posto.")


def cartella(o, g, st):
    """Copia da una cartella all'altra solo i file che mancano. Non sovrascrive e non cancella mai nulla."""
    da, a = os.path.abspath(o.da), os.path.abspath(o.a)
    if not os.path.isdir(da) or not os.path.isdir(a):
        esci(f"serve che esistano tutte e due le cartelle: {da} e {a}")
    ci, diversi, mancano = 0, [], []
    for radice, _, file in os.walk(da):
        for n in file:
            f = os.path.join(radice, n)
            rel = os.path.relpath(f, da)
            d = os.path.join(a, rel)
            if not os.path.exists(d):
                mancano.append((rel, os.path.getsize(f)))
            elif os.path.getsize(d) == os.path.getsize(f):
                ci += 1
            else:
                diversi.append(rel)
    peso = sum(b for _, b in mancano)
    print(f"In {a} ci sono già {numero(ci)} file con lo stesso nome e peso. Ne mancano {numero(len(mancano))} ({gb(peso)}).")
    if diversi:
        print(f"NOTA: {len(diversi)} hanno lo stesso nome ma un altro peso: non li tocco. Il primo: {diversi[0]}")
    if o.prova or not mancano:
        return
    if shutil.disk_usage(a).free - peso < o.margine * 1e9:
        esci(f"resterebbero meno di {o.margine} GB liberi")
    av = Avanzamento(len(mancano), peso)
    for rel, b in mancano:
        f, d = os.path.join(da, rel), os.path.join(a, rel)
        os.makedirs(os.path.dirname(d), exist_ok=True)
        provvisorio = d + ".in-copia"
        shutil.copyfile(f, provvisorio)
        with open(provvisorio, "rb+") as x:
            os.fsync(x.fileno())
        if impronta(provvisorio) != impronta(f):
            os.remove(provvisorio)
            esci(f"la copia di {rel} non è uguale all'originale: l'ho tolta e mi fermo")
        s = os.stat(f)
        os.utime(provvisorio, ns=(s.st_atime_ns, s.st_mtime_ns))
        os.rename(provvisorio, d)  # su Windows non sovrascrive: se nel frattempo il file è comparso, si ferma
        av.segna(b)
    print(f"Copiati {numero(len(mancano))} file, riletti e uguali agli originali.")


def superfluo(o, g, st):
    """Anteprime e video convertiti del vecchio Immich: si riconoscono dal nome, che Immich dà da sé. Il resto non si tocca."""
    p = st.piano()
    vecchio = p["vecchio"]
    uid = r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}"
    forma = {"thumbs": re.compile(uid + r"([_-](preview|thumbnail|fullsize)(_edited)?)?\.(jpe?g|webp|png)$", re.I),
             "encoded-video": re.compile(uid + r"(-MP)?\.(mp4|webm)$", re.I)}
    persone = re.compile(uid + r"\.(jpe?g|webp)$", re.I)
    togliere, altro = [], []
    for c, modello in forma.items():
        for radice, _, file in os.walk(os.path.join(vecchio, c)):
            for n in file:
                f = os.path.join(radice, n)
                if n == ".immich":
                    continue
                (togliere if modello.fullmatch(n) or (c == "thumbs" and persone.fullmatch(n)) else altro).append(f)
    print(f"In {vecchio}, dentro thumbs ed encoded-video: {numero(len(togliere))} anteprime e video convertiti, {gb(sum(map(os.path.getsize, togliere)))}.")
    if altro:
        print(f"Altri {len(altro)} file non hanno un nome di Immich: restano dove sono. Il primo: {altro[0]}")
    if not o.cancella:
        print("Non ho cancellato nulla.")
        return
    try:
        with open(st.file_esito, encoding="utf-8") as f:
            e = json.load(f)
    except FileNotFoundError:
        e = {}
    if not e.get("ok") or e.get("vecchio") != vecchio:
        esci("prima serve una verifica riuscita: python pc\\unisci-immich.py verifica")
    for f in togliere:
        os.remove(f)
    for c in forma:
        for radice, _, _ in os.walk(os.path.join(vecchio, c), topdown=False):
            if radice != os.path.join(vecchio, c):
                with contextlib.suppress(OSError):  # non vuota: resta
                    os.rmdir(radice)
    print(f"Tolti {numero(len(togliere))} file. Le foto e i video originali sono sempre lì.")


def fine(o, g, st):
    r = os.path.join(st.cartella, "registro.tsv.gz")
    if os.path.exists(r):
        d = os.path.join(g.radice, "_cloud-gallery", "unione")
        os.makedirs(d, exist_ok=True)
        d = os.path.join(d, "vecchio-immich-" + time.strftime("%Y%m%d") + ".tsv.gz")
        shutil.copyfile(r, d)
        print(f"Registro salvato in {d}: per ogni file dice dov'era e dov'è adesso.")
    if os.path.exists(g.file_chiave):
        s, x = g.chiama("DELETE", "/api-keys/" + g.chiave()["id"])
        if s not in (200, 204):
            esci(f"non riesco a togliere la chiave ({s}: {x}): toglila nella galleria, Impostazioni account, Chiavi API")
        os.remove(g.file_chiave)
        print("Chiave tolta dalla galleria e da questo PC.")


def main():
    for f in (sys.stdout, sys.stderr):
        f.reconfigure(encoding="utf-8", errors="replace")
    a = argparse.ArgumentParser(description=__doc__.split("\n")[0], epilog="Guida: docs/9-unire-vecchio-immich.md")
    a.add_argument("--hd", help="HD della galleria (di solito lo trova da solo)")
    a.add_argument("--stato", default=os.path.join(QUI, ".unione"), help="cartella dove tenere il punto della situazione")
    a.add_argument("--margine", type=int, default=60, help="GB da lasciare sempre liberi sull'HD")
    c = a.add_subparsers(dest="comando", required=True)
    s = c.add_parser("esamina", help="cosa c'è nel vecchio Immich e cosa manca alla galleria")
    s.add_argument("cartella")
    c.add_parser("chiave", help="crea la chiave temporanea della galleria")
    s = c.add_parser("copia", help="porta foto, video e album")
    s.add_argument("--code", type=int, default=6, help="quanti lavori di Immich possono restare in attesa mentre si copia")
    c.add_parser("verifica", help="rilegge tutto dall'HD e confronta")
    s = c.add_parser("cartella", help="copia da una cartella all'altra i file che mancano")
    s.add_argument("da")
    s.add_argument("a")
    s.add_argument("--prova", action="store_true", help="dice solo cosa manca")
    s = c.add_parser("superfluo", help="anteprime e video convertiti del vecchio Immich")
    s.add_argument("--cancella", action="store_true")
    c.add_parser("fine", help="toglie la chiave e salva il registro")
    o = a.parse_args()
    st = Stato(os.path.abspath(o.stato))
    comandi = {"esamina": esamina, "chiave": chiave, "copia": copia, "verifica": verifica, "cartella": cartella, "superfluo": superfluo, "fine": fine}
    try:
        comandi[o.comando](o, Galleria(o.hd, st.cartella), st)
    except OSError as e:
        esci(f"un disco non risponde ({e}). Controlla che siano collegati tutti e due, poi rilancia lo stesso comando.")
    except KeyboardInterrupt:
        print("\nFermato. Rilanciando lo stesso comando riparte da qui.")
        sys.exit(130)


if __name__ == "__main__":
    main()

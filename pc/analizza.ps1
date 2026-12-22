# Analizza un disco di foto e video su un PC Windows con scheda NVIDIA: volti, mappa, anteprime.
# Il disco resta in sola lettura. Il risultato si porta poi sulla centrale: docs/6-analisi-su-pc.md
#
#   analizza.ps1 avvia -Disco D:\ -Nome francesco-1tb
#   analizza.ps1 account                     crea l'account di Immich (o entra) e avvia la lettura
#   analizza.ps1 stato                       a che punto è
#   analizza.ps1 completa                    ritenta le foto non riuscite
#   analizza.ps1 solo-foto                   lascia i video alla centrale
#   analizza.ps1 esporta -Dove C:\cartella   salva il risultato
#   analizza.ps1 ferma                       da fare prima di staccare il disco
#
# Per tenerlo come servizio di casa, che riceve le foto del telefono via Wi-Fi: docs/7-pc-in-casa.md
#   analizza.ps1 casa                        foto del telefono sul disco, Immich aperto alla rete di casa
#   analizza.ps1 sorveglia                   tiene acceso Immich solo quando c'è il disco (la avvia Windows)
param(
    [Parameter(Position = 0)][ValidateSet('avvia', 'account', 'stato', 'completa', 'solo-foto', 'esporta', 'ferma', 'casa', 'sorveglia')][string]$Azione = 'stato',
    [string]$Disco,
    [string]$Nome,
    [string]$Escludi = '',
    [string]$Dove,
    [string]$Cartella
)
$ErrorActionPreference = 'Stop'
$qui = $PSScriptRoot
$repo = Split-Path $qui
$fileEnv = Join-Path $qui '.env'
$fileEscludi = Join-Path $qui '.escludi'
$fileChiave = Join-Path $qui '.chiave'
$fileFermo = Join-Path $qui '.fermo'
$cartelleCasa = 'upload', 'library', 'profile', 'backups'
$url = 'http://127.0.0.1:2284/api'
$senzaBom = New-Object System.Text.UTF8Encoding $false

function Esci($testo) {
    if ($script:sorvegliando) { throw $testo }
    Write-Host "ERRORE: $testo" -ForegroundColor Red; exit 1
}

function Compose {
    $file = '-f', (Join-Path $repo 'centrale\docker-compose.yml'), '-f', (Join-Path $qui 'docker-compose.pc.yml')
    if ((Test-Path $fileEnv) -and (Valore 'CASA')) { $file += '-f', (Join-Path $qui 'casa.yml') }
    & docker compose --project-directory $qui @file @args
    if ($LASTEXITCODE -ne 0) { Esci "Docker ha risposto con un errore (codice $LASTEXITCODE)" }
}

function Api($metodo, $percorso, $corpo, $intestazioni) {
    if (-not $intestazioni) {
        if (-not (Test-Path $fileChiave)) { Esci 'prima serve: analizza.ps1 account' }
        $intestazioni = @{ 'x-api-key' = [IO.File]::ReadAllText($fileChiave).Trim() }
    }
    $p = @{ Method = $metodo; Uri = "$url$percorso"; Headers = $intestazioni; TimeoutSec = 60; UseBasicParsing = $true }
    if ($null -ne $corpo) {
        $p.ContentType = 'application/json; charset=utf-8'
        $p.Body = [Text.Encoding]::UTF8.GetBytes((ConvertTo-Json $corpo -Depth 6 -Compress))
    }
    # passare da una variabile separa gli elementi: altrimenti un elenco conta come un oggetto solo
    $risposta = Invoke-RestMethod @p
    $risposta
}

function Valore($chiave) {
    if (-not (Test-Path $fileEnv)) { Esci 'prima serve: analizza.ps1 avvia -Disco D:\ -Nome <nome>' }
    $riga = [IO.File]::ReadAllLines($fileEnv) | Where-Object { $_ -like "$chiave=*" } | Select-Object -First 1
    if ($riga) { $riga.Substring($chiave.Length + 1) }
}

function Code-Aperte {
    # le code che contano per l'analisi, con quanto resta da fare
    $nomi = [ordered]@{
        library = 'lettura del disco'; sidecar = 'file di accompagnamento'; metadataExtraction = 'date e luoghi'
        thumbnailGeneration = 'anteprime'; smartSearch = 'ricerca per contenuto'; faceDetection = 'ricerca dei volti'
        facialRecognition = 'raggruppamento delle persone'; ocr = 'testo nelle foto'; duplicateDetection = 'doppioni'
        videoConversion = 'video'; backgroundTask = 'altro'
    }
    $code = Api GET '/queues'
    foreach ($n in $nomi.Keys) {
        $s = ($code | Where-Object { $_.name -eq $n }).statistics
        if ($s) {
            [pscustomobject]@{
                Lavoro = $nomi[$n]; Restano = $s.active + $s.waiting + $s.delayed + $s.paused; Falliti = $s.failed
            }
        }
    }
}

function Del-Launcher {
    # Dal passaggio al launcher (docs/8-launcher.md) la galleria di questo PC la gestisce "Avvia Galleria.exe":
    # questo script non deve più accenderla o fermarla, altrimenti userebbe la configurazione vecchia.
    $f = Join-Path $env:LOCALAPPDATA 'CloudGallery\disco.json'
    if (-not (Test-Path $f)) { return $false }
    try { return ((Get-Content $f -Raw -Encoding UTF8 | ConvertFrom-Json).progetto -eq 'cloud-gallery-pc') } catch { return $false }
}

function Controlla-Disco($d) {
    if (-not (Test-Path $d) -or -not (Get-ChildItem $d -Force | Select-Object -First 1)) { Esci "$d non è collegato o è vuoto" }
}

function Docker-Acceso {
    # docker info può uscire con 0 anche quando il motore risponde con un errore: conta solo la versione del server.
    $v = & { $ErrorActionPreference = 'Continue'; & docker version --format '{{.Server.Version}}' 2>$null }
    return ($LASTEXITCODE -eq 0 -and "$v".Trim() -ne '')
}

function Avvia {
    if (-not (Docker-Acceso)) { Esci 'Docker Desktop non è acceso: aprilo e riprova' }
    if (Test-Path $fileEnv) {
        if (($Disco -and $Disco -ne (Valore 'DISCO')) -or ($Nome -and $Nome -ne (Valore 'NOME'))) {
            Esci "è già preparata l'analisi di $(Valore 'DISCO') con nome $(Valore 'NOME')"
        }
    }
    else {
        if (-not $Disco -or -not $Nome) { Esci 'servono -Disco e -Nome, per esempio: avvia -Disco D:\ -Nome francesco-1tb' }
        if ($Nome -cnotmatch '^[a-z0-9][a-z0-9-]{0,30}$') { Esci 'il nome può avere solo lettere minuscole, numeri e trattini' }
        Controlla-Disco $Disco
        $versione = ([IO.File]::ReadAllLines((Join-Path $repo 'centrale\esempio.env')) | Where-Object { $_ -like 'IMMICH_VERSION=*' }).Split('=')[1]
        $caso = New-Object byte[] 24
        [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($caso)
        $password = -join ($caso | ForEach-Object { $_.ToString('x2') })
        $righe = @(
            '# Creato da analizza.ps1. Contiene una password: non va su GitHub.'
            "IMMICH_VERSION=$versione"
            'VARIANTE=-cuda'
            'TZ=Europe/Rome'
            "DISCO=$Disco"
            "NOME=$Nome"
            'UPLOAD_LOCATION=dati'
            'DB_DATA_LOCATION=database'
            "DB_PASSWORD=$password"
            'DB_USERNAME=postgres'
            'DB_DATABASE_NAME=immich'
            '# La lettura la avvia questo script: quella automatica, con il disco staccato, svuoterebbe la galleria.'
            'IMMICH_CONFIG_LIBRARY_SCAN_ENABLED=false'
            '# Nessuna copia ridotta dei video: riempirebbe il disco del PC.'
            'IMMICH_CONFIG_FFMPEG_TRANSCODE=disabled'
            '# Immich legge ogni video per intero: più file insieme paralizzano un hard disk (da 30 MB/s a meno di 1).'
            'IMMICH_CONFIG_JOB_METADATA_EXTRACTION_CONCURRENCY=1'
            'IMMICH_CONFIG_JOB_THUMBNAIL_GENERATION_CONCURRENCY=2'
        )
        [IO.File]::WriteAllText($fileEnv, ($righe -join "`n") + "`n", $senzaBom)
        [IO.File]::WriteAllText($fileEscludi, (($Escludi -split ';' | ForEach-Object { $_.Trim() } | Where-Object { $_ }) -join "`n"), $senzaBom)
    }
    Controlla-Disco (Valore 'DISCO')
    if ((Valore 'CASA') -and -not (Casa-Pronta (Valore 'CASA'))) { Esci "in $(Valore 'CASA') mancano i file .immich: è il disco giusto?" }
    Remove-Item $fileFermo -ErrorAction SilentlyContinue
    Compose up -d --quiet-pull
    Write-Host 'Attendo che Immich risponda'
    $fine = (Get-Date).AddMinutes(5)
    while ($true) {
        try { if ((Invoke-RestMethod "$url/server/ping" -TimeoutSec 5).res -eq 'pong') { break } } catch { Start-Sleep -Seconds 2 }
        if ((Get-Date) -gt $fine) { Esci 'Immich non risponde: docker logs cg_pc_server' }
    }
    Write-Host 'Attendo i modelli per i volti: la prima volta sono circa 2 GB da scaricare'
    $fine = (Get-Date).AddHours(3)
    while ($true) {
        $volti = & docker inspect -f '{{.State.Status}} {{.State.Health.Status}}' cg_pc_volti
        if ($volti -eq 'running healthy') { break }
        if ($volti -notlike 'running*' -or (Get-Date) -gt $fine) { Esci "il servizio dei volti non parte ($volti): docker logs --tail 50 cg_pc_volti" }
        Start-Sleep -Seconds 3
    }
    Write-Host 'Immich è pronto su http://localhost:2284'
    if (-not (Test-Path $fileChiave)) { Write-Host 'Adesso: analizza.ps1 account' }
}

function Casa-Pronta($casa) {
    # il file .immich in ogni cartella dice che è il disco giusto ed è collegato
    # (niente Join-Path: se la lettera del disco non esiste dà errore invece di rispondere "non pronta")
    foreach ($c in $cartelleCasa) { if (-not (Test-Path "$casa\$c\.immich")) { return $false } }
    $true
}

function Indirizzi {
    Get-NetIPAddress -AddressFamily IPv4 -ErrorAction SilentlyContinue |
        Where-Object { $_.PrefixOrigin -in 'Dhcp', 'Manual' -and $_.InterfaceAlias -notmatch 'vEthernet|Loopback' } |
        ForEach-Object { "  http://$($_.IPAddress):2284   ($($_.InterfaceAlias))" }
}

function Casa {
    $disco = Valore 'DISCO'
    Controlla-Disco $disco
    if (-not $Cartella) { $Cartella = Join-Path $disco 'immich' }
    $Cartella = $Cartella.TrimEnd('\')
    if (-not (Docker-Acceso)) { Esci 'Docker Desktop non è acceso: pc\sblocca-docker.ps1' }
    foreach ($c in $cartelleCasa) { $null = New-Item -ItemType Directory -Force (Join-Path $Cartella $c) }
    if (-not (Casa-Pronta $Cartella)) {
        # La prima volta porta sul disco ciò che Immich ha già in quelle cartelle: i file .immich e le copie del database.
        & docker stop cg_pc_server *> $null
        $immagine = "ghcr.io/immich-app/immich-server:$(Valore 'IMMICH_VERSION')"
        & docker run --rm -v 'cloud-gallery-pc_dati:/da:ro' -v "${Cartella}:/a" --entrypoint sh $immagine -c 'for c in upload library profile backups; do cp -r /da/$c/. /a/$c/ || exit 1; done'
        if ($LASTEXITCODE -ne 0 -or -not (Casa-Pronta $Cartella)) { Esci "copia in $Cartella non riuscita" }
    }
    $via = 'CASA', 'IMMICH_CONFIG_STORAGE_TEMPLATE_ENABLED', 'IMMICH_CONFIG_STORAGE_TEMPLATE_TEMPLATE', 'IMMICH_CONFIG_NEW_VERSION_CHECK_ENABLED'
    $righe = @([IO.File]::ReadAllLines($fileEnv) | Where-Object { $r = $_; $_ -notlike '# Servizio di casa*' -and -not ($via | Where-Object { $r -like "$_=*" }) })
    $righe += @(
        '# Servizio di casa: le foto del telefono vanno sul disco. Funziona anche senza internet.'
        "CASA=$Cartella"
        'IMMICH_CONFIG_NEW_VERSION_CHECK_ENABLED=false'
    )
    [IO.File]::WriteAllText($fileEnv, ($righe -join "`n") + "`n", $senzaBom)
    Avvia
    Write-Host "Le foto del telefono andranno in $Cartella\library. Nell'app Immich usa uno di questi indirizzi:"
    Indirizzi | Out-Host
    Write-Host 'Per farlo ripartire da solo a ogni accensione: pc\casa-admin.ps1, una volta, come amministratore.'
}

function Sorveglia {
    # Gira di nascosto da quando si entra in Windows (operazione pianificata "Cloud Gallery").
    # Senza il disco Immich resta fermo: le foto non devono finire altrove. Scrive solo i cambiamenti.
    $script:sorvegliando = $true
    # i messaggi di Docker non sono errori: conta solo il codice di uscita
    $ErrorActionPreference = 'Continue'
    $registro = Join-Path $qui 'sorveglia.log'
    $casa = Valore 'CASA'
    if (-not $casa) { Write-Host 'prima serve: analizza.ps1 casa'; exit 1 }
    $script:ultimo = ''
    $senzaDocker = 0; $tentativi = 0
    function Scrivi($t) {
        if ($t -ne $script:ultimo) { [IO.File]::AppendAllText($registro, "$(Get-Date -Format 'dd/MM HH:mm') $t`n", $senzaBom); $script:ultimo = $t }
    }
    while ($true) {
        try {
            if (Del-Launcher) { Scrivi 'questo PC ora usa il launcher: la vecchia sorveglianza si ferma'; exit 0 }
            if (-not (Docker-Acceso)) {
                $senzaDocker++
                if ($senzaDocker % 5 -eq 0) { Scrivi 'Docker non risponde: provo a riaccenderlo'; & powershell -NoProfile -ExecutionPolicy Bypass -File (Join-Path $qui 'sblocca-docker.ps1') *> $null }
                else { Scrivi 'aspetto Docker Desktop' }
            }
            elseif (Test-Path $fileFermo) { Scrivi 'fermato a mano con "ferma": riparte con "avvia"' }
            else {
                $senzaDocker = 0
                $acceso = (& docker inspect -f '{{.State.Running}}' cg_pc_server 2>$null) -eq 'true'
                if ($acceso) { & docker exec cg_pc_server test -f /data/upload/.immich *> $null; $vede = $LASTEXITCODE -eq 0 }
                if (Casa-Pronta $casa) {
                    if ($acceso -and $vede) { Scrivi 'Immich acceso, disco collegato'; $tentativi = 0 }
                    elseif ($tentativi -ge 3) {
                        # Docker non vede un disco collegato dopo l'avvio: va riacceso
                        Scrivi 'Docker non vede il disco: lo riavvio'; & docker desktop restart --timeout 300 *> $null; $tentativi = 0
                    }
                    else { Scrivi 'disco collegato: avvio Immich'; $tentativi++; Compose up -d --quiet-pull *> $null }
                }
                elseif ($acceso) { Scrivi 'disco staccato: fermo Immich'; Compose stop immich-server *> $null }
                else { Scrivi 'aspetto il disco' }
            }
        }
        catch { Scrivi "errore: $_" }
        Start-Sleep -Seconds $(if ($env:CG_ATTESA) { [int]$env:CG_ATTESA } else { 60 })
    }
}

function Solo-Foto {
    # I video sono gli ultimi lavori di "date e luoghi", e leggerli per intero frena le foto.
    # Si svuota solo l'elenco dei lavori: i video restano in galleria e la centrale li riprende da qui.
    $null = Api PUT '/jobs/metadataExtraction' @{ command = 'empty'; force = $false }
    if ((Valore 'VIDEO') -ne 'no') { [IO.File]::AppendAllText($fileEnv, "# I video li legge la centrale`nVIDEO=no`n", $senzaBom) }
    Write-Host 'Video tolti dalla coda: il PC finisce le foto. A che punto è: analizza.ps1 stato'
}

function In-Chiaro($sicura) {
    $p = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($sicura)
    try { [Runtime.InteropServices.Marshal]::PtrToStringBSTR($p) } finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($p) }
}

function Account {
    $nomeDisco = Valore 'NOME'
    $nuovo = -not (Invoke-RestMethod "$url/server/config" -TimeoutSec 20).isInitialized
    if ($nuovo) {
        Write-Host "Crea il tuo account di Immich. Resta su questo PC e poi passa alla centrale: usa una password che ricorderai."
        $persona = Read-Host 'Nome'
    }
    else { Write-Host 'Entra con il tuo account di Immich.' }
    $email = Read-Host 'Email (serve solo per entrare)'
    $password = In-Chiaro (Read-Host 'Password (non viene mostrata)' -AsSecureString)
    if ($nuovo) {
        if ($password.Length -lt 8) { Esci 'usa almeno 8 caratteri' }
        if ($password -cne (In-Chiaro (Read-Host 'Ripeti la password' -AsSecureString))) { Esci 'le due password sono diverse: rilancia il comando' }
        $null = Api POST '/auth/admin-sign-up' @{ name = $persona; email = $email; password = $password } @{ Accept = 'application/json' }
    }
    try { $accesso = Api POST '/auth/login' @{ email = $email; password = $password } @{ Accept = 'application/json' } }
    catch { Esci 'email o password non accettate' }
    $sessione = @{ Authorization = "Bearer $($accesso.accessToken)" }
    # questa chiave può leggere lo stato e avviare la lettura: non può cancellare foto
    $permessi = 'library.read', 'library.create', 'library.update', 'library.statistics', 'user.read', 'queue.read',
    'job.create', 'person.read', 'map.read', 'maintenance', 'asset.statistics'
    $chiave = Api POST '/api-keys' @{ name = 'analisi-su-pc'; permissions = $permessi } $sessione
    [IO.File]::WriteAllText($fileChiave, $chiave.secret, $senzaBom)
    $null = Api POST '/auth/logout' $null $sessione

    $percorso = "/mnt/archivi/$nomeDisco"
    $raccolta = Api GET '/libraries' | Where-Object { $_.importPaths -contains $percorso } | Select-Object -First 1
    if (-not $raccolta) {
        # telefono, immich e nodi sono le cartelle del progetto: le foto del telefono si importano a parte
        $fuori = @('**/$RECYCLE.BIN/**', '**/System Volume Information/**', '**/lost+found/**', '**/Thumbs.db', '**/._*')
        $fuori += 'telefono', 'immich', 'nodi', '_cloud-gallery' | ForEach-Object { "$percorso/$_/**" }
        $fuori += [IO.File]::ReadAllLines($fileEscludi) | Where-Object { $_ } | ForEach-Object { "$percorso/$_/**" }
        $raccolta = Api POST '/libraries' @{ ownerId = $accesso.userId; name = $nomeDisco; importPaths = @($percorso); exclusionPatterns = $fuori }
    }
    $null = Api POST "/libraries/$($raccolta.id)/scan"
    Write-Host "Immich sta leggendo il disco. Guarda la galleria su http://localhost:2284"
    Write-Host 'A che punto è: analizza.ps1 stato'
}

function Stato {
    $percorso = "/mnt/archivi/$(Valore 'NOME')"
    $raccolta = Api GET '/libraries' | Where-Object { $_.importPaths -contains $percorso } | Select-Object -First 1
    $numeri = Api GET "/libraries/$($raccolta.id)/statistics"
    $persone = Api GET '/people?size=1'
    $mappa = @(Api GET '/map/markers').Count
    Write-Host "Foto: $($numeri.photos)   Video: $($numeri.videos)   Sulla mappa: $mappa   Persone trovate: $($persone.total)"
    $code = @(Code-Aperte)
    $code | Where-Object { $_.Restano -or $_.Falliti } | Format-Table -AutoSize | Out-Host
    if (($code | Measure-Object Restano -Sum).Sum -gt 0) { Write-Host 'Analisi in corso.' }
    elseif (($code | Measure-Object Falliti -Sum).Sum -gt 0) { Write-Host 'Analisi finita, ma alcuni file non sono riusciti. Ritenta: analizza.ps1 completa' }
    else { Write-Host 'Analisi finita.' }
    if (Valore 'CASA') { Write-Host 'Indirizzi per il telefono:'; Indirizzi | Out-Host }
}

function Completa {
    # force = false: solo ciò che manca. Immich da solo non riprova.
    $code = 'metadataExtraction', 'thumbnailGeneration', 'smartSearch', 'faceDetection', 'ocr'
    # dopo "solo-foto" le prime due rimetterebbero in coda i video
    if ((Valore 'VIDEO') -eq 'no') { $code = $code | Select-Object -Skip 2 }
    foreach ($coda in $code) {
        try {
            $null = Api PUT "/jobs/$coda" @{ command = 'clear-failed'; force = $false }
            $null = Api PUT "/jobs/$coda" @{ command = 'start'; force = $false }
        }
        catch { Write-Host "$coda sta ancora lavorando: rilancia più tardi" }
    }
    Write-Host 'Rimesso in coda ciò che mancava. A che punto è: analizza.ps1 stato'
}

function Esporta {
    if (-not $Dove) { Esci 'serve -Dove, la cartella in cui salvare il risultato' }
    if ((@(Code-Aperte) | Measure-Object Restano -Sum).Sum -gt 0) { Esci 'analisi ancora in corso: aspetta che "stato" dica "Analisi finita"' }
    $cartella = Join-Path $Dove "analisi-$(Valore 'NOME')-$(Get-Date -Format yyyyMMdd-HHmm)"
    $null = New-Item -ItemType Directory $cartella
    $prima = @((Api GET '/admin/database-backups').backups.filename)
    $null = Api POST '/jobs' @{ name = 'backup-database' }
    $fine = (Get-Date).AddMinutes(15)
    do {
        Start-Sleep -Seconds 2
        if ((Get-Date) -gt $fine) { Esci 'Immich non ha salvato il database: docker logs cg_pc_server' }
        $salvato = (Api GET '/admin/database-backups').backups.filename | Where-Object { $prima -notcontains $_ } | Select-Object -First 1
        $attiva = (Api GET '/queues' | Where-Object { $_.name -eq 'backupDatabase' }).statistics.active
    } until ($salvato -and $attiva -eq 0)
    $immagine = "ghcr.io/immich-app/immich-server:$(Valore 'IMMICH_VERSION')"
    $comune = 'run', '--rm', '--volumes-from', 'cg_pc_server:ro', '-v', "${cartella}:/fuori"
    & docker @comune --entrypoint cp $immagine "/data/backups/$salvato" /fuori/
    if ($LASTEXITCODE -ne 0) { Esci 'copia del database non riuscita' }
    & docker @comune --entrypoint tar $immagine -cf /fuori/anteprime.tar -C /data/thumbs .
    if ($LASTEXITCODE -ne 0) { Esci 'copia delle anteprime non riuscita' }
    & docker @comune --entrypoint tar $immagine -df /fuori/anteprime.tar -C /data/thumbs
    if ($LASTEXITCODE -ne 0) { Esci 'le anteprime salvate sono diverse dalle originali: rilancia' }
    Get-ChildItem $cartella | Select-Object Name, @{ n = 'MB'; e = { [math]::Round($_.Length / 1MB, 1) } } | Format-Table -AutoSize | Out-Host
    Write-Host "Risultato salvato in $cartella"
    Write-Host 'Contiene volti e luoghi di persone vere: non va su GitHub.'
}

if ($Azione -notin 'stato', 'esporta', 'sorveglia' -and (Del-Launcher)) {
    Esci 'questo PC ora è gestito dal launcher: usa "Avvia Galleria.exe" sull''HD (docs/8-launcher.md)'
}

switch ($Azione) {
    'avvia' { Avvia }
    'account' { Account }
    'stato' { Stato }
    'completa' { Completa }
    'solo-foto' { Solo-Foto }
    'esporta' { Esporta }
    'casa' { Casa }
    'sorveglia' { Sorveglia }
    'ferma' { Compose stop; [IO.File]::WriteAllText($fileFermo, '', $senzaBom); Write-Host 'Fermato: ora si può espellere il disco. Il risultato resta su questo PC.' }
}

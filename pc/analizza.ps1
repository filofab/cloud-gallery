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
param(
    [Parameter(Position = 0)][ValidateSet('avvia', 'account', 'stato', 'completa', 'solo-foto', 'esporta', 'ferma')][string]$Azione = 'stato',
    [string]$Disco,
    [string]$Nome,
    [string]$Escludi = '',
    [string]$Dove
)
$ErrorActionPreference = 'Stop'
$qui = $PSScriptRoot
$repo = Split-Path $qui
$fileEnv = Join-Path $qui '.env'
$fileEscludi = Join-Path $qui '.escludi'
$fileChiave = Join-Path $qui '.chiave'
$url = 'http://127.0.0.1:2284/api'
$senzaBom = New-Object System.Text.UTF8Encoding $false

function Esci($testo) { Write-Host "ERRORE: $testo" -ForegroundColor Red; exit 1 }

function Compose {
    & docker compose --project-directory $qui -f (Join-Path $repo 'centrale\docker-compose.yml') -f (Join-Path $qui 'docker-compose.pc.yml') @args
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

function Controlla-Disco($d) {
    if (-not (Test-Path $d) -or -not (Get-ChildItem $d -Force | Select-Object -First 1)) { Esci "$d non è collegato o è vuoto" }
}

function Avvia {
    & docker info --format '{{.ServerVersion}}' *> $null
    if ($LASTEXITCODE -ne 0) { Esci 'Docker Desktop non è acceso: aprilo e riprova' }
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

switch ($Azione) {
    'avvia' { Avvia }
    'account' { Account }
    'stato' { Stato }
    'completa' { Completa }
    'solo-foto' { Solo-Foto }
    'esporta' { Esporta }
    'ferma' { Compose stop; Write-Host 'Fermato: ora si può espellere il disco. Il risultato resta su questo PC.' }
}

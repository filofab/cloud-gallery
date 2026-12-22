# Compila il launcher dentro Docker (su questo PC Go non serve installarlo) e, con -SuHD, lo copia sull'HD.
#   .\launcher\costruisci.ps1                 compila in launcher\dist
#   .\launcher\costruisci.ps1 -SuHD D:\       compila e copia "Avvia Galleria.exe", la versione per Linux e il LEGGIMI
param([string]$SuHD = '', [switch]$SenzaProve)
$ErrorActionPreference = 'Stop'
$qui = $PSScriptRoot
$repo = Split-Path $qui -Parent

# il file di Immich dentro il launcher deve essere quello ufficiale della centrale
$a = Get-FileHash (Join-Path $repo 'centrale\docker-compose.yml')
$b = Get-FileHash (Join-Path $qui 'compose\docker-compose.yml')
if ($a.Hash -ne $b.Hash) { throw 'launcher\compose\docker-compose.yml è diverso da centrale\docker-compose.yml: copialo prima di compilare' }

$versione = Get-Date -Format 'yyyy.MM.dd-HHmm'
$go = 'golang:1.25-alpine'
$base = @('run', '--rm', '-v', "${qui}:/src", '-v', 'cg-go-cache:/go/pkg/mod', '-v', 'cg-go-build:/root/.cache/go-build', '-w', '/src', '-e', 'CGO_ENABLED=0')
if (-not $SenzaProve) {
    & docker @base $go go test ./...
    if ($LASTEXITCODE -ne 0) { throw 'le prove automatiche non passano' }
}
$opz = "-s -w -X main.versione=$versione"
& docker @base -e GOOS=windows -e GOARCH=amd64 $go go build -trimpath -ldflags "$opz -H=windowsgui" -o dist/avvia-galleria.exe .
if ($LASTEXITCODE -ne 0) { throw 'compilazione per Windows non riuscita' }
& docker @base -e GOOS=linux -e GOARCH=amd64 $go go build -trimpath -ldflags $opz -o dist/avvia-galleria-linux .
if ($LASTEXITCODE -ne 0) { throw 'compilazione per Linux non riuscita' }
Write-Host "Launcher $versione in $qui\dist"

if ($SuHD) {
    if (-not (Test-Path (Join-Path $SuHD '_cloud-gallery\config.json'))) { throw "$SuHD non è l'HD di una galleria (manca _cloud-gallery\config.json)" }
    Copy-Item (Join-Path $qui 'dist\avvia-galleria.exe') (Join-Path $SuHD 'Avvia Galleria.exe') -Force
    Copy-Item (Join-Path $qui 'dist\avvia-galleria-linux') (Join-Path $SuHD 'Avvia Galleria (Linux)') -Force
    Copy-Item (Join-Path $qui 'LEGGIMI.txt') (Join-Path $SuHD 'LEGGIMI - Galleria.txt') -Force
    Write-Host "Copiato su $SuHD"
}

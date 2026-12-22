# Docker Desktop a volte non parte: restano in %LOCALAPPDATA%\Docker\run dei file di collegamento
# che Windows non riesce più ad aprire né a cancellare. Questo script sposta da parte la cartella
# (non cancella nulla) e riaccende Docker Desktop. Si può rilanciare senza danni.
$ErrorActionPreference = 'Continue'
$run = Join-Path $env:LOCALAPPDATA 'Docker\run'
# docker info può uscire con 0 anche se il motore risponde con un errore: conta solo la versione del server.
$v = & docker version --format '{{.Server.Version}}' 2>$null
if ($LASTEXITCODE -eq 0 -and "$v".Trim()) { Write-Host 'Docker Desktop è già acceso.'; exit 0 }
$bloccati = @()
if (Test-Path $run) {
    foreach ($f in Get-ChildItem $run -Force -ErrorAction SilentlyContinue) {
        try { $null = [IO.File]::GetAttributes($f.FullName); Remove-Item -LiteralPath $f.FullName -Force -ErrorAction Stop }
        catch { $bloccati += $f.Name }
    }
    if ($bloccati) {
        $nuovo = "run.bloccata-$(Get-Date -Format yyyyMMdd-HHmmss)"
        Rename-Item $run $nuovo
        Write-Host "File bloccati ($($bloccati -join ', ')): cartella spostata in $nuovo"
    }
}
& docker desktop start --timeout 240
& docker version --format 'Docker acceso, versione {{.Server.Version}}'

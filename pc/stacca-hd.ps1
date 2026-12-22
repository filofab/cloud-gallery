# Stacca l'HD della galleria quando "Stacca in sicurezza" risponde che è ancora in uso, ma nessun programma lo usa:
# a volte lo tiene aperto Windows stesso, per conto di un driver (antivirus, copie disco).
# Scrive sull'HD ciò che è ancora in memoria, chiude il volume come fa chkdsk e chiede a Windows di espellerlo.
# Non cancella e non cambia nessun file. Se un programma sta usando l'HD si ferma e dice quale.
#
#   .\pc\stacca-hd.ps1          controlla, chiede il permesso di Windows e stacca
#   .\pc\stacca-hd.ps1 -Prova   solo i controlli, senza toccare il disco
#
# Prima: "Stacca in sicurezza" nella pagina del launcher (salva la galleria), poi "Spegni Docker Desktop".
# I dettagli finiscono in pc\stacca-hd.log.
param([string]$Disco = '', [switch]$Prova, [string]$Id = '')
$ErrorActionPreference = 'Stop'
$registro = Join-Path $PSScriptRoot 'stacca-hd.log'

$codice = @'
using System; using System.Collections.Generic; using System.ComponentModel; using System.Diagnostics; using System.IO;
using System.Runtime.InteropServices; using System.Threading; using Microsoft.Win32.SafeHandles;

public static class StaccaHD {
  [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
  static extern SafeFileHandle CreateFileW(string nome, uint accesso, uint condivisione, IntPtr sic, uint modo, uint opzioni, IntPtr modello);
  [DllImport("kernel32.dll", SetLastError = true)] static extern bool FlushFileBuffers(SafeFileHandle h);
  [DllImport("kernel32.dll", SetLastError = true)]
  static extern bool DeviceIoControl(SafeFileHandle h, uint codice, IntPtr ing, int lIng, IntPtr usc, int lUsc, out int resi, IntPtr sovr);
  [DllImport("kernel32.dll")] static extern IntPtr GetCurrentProcess();
  [DllImport("kernel32.dll")] static extern bool CloseHandle(IntPtr h);
  [DllImport("cfgmgr32.dll", CharSet = CharSet.Unicode)] static extern int CM_Locate_DevNodeW(out uint dev, string id, uint opz);
  [DllImport("cfgmgr32.dll")] static extern int CM_Get_Parent(out uint padre, uint dev, uint opz);
  [DllImport("cfgmgr32.dll", CharSet = CharSet.Unicode)] static extern int CM_Request_Device_EjectW(uint dev, out uint veto, [In, Out] char[] nome, int lung, uint opz);
  [StructLayout(LayoutKind.Sequential)] struct IOSB { public IntPtr Stato; public IntPtr Info; }
  [DllImport("ntdll.dll")] static extern int NtQueryInformationFile(SafeFileHandle h, out IOSB io, IntPtr buf, int len, int classe);
  [StructLayout(LayoutKind.Sequential, Pack = 4)] struct TP { public uint N; public long Luid; public uint Attr; }
  [DllImport("advapi32.dll", SetLastError = true)] static extern bool OpenProcessToken(IntPtr p, uint a, out IntPtr t);
  [DllImport("advapi32.dll", CharSet = CharSet.Unicode, SetLastError = true)] static extern bool LookupPrivilegeValueW(string s, string n, out long luid);
  [DllImport("advapi32.dll", SetLastError = true)] static extern bool AdjustTokenPrivileges(IntPtr t, bool tutti, ref TP tp, int l, IntPtr a, IntPtr b);

  static string Errore() { return new Win32Exception(Marshal.GetLastWin32Error()).Message; }

  // Come "Rimozione sicura dell'hardware". Vuoto se riesce, altrimenti il motivo del rifiuto.
  public static string Espelli(string pnp) {
    uint disco, usb, veto;
    int r = CM_Locate_DevNodeW(out disco, pnp, 0); if (r != 0) return "disco non trovato (codice " + r + ")";
    r = CM_Get_Parent(out usb, disco, 0); if (r != 0) return "dispositivo USB non trovato (codice " + r + ")";
    var nome = new char[512];   // tutto a zero: Windows non sempre chiude il testo
    r = CM_Request_Device_EjectW(usb, out veto, nome, nome.Length, 0);
    return r == 0 && veto == 0 ? "" : "Windows rifiuta (codice " + r + ", veto " + veto + ", " + new string(nome).Split('\0')[0] + ")";
  }

  // Scrive i dati rimasti in memoria e chiude il volume. Con il volume bloccato per noi se possibile, altrimenti comunque.
  static string Chiudi(string volume, List<string> note) {
    using (var h = CreateFileW(volume, 0xC0000000, 3, IntPtr.Zero, 3, 0, IntPtr.Zero)) {
      if (h.IsInvalid) return "non posso aprire il volume: " + Errore();
      if (!FlushFileBuffers(h)) return "non riesco a scrivere i dati rimasti in memoria: " + Errore();
      int n; bool bloccato = false;
      for (int i = 0; i < 8 && !bloccato; i++) { bloccato = DeviceIoControl(h, 0x00090018, IntPtr.Zero, 0, IntPtr.Zero, 0, out n, IntPtr.Zero); if (!bloccato) Thread.Sleep(250); }
      if (!DeviceIoControl(h, 0x00090020, IntPtr.Zero, 0, IntPtr.Zero, 0, out n, IntPtr.Zero)) return "Windows non chiude il volume: " + Errore();
      note.Add(bloccato ? "volume chiuso" : "volume chiuso anche se Windows lo teneva aperto");
    }
    return "";
  }

  public static string Stacca(string volume, string pnp, List<string> note) {
    string e = "";
    for (int giro = 1; giro <= 3; giro++) {
      e = Chiudi(volume, note); if (e != "") return e;
      e = Espelli(pnp); if (e == "") return "";
      note.Add("giro " + giro + ": " + e); Thread.Sleep(700);
    }
    return e;
  }

  // Solo per capire la causa: quali file di servizio dell'HD sono aperti, e da quali processi (4 = Windows).
  static void Guarda(string p, List<string> o, bool diErrore) {
    using (var h = CreateFileW(p, 0x80, 7, IntPtr.Zero, 3, 0x02000000, IntPtr.Zero)) {
      if (h.IsInvalid) { if (diErrore) o.Add(p + ": non apribile (" + Marshal.GetLastWin32Error() + ")"); return; }
      IntPtr b = Marshal.AllocHGlobal(65536);
      try {
        IOSB io; if (NtQueryInformationFile(h, out io, b, 65536, 47) != 0) return;
        int n = Marshal.ReadInt32(b), io_ = Process.GetCurrentProcess().Id; string chi = "";
        for (int i = 0; i < n; i++) { long id = Marshal.ReadIntPtr(b, IntPtr.Size + i * IntPtr.Size).ToInt64(); if (id != io_) chi += " " + id; }
        if (chi != "") o.Add(p + " aperto da" + chi);
      } finally { Marshal.FreeHGlobal(b); }
    }
  }
  public static string[] Aperti(string radice, int secondi) {
    var o = new List<string>(); IntPtr t; long luid;
    if (OpenProcessToken(GetCurrentProcess(), 0x28, out t)) {
      if (LookupPrivilegeValueW(null, "SeBackupPrivilege", out luid)) { var tp = new TP { N = 1, Luid = luid, Attr = 2 }; AdjustTokenPrivileges(t, false, ref tp, 0, IntPtr.Zero, IntPtr.Zero); }
      CloseHandle(t);
    }
    foreach (string f in new[] { @"$Extend\$RmMetadata\$TxfLog\$TxfLog.blf", @"$Extend\$RmMetadata\$Repair", @"$Extend\$UsnJrnl" }) Guarda(radice + f, o, true);
    var orologio = Stopwatch.StartNew(); var coda = new Queue<string>(); coda.Enqueue(radice + "System Volume Information"); int visti = 0;
    while (coda.Count > 0 && orologio.Elapsed.TotalSeconds < secondi) {
      string d = coda.Dequeue();
      try {
        foreach (var f in new DirectoryInfo(d).EnumerateFileSystemInfos()) {
          if (orologio.Elapsed.TotalSeconds >= secondi) break;
          visti++; Guarda(f.FullName, o, false);
          if ((f.Attributes & FileAttributes.Directory) != 0 && (f.Attributes & FileAttributes.ReparsePoint) == 0) coda.Enqueue(f.FullName);
        }
      } catch (Exception e) { o.Add(d + ": " + e.GetType().Name); }
    }
    o.Add(visti + " file di servizio guardati"); return o.ToArray();
  }
}
'@

function Scrivi([string]$t) { Add-Content -LiteralPath $registro -Encoding UTF8 -Value ('{0:yyyy-MM-dd HH:mm:ss} {1}' -f (Get-Date), $t) }

# Trova l'HD e controlla che sia proprio lui: un disco USB con dentro la galleria, mai quello di Windows.
function Trova-HD([string]$scelto) {
    if ($scelto) { $lettere = @($scelto.Substring(0, 1).ToUpper()) }
    else { $lettere = @([IO.DriveInfo]::GetDrives() | Where-Object { "$($_.DriveType)" -in 'Fixed', 'Removable' } | ForEach-Object { $_.Name.Substring(0, 1) }) }
    $trovati = @($lettere | Where-Object { Test-Path -LiteralPath "${_}:\_cloud-gallery\config.json" })
    if ($trovati.Count -eq 0) { throw "non trovo l'HD della galleria: forse è già staccato" }
    if ($trovati.Count -gt 1) { throw "ci sono più HD di galleria ($($trovati -join ', ')): indica quale con -Disco" }
    $l = $trovati[0]
    if ("${l}:" -eq $env:SystemDrive) { throw "${l}: è il disco di Windows, non lo tocco" }
    $d = Get-Partition -DriveLetter $l | Get-Disk
    if ("$($d.BusType)" -ne 'USB' -or $d.IsBoot -or $d.IsSystem) { throw "${l}: non è un disco USB esterno, non lo tocco" }
    $w = Get-CimInstance Win32_DiskDrive -Filter "Index=$($d.Number)"
    [pscustomobject]@{ Lettera = $l; Nome = $d.FriendlyName; GB = [math]::Round($d.Size / 1GB); PNP = $w.PNPDeviceID }
}

# Con Docker o WSL accesi chiudere il volume li blocca fino al riavvio del PC: prima vanno spenti.
function Docker-Acceso { [bool](Get-Process 'Docker Desktop', 'com.docker.backend', 'vmmemWSL', 'vmmem' -ErrorAction SilentlyContinue) }

# Chi ha impedito l'espulsione, dal registro di Windows (evento 225): "Windows", "Docker" o il nome del programma.
function Chi-Blocca([datetime]$da, [string]$pnp, [datetime]$fino = [datetime]::MaxValue) {
    $seriale = ($pnp.Split('\')[-1] -split '&')[0]
    $eventi = Get-WinEvent -FilterHashtable @{ LogName = 'System'; ProviderName = 'Microsoft-Windows-Kernel-PnP'; Id = 225; StartTime = $da } -ErrorAction SilentlyContinue
    if (-not $eventi) { return }
    $eventi | Where-Object { $_.TimeCreated -le $fino -and "$($_.Properties[4].Value)".EndsWith($seriale, [StringComparison]::OrdinalIgnoreCase) } | ForEach-Object {
        $exe = [string]$_.Properties[2].Value
        if ([int]$_.Properties[0].Value -eq 4) { 'Windows' }
        elseif ("$($_.Properties[6].Value)" -match 'DFB65C4C-B34F-435D-AFE9-A86218684AA8' -or $exe -match '\\(wslservice|com\.docker[^\\]*|vmmem\w*)(\.exe)?$') { 'Docker' }
        else { [IO.Path]::GetFileName($exe) }
    } | Sort-Object -Unique
}

# La parte che chiede il permesso di Windows. Risponde vuoto se l'HD si può staccare, altrimenti il motivo.
function Stacca-HD($hd) {
    Add-Type -TypeDefinition $codice
    $inizio = Get-Date
    $e = [StaccaHD]::Espelli($hd.PNP)
    if (-not $e) { return '' }
    Scrivi "tentativo normale: $e"
    $chi = @()
    for ($i = 0; $i -lt 8 -and $chi.Count -eq 0; $i++) { Start-Sleep -Milliseconds 400; $chi = @(Chi-Blocca $inizio.AddSeconds(-1) $hd.PNP) }
    Scrivi "lo tiene aperto: $($chi -join ', ')"
    if ($chi.Count -eq 0) { return 'Windows non dice chi lo sta usando' }
    if ($chi -contains 'Docker') { return 'lo usa ancora Docker: premi "Spegni Docker Desktop" nella pagina del launcher e riprova' }
    $altri = @($chi | Where-Object { $_ -ne 'Windows' })
    if ($altri.Count) { return "lo sta usando $($altri -join ', '): chiudi e riprova" }

    # solo Windows: annoto la causa (al massimo una decina di secondi), poi chiudo il volume e lo faccio espellere
    try {
        [StaccaHD]::Aperti("$($hd.Lettera):\", 8) | ForEach-Object { Scrivi "  $_" }
        Scrivi "  filtri: $((& fltmc.exe instances -v "$($hd.Lettera):" 2>&1 | ForEach-Object { ("$_" -split '\s+')[0] } | Where-Object { $_ -and $_ -notmatch '^-+$' }) -join ', ')"
        Scrivi "  copie shadow: $(@(Get-CimInstance Win32_ShadowCopy -ErrorAction SilentlyContinue).Count), file aperti dalla rete: $(@(Get-SmbOpenFile -ErrorAction SilentlyContinue | Where-Object { $_.Path -like "$($hd.Lettera):*" }).Count)"
    } catch { Scrivi "  causa non trovata: $($_.Exception.Message)" }
    $note = New-Object 'System.Collections.Generic.List[string]'
    $e = [StaccaHD]::Stacca("\\.\$($hd.Lettera):", $hd.PNP, $note)
    $note | ForEach-Object { Scrivi "  $_" }
    return $e
}

$amministratore = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)

if ($Id) {   # seconda parte, già con il permesso di Windows: risponde solo nel registro
    try { $e = Stacca-HD (Trova-HD $Disco) } catch { $e = $_.Exception.Message }
    if ($e) { Scrivi "ESITO $Id NO $e"; exit 1 }
    Scrivi "ESITO $Id SI"; exit 0
}

try {
    $hd = Trova-HD $Disco
    Write-Host "HD della galleria: $($hd.Lettera): ($($hd.Nome), $($hd.GB) GB)"
    if (Docker-Acceso) { throw 'Docker è ancora acceso: premi "Spegni Docker Desktop" nella pagina del launcher, aspetta un minuto e riprova' }
    Write-Host 'Docker è spento.'
    if ($Prova) { Add-Type -TypeDefinition $codice; Write-Host "Prova finita: non ho toccato il disco."; exit 0 }
    $Id = [guid]::NewGuid().ToString('N').Substring(0, 8)
    Scrivi "--- stacco di $($hd.Lettera): ($($hd.Nome))"
    if ($amministratore) { & $PSCommandPath -Disco $hd.Lettera -Id $Id }
    else {
        Write-Host 'Windows chiede il permesso: rispondi Sì. Poi aspetta, può volerci mezzo minuto.'
        try { Start-Process powershell.exe -Verb RunAs -Wait -WindowStyle Hidden -ArgumentList "-NoProfile -ExecutionPolicy Bypass -File `"$PSCommandPath`" -Disco $($hd.Lettera) -Id $Id" }
        catch { throw 'permesso non concesso, non è cambiato nulla' }
    }
    $riga = Get-Content -LiteralPath $registro -Encoding UTF8 | Where-Object { $_ -match "ESITO $Id " } | Select-Object -Last 1
    if (-not $riga) { throw 'non ho avuto risposta' }
    if ($riga -notmatch "ESITO $Id SI") { throw ($riga -replace "^.*ESITO $Id NO ", '') }
    Write-Host "`nFATTO: ora puoi staccare il cavo dell'HD." -ForegroundColor Green
    Write-Host "Prima di ricollegarlo aspetta due minuti, così il launcher se ne accorge."
} catch {
    Write-Host "`nNON STACCARE ANCORA IL CAVO: $($_.Exception.Message)." -ForegroundColor Yellow
    if ($Id) { Write-Host "Se non si riesce: salva i lavori aperti, spegni del tutto il PC con  shutdown /s /t 0  e stacca il cavo a PC spento." }
    exit 1
}

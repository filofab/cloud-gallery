# Stacca l'HD della galleria quando "Stacca in sicurezza" risponde che è ancora in uso, ma nessun programma lo usa:
# a volte Windows stesso conserva un riferimento al disco.
# Scrive sull'HD ciò che è ancora in memoria, chiude il volume come fa chkdsk e chiede a Windows di espellerlo.
# Se Windows rifiuta ancora, mette il disco fuori linea fino al prossimo collegamento: nessuno può più scriverci,
# quindi il cavo si può staccare. Non cancella e non cambia nessun file.
# Se un programma sta usando l'HD si ferma e dice quale.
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
using System.Runtime.InteropServices; using System.Text; using System.Threading; using Microsoft.Win32.SafeHandles;

public static class StaccaHD {
  [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
  static extern SafeFileHandle CreateFileW(string nome, uint accesso, uint condivisione, IntPtr sic, uint modo, uint opzioni, IntPtr modello);
  [DllImport("kernel32.dll", SetLastError = true)] static extern bool FlushFileBuffers(SafeFileHandle h);
  [DllImport("kernel32.dll", SetLastError = true)]
  static extern bool DeviceIoControl(SafeFileHandle h, uint codice, IntPtr ing, int lIng, IntPtr usc, int lUsc, out int resi, IntPtr sovr);
  [DllImport("cfgmgr32.dll", CharSet = CharSet.Unicode)] static extern int CM_Locate_DevNodeW(out uint dev, string id, uint opz);
  [DllImport("cfgmgr32.dll")] static extern int CM_Get_Parent(out uint padre, uint dev, uint opz);
  [DllImport("cfgmgr32.dll", CharSet = CharSet.Unicode)] static extern int CM_Request_Device_EjectW(uint dev, out uint veto, [In, Out] char[] nome, int lung, uint opz);

  static string Errore() { return new Win32Exception(Marshal.GetLastWin32Error()).Message; }
  static SafeFileHandle Apri(string nome) { return CreateFileW(nome, 0xC0000000, 3, IntPtr.Zero, 3, 0, IntPtr.Zero); }
  static bool Ordina(SafeFileHandle h, uint codice) { int n; return DeviceIoControl(h, codice, IntPtr.Zero, 0, IntPtr.Zero, 0, out n, IntPtr.Zero); }
  static IntPtr Zeri(int n) { IntPtr b = Marshal.AllocHGlobal(n); for (int i = 0; i < n; i++) Marshal.WriteByte(b, i, 0); return b; }

  // Come "Rimozione sicura dell'hardware". Vuoto se riesce, altrimenti il motivo del rifiuto.
  public static string Espelli(string pnp) {
    uint disco, usb, veto;
    int r = CM_Locate_DevNodeW(out disco, pnp, 0); if (r != 0) return "disco non trovato (codice " + r + ")";
    r = CM_Get_Parent(out usb, disco, 0); if (r != 0) return "dispositivo USB non trovato (codice " + r + ")";
    var nome = new char[512];   // tutto a zero: Windows non sempre chiude il testo
    r = CM_Request_Device_EjectW(usb, out veto, nome, nome.Length, 0);
    return r == 0 && veto == 0 ? "" : "Windows rifiuta (codice " + r + ", veto " + veto + ", " + new string(nome).Split('\0')[0] + ")";
  }

  // Scrive i dati rimasti in memoria e chiude il volume. Se non è libero lo chiude solo quando "comunque" è vero, come fa chkdsk.
  static string Chiudi(SafeFileHandle h, bool comunque, List<string> note) {
    if (h.IsInvalid) return "non posso aprire il volume: " + Errore();
    if (!FlushFileBuffers(h)) return "non riesco a scrivere i dati rimasti in memoria: " + Errore();
    bool libero = false;
    for (int i = 0; i < 8 && !libero; i++) { libero = Ordina(h, 0x00090018); if (!libero) Thread.Sleep(250); }
    if (!libero && !comunque) return "ci sono ancora file aperti e Windows non dice chi li usa";
    if (!Ordina(h, 0x00090020)) return "Windows non chiude il volume: " + Errore();
    note.Add(libero ? "volume libero e chiuso" : "volume chiuso anche se Windows lo teneva aperto"); return "";
  }

  // Il disco che contiene il volume, chiesto al volume stesso: -1 se non è uno solo.
  static int DiscoDi(SafeFileHandle h) {
    IntPtr b = Zeri(256); int n;
    try { return DeviceIoControl(h, 0x00560000, IntPtr.Zero, 0, b, 256, out n, IntPtr.Zero) && Marshal.ReadInt32(b) == 1 ? Marshal.ReadInt32(b, 8) : -1; }
    finally { Marshal.FreeHGlobal(b); }
  }

  // Fuori linea: Windows non può più leggere né scrivere il disco. Non è permanente: ricollegandolo torna normale.
  static string FuoriLinea(int disco, bool fuori) {
    using (var h = Apri(@"\\.\PhysicalDrive" + disco)) {
      if (h.IsInvalid) return "non posso aprire il disco: " + Errore();
      IntPtr b = Zeri(40); int n;
      try {
        Marshal.WriteInt32(b, 0, 40); Marshal.WriteInt64(b, 8, fuori ? 1 : 0); Marshal.WriteInt64(b, 16, 1);   // byte 4 = 0: non permanente
        return DeviceIoControl(h, 0x0007C0F4, b, 40, IntPtr.Zero, 0, out n, IntPtr.Zero) ? "" : "Windows non mette il disco fuori linea: " + Errore();
      } finally { Marshal.FreeHGlobal(b); }
    }
  }
  static bool EFuoriLinea(int disco) {
    using (var h = CreateFileW(@"\\.\PhysicalDrive" + disco, 0, 3, IntPtr.Zero, 3, 0, IntPtr.Zero)) {
      if (h.IsInvalid) return false; IntPtr b = Zeri(16); int n;
      try { return DeviceIoControl(h, 0x000700F0, IntPtr.Zero, 0, b, 16, out n, IntPtr.Zero) && (Marshal.ReadInt64(b, 8) & 1) == 1; } finally { Marshal.FreeHGlobal(b); }
    }
  }
  // Ferma il motore (comando standard dei dischi), così togliendo il cavo le testine sono già a posto.
  static string FermaMotore(int disco) {
    using (var h = Apri(@"\\.\PhysicalDrive" + disco)) {
      if (h.IsInvalid) return "motore non fermato: " + Errore(); IntPtr b = Zeri(56); int n;
      try {
        Marshal.WriteInt16(b, 0, 56); Marshal.WriteByte(b, 6, 6); Marshal.WriteByte(b, 8, 2); Marshal.WriteInt32(b, 16, 20); Marshal.WriteByte(b, 36, 0x1B);
        if (!DeviceIoControl(h, 0x0004D004, b, 56, b, 56, out n, IntPtr.Zero)) return "motore non fermato: " + Errore();
        return Marshal.ReadByte(b, 2) == 0 ? "motore fermo" : "il disco non accetta lo spegnimento del motore";
      } finally { Marshal.FreeHGlobal(b); }
    }
  }

  // "ESPULSO", "FUORI LINEA" (si può staccare in tutti e due i casi) oppure il motivo per cui non si può.
  public static string Stacca(string lettera, string pnp, int disco, bool comunque, List<string> note) {
    string volume = @"\\.\" + lettera + ":", e, r = null; Thread t; bool finito;
    using (var h = Apri(volume)) { e = Chiudi(h, comunque, note); } if (e != "") return e;
    e = Espelli(pnp); if (e == "") return "ESPULSO"; note.Add("dopo la chiusura: " + e);

    using (var h = Apri(volume)) {
      e = Chiudi(h, comunque, note); if (e != "") return e;
      if (DiscoDi(h) != disco) return "il disco non corrisponde: non lo tocco";
      t = new Thread(() => { r = FuoriLinea(disco, true); }); t.IsBackground = true; t.Start(); finito = t.Join(10000);   // il volume resta nostro finché il disco non è fuori linea
    }
    if (!finito && !t.Join(10000)) return "Windows non risponde alla richiesta di mettere il disco fuori linea";
    bool fuori = false;
    for (int i = 0; r == "" && i < 24 && !fuori; i++) { fuori = EFuoriLinea(disco) && !Directory.Exists(lettera + @":\"); if (!fuori) Thread.Sleep(250); }
    if (!fuori) { FuoriLinea(disco, false); return r == "" ? "il disco non risulta fuori linea" : r; }
    note.Add("disco fuori linea");
    for (int giro = 1; giro <= 3; giro++) { e = Espelli(pnp); if (e == "") return "ESPULSO"; note.Add("fuori linea, giro " + giro + ": " + e); Thread.Sleep(700); }
    note.Add(FermaMotore(disco)); return EFuoriLinea(disco) ? "FUORI LINEA" : "il disco non risulta più fuori linea";
  }

  // ---------- solo per capire la causa: chi conserva un riferimento all'HD senza avere file aperti ----------
  [DllImport("kernel32.dll")] static extern IntPtr GetCurrentProcess();
  [DllImport("kernel32.dll")] static extern IntPtr OpenProcess(uint a, bool i, int p);
  [DllImport("kernel32.dll")] static extern bool CloseHandle(IntPtr h);
  [DllImport("kernel32.dll")] static extern bool GetProcessTimes(IntPtr h, out long c, out long f, out long k, out long u);
  [DllImport("kernel32.dll")] static extern bool DuplicateHandle(IntPtr sp, IntPtr sh, IntPtr dp, out IntPtr dh, uint a, bool i, uint o);
  [DllImport("kernel32.dll", CharSet = CharSet.Unicode)] static extern int QueryDosDeviceW(string n, StringBuilder b, int l);
  [DllImport("ntdll.dll")] static extern int NtQuerySystemInformation(int c, IntPtr b, int l, out int r);
  [DllImport("ntdll.dll")] static extern int NtQueryInformationProcess(IntPtr p, int c, IntPtr b, int l, out int r);
  [DllImport("psapi.dll", CharSet = CharSet.Unicode, SetLastError = true)] static extern uint GetMappedFileNameW(IntPtr p, IntPtr a, StringBuilder n, uint s);
  [StructLayout(LayoutKind.Sequential)] struct MBI { public IntPtr Base; public IntPtr BaseBlocco; public uint Prot0; public uint x; public IntPtr Lung; public uint Stato; public uint Prot; public uint Tipo; public uint y; }
  [DllImport("kernel32.dll")] static extern IntPtr VirtualQueryEx(IntPtr p, IntPtr a, out MBI m, IntPtr l);
  [StructLayout(LayoutKind.Sequential)] struct RIF { public IntPtr Ogg; public IntPtr Pid; public IntPtr Val; public uint Acc; public ushort Bt; public ushort Tipo; public uint Attr; public uint Ris; }
  [StructLayout(LayoutKind.Sequential, Pack = 4)] struct TP { public uint N; public long Luid; public uint Attr; }
  [DllImport("advapi32.dll")] static extern bool OpenProcessToken(IntPtr p, uint a, out IntPtr t);
  [DllImport("advapi32.dll", CharSet = CharSet.Unicode)] static extern bool LookupPrivilegeValueW(string s, string n, out long luid);
  [DllImport("advapi32.dll")] static extern bool AdjustTokenPrivileges(IntPtr t, bool tutti, ref TP tp, int l, IntPtr a, IntPtr b);

  static string Nome(long pid) { try { return Process.GetProcessById((int)pid).ProcessName + " (" + pid + ")"; } catch { return "PID " + pid; } }
  static string Programma(IntPtr h) {
    IntPtr b = Marshal.AllocHGlobal(4096); int r;
    try { if (NtQueryInformationProcess(h, 27, b, 4096, out r) != 0) return ""; int l = Marshal.ReadInt16(b); return l == 0 ? "" : Marshal.PtrToStringUni(Marshal.ReadIntPtr(b, IntPtr.Size), l / 2); }
    finally { Marshal.FreeHGlobal(b); }
  }
  static void Cerca(string lettera, List<string> o) {
    IntPtr tk; long luid;
    if (OpenProcessToken(GetCurrentProcess(), 0x28, out tk)) { if (LookupPrivilegeValueW(null, "SeDebugPrivilege", out luid)) { var tp = new TP { N = 1, Luid = luid, Attr = 2 }; AdjustTokenPrivileges(tk, false, ref tp, 0, IntPtr.Zero, IntPtr.Zero); } CloseHandle(tk); }
    var sb = new StringBuilder(512); if (QueryDosDeviceW(lettera + ":", sb, 512) == 0) { o.Add("disco " + lettera + ": non trovato"); return; } string disp = sb.ToString() + @"\"; int io = Process.GetCurrentProcess().Id, r, s; o.Add("dispositivo " + sb);
    // 1. programmi chiusi, partiti dall'HD, di cui qualcuno conserva ancora un riferimento
    IntPtr mio = OpenProcess(0x1000, false, io); int len = 1 << 24; IntPtr buf = Marshal.AllocHGlobal(len);
    while ((s = NtQuerySystemInformation(64, buf, len, out r)) == unchecked((int)0xC0000004)) { Marshal.FreeHGlobal(buf); len = Math.Max(len * 2, r + 65536); buf = Marshal.AllocHGlobal(len); }
    if (s == 0) {
      long n = Marshal.ReadIntPtr(buf).ToInt64(); int sz = Marshal.SizeOf(typeof(RIF)); ushort tipo = 0; var tutti = new List<RIF>();
      for (long i = 0; i < n; i++) { var x = (RIF)Marshal.PtrToStructure(new IntPtr(buf.ToInt64() + 2 * IntPtr.Size + i * sz), typeof(RIF)); if (x.Pid.ToInt64() == io && x.Val == mio) tipo = x.Tipo; tutti.Add(x); }
      var aperti = new Dictionary<long, IntPtr>(); var chiusi = new Dictionary<string, int>(); var negati = new List<string>(); int guardati = 0;
      foreach (var x in tutti) {
        long pid = x.Pid.ToInt64(); if (x.Tipo != tipo || pid == io) continue; IntPtr ph, d;
        if (!aperti.TryGetValue(pid, out ph)) { ph = OpenProcess(0x40, false, (int)pid); aperti[pid] = ph; if (ph == IntPtr.Zero) negati.Add(Nome(pid)); }
        if (ph == IntPtr.Zero || !DuplicateHandle(ph, x.Val, GetCurrentProcess(), out d, 0x1000, false, 0)) continue;
        try {
          long c, f, k, u; guardati++; if (!GetProcessTimes(d, out c, out f, out k, out u)) continue; string nm = Programma(d);
          if (nm.StartsWith(disp, StringComparison.OrdinalIgnoreCase) || nm.IndexOf("Avvia Galleria", StringComparison.OrdinalIgnoreCase) >= 0) o.Add("TROVATO: " + nm + (f != 0 ? ", chiuso alle " + DateTime.FromFileTime(f).ToString("HH:mm:ss") : ", ancora acceso") + ", tenuto da " + Nome(pid));
          else if (f != 0) { int q; chiusi.TryGetValue(Nome(pid), out q); chiusi[Nome(pid)] = q + 1; }
        } finally { CloseHandle(d); }
      }
      foreach (var ph in aperti.Values) if (ph != IntPtr.Zero) CloseHandle(ph);
      var riga = new List<string>(); foreach (var kv in chiusi) riga.Add(kv.Key + " " + kv.Value);
      o.Add("riferimenti a processi: " + guardati + "; processi chiusi conservati da: " + string.Join(", ", riga.ToArray())); o.Add("non leggibili: " + string.Join(", ", negati.ToArray()));
    }
    Marshal.FreeHGlobal(buf); CloseHandle(mio);
    // 2. file dell'HD caricati in memoria da un programma
    int visti = 0;
    foreach (var p in Process.GetProcesses()) {
      IntPtr ph = OpenProcess(0x410, false, p.Id); if (ph == IntPtr.Zero) continue; visti++; long a = 0; MBI m; var gia = new HashSet<string>();
      while (VirtualQueryEx(ph, new IntPtr(a), out m, new IntPtr(Marshal.SizeOf(typeof(MBI)))) != IntPtr.Zero) {
        if (m.Stato == 0x1000 && (m.Tipo == 0x40000 || m.Tipo == 0x1000000) && m.Base == m.BaseBlocco) {
          var nb = new StringBuilder(1024); string q = null;
          if (GetMappedFileNameW(ph, m.Base, nb, 1024) > 0) { if (nb.ToString().StartsWith(disp, StringComparison.OrdinalIgnoreCase)) q = nb.ToString(); }
          else { int err = Marshal.GetLastWin32Error(); if (err != 1006 && err != 998 && err != 5) q = "file senza nome, errore " + err; }
          if (q != null && gia.Add(q)) o.Add("IN MEMORIA: " + q + ", in " + Nome(p.Id));
        }
        long dopo = m.Base.ToInt64() + m.Lung.ToInt64(); if (dopo <= a) break; a = dopo;
      }
      CloseHandle(ph);
    }
    o.Add("memoria guardata in " + visti + " programmi");
  }
  public static string[] Causa(string lettera) {
    var o = new List<string>(); var t = new Thread(() => { try { Cerca(lettera, o); } catch (Exception e) { o.Add("ricerca interrotta: " + e.Message); } }); t.IsBackground = true; t.Start();
    if (!t.Join(20000)) return new[] { "ricerca della causa troppo lenta: saltata" }; return o.ToArray();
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
    [pscustomobject]@{ Lettera = $l; Nome = $d.FriendlyName; GB = [math]::Round($d.Size / 1GB); PNP = $w.PNPDeviceID; Numero = [int]$d.Number }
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

# La parte che chiede il permesso di Windows. Risponde "ESPULSO" o "FUORI LINEA" se il cavo si può staccare, altrimenti il motivo.
function Stacca-HD($hd) {
    Add-Type -TypeDefinition $codice
    $inizio = Get-Date
    $e = [StaccaHD]::Espelli($hd.PNP)
    if (-not $e) { return 'ESPULSO' }
    Scrivi "tentativo normale: $e"
    $chi = @()
    for ($i = 0; $i -lt 6 -and $chi.Count -eq 0; $i++) { Start-Sleep -Milliseconds 400; $chi = @(Chi-Blocca $inizio.AddSeconds(-1) $hd.PNP) }
    Scrivi "lo tiene aperto: $(if ($chi.Count) { $chi -join ', ' } else { 'nessun programma, secondo Windows' })"
    if ($chi -contains 'Docker') { return 'lo usa ancora Docker: premi "Spegni Docker Desktop" nella pagina del launcher e riprova' }
    $altri = @($chi | Where-Object { $_ -ne 'Windows' })
    if ($altri.Count) { return "lo sta usando $($altri -join ', '): chiudi e riprova" }

    # nessun programma: annoto la causa (pochi secondi), poi chiudo il volume e lo faccio espellere
    try {
        [StaccaHD]::Causa($hd.Lettera) | ForEach-Object { Scrivi "  $_" }
        Get-CimInstance Win32_ShadowCopy -ErrorAction SilentlyContinue | ForEach-Object { Scrivi "  copia shadow di $($_.VolumeName) del $($_.InstallDate)" }
    } catch { Scrivi "  causa non trovata: $($_.Exception.Message)" }
    $note = New-Object 'System.Collections.Generic.List[string]'
    # se Windows non dice chi lo usa, il volume si chiude solo se è davvero libero
    $e = [StaccaHD]::Stacca($hd.Lettera, $hd.PNP, $hd.Numero, ($chi.Count -gt 0), $note)
    $note | ForEach-Object { Scrivi "  $_" }
    return $e
}

$amministratore = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)

if ($Id) {   # seconda parte, già con il permesso di Windows: risponde solo nel registro
    try { $e = Stacca-HD (Trova-HD $Disco) } catch { $e = $_.Exception.Message }
    if ($e -notin 'ESPULSO', 'FUORI LINEA') { Scrivi "ESITO $Id NO $e"; exit 1 }
    Scrivi "ESITO $Id SI $e"; exit 0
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

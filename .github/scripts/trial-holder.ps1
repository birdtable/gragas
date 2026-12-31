# A trial, on its own branch, never merged: who holds the journeys' built gragas.exe. It asks Windows' own
# Restart Manager. -Probe asks it about a file this process holds itself, so an empty answer later is an answer.
param([switch]$Probe, [string]$Seen)

Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Text;
public static class Holders {
  [StructLayout(LayoutKind.Sequential)] public struct Unique { public int Pid; public System.Runtime.InteropServices.ComTypes.FILETIME Start; }
  [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)] public struct Info {
    public Unique Process;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 256)] public string App;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 64)] public string Service;
    public int Type; public uint Status; public uint Session;
    [MarshalAs(UnmanagedType.Bool)] public bool Restartable;
  }
  [DllImport("rstrtmgr.dll", CharSet = CharSet.Unicode)] static extern int RmStartSession(out uint h, int flags, StringBuilder key);
  [DllImport("rstrtmgr.dll", CharSet = CharSet.Unicode)] static extern int RmRegisterResources(uint h, uint files, string[] names, uint apps, Unique[] a, uint services, string[] s);
  [DllImport("rstrtmgr.dll")] static extern int RmGetList(uint h, out uint needed, ref uint count, [In, Out] Info[] info, ref uint reasons);
  [DllImport("rstrtmgr.dll")] static extern int RmEndSession(uint h);
  public static Info[] Of(string file) {
    uint h; var key = new StringBuilder(64);
    int err = RmStartSession(out h, 0, key);
    if (err != 0) throw new Exception("RmStartSession " + err);
    try {
      err = RmRegisterResources(h, 1, new[] { file }, 0, null, 0, null);
      if (err != 0) throw new Exception("RmRegisterResources " + err);
      uint needed, count = 0, reasons = 0;
      Info[] info = null;
      while ((err = RmGetList(h, out needed, ref count, info, ref reasons)) == 234) { count = needed; info = new Info[count]; }
      if (err != 0) throw new Exception("RmGetList " + err);
      var got = new Info[count];
      if (count > 0) Array.Copy(info, got, (int)count);
      return got;
    } finally { RmEndSession(h); }
  }
}
'@

function Now { [DateTime]::UtcNow.ToString('HH:mm:ss.fff') }

if ($Probe) {
  $file = Join-Path $env:RUNNER_TEMP 'held-by-the-probe'
  Set-Content -Path $file -Value 'x'
  $held = [IO.File]::Open($file, 'Open', 'Read', 'None')
  try { $pids = @([Holders]::Of($file) | ForEach-Object { $_.Process.Pid }) } finally { $held.Close() }
  if ($pids -notcontains $PID) { Write-Output "watcher: the probe held a file and was not named ($pids): it cannot answer"; exit 1 }
  Write-Output "watcher: the probe, process $PID, was named for the file it held"
  exit 0
}

$globs = @(
  "$env:USERPROFILE\t\*\tmp\gragas-acceptance*\gragas.exe",
  "$env:TEMP\gragas-acceptance*\gragas.exe",
  "$env:TEMP\*\tmp\gragas-acceptance*\gragas.exe")
$last = @{}
Write-Output "watcher: $(Now) watching"
while ($true) {
  $files = @(Get-ChildItem -Path $globs -File -ErrorAction SilentlyContinue | ForEach-Object FullName | Sort-Object -Unique)
  foreach ($file in $files) {
    try {
      $said = @(foreach ($i in [Holders]::Of($file)) {
          $id = $i.Process.Pid
          $p = Get-CimInstance Win32_Process -Filter "ProcessId=$id" -ErrorAction SilentlyContinue
          if ($p) { $parent = Get-Process -Id $p.ParentProcessId -ErrorAction SilentlyContinue; "$($p.Name), process $id, of parent $($p.ParentProcessId) $($parent.ProcessName)" }
          else { "$($i.App), process $id, gone before its parent was read" }
        }) -join '; '
      if (-not $said) { $said = 'nobody' }
    } catch { $said = "not read: $($_.Exception.Message)" }
    if ($last[$file] -ne $said) {
      if (-not $last.ContainsKey($file)) { Add-Content -Path $Seen -Value $file }
      $last[$file] = $said
      Write-Output "watcher: $(Now) $file held by: $said"
    }
  }
  foreach ($file in @($last.Keys)) {
    if ($files -notcontains $file -and $last[$file] -ne 'removed') { $last[$file] = 'removed'; Write-Output "watcher: $(Now) $file removed" }
  }
  Start-Sleep -Seconds 1
}

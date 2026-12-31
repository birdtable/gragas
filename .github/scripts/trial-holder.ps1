# A trial, on its own branch, never merged: who holds a file the testkit was refused to remove. It reads a test
# run's output on its input and passes every line on. It does not touch any file until the testkit says a
# removal was refused; then it asks Windows' own Restart Manager about the path in that line, every 250 ms,
# until the file is gone or the testkit has given up. -Self checks the whole of it on a file another process holds.
param([switch]$Self)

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
function Say($text) { [Console]::Out.WriteLine("watcher: $(Now) $text") }

# A name for each holder but this process: its own, its number, and its parent's.
$names = @{}
function Named($info) {
  $id = $info.Process.Pid
  if (-not $names.ContainsKey($id)) {
    $p = Get-Process -Id $id -ErrorAction SilentlyContinue
    if ($p) { $names[$id] = "$($p.ProcessName), process $id, of parent $($p.Parent.Id) $($p.Parent.ProcessName)" }
    else { $names[$id] = "$($info.App), process $id, gone before it was read" }
  }
  $names[$id]
}

# The looks through one refusal. A look counts only when the file is still there after it.
function Watch($path) {
  Say "refused: $path"
  $clock = [Diagnostics.Stopwatch]::StartNew()
  $every = $null
  $looks = 0
  $last = 0
  while ($clock.ElapsedMilliseconds -lt 10500) {
    if (-not (Test-Path -LiteralPath $path)) { break }
    $ids = $null
    try {
      $found = @([Holders]::Of($path) | Where-Object { $_.Process.Pid -ne $PID })
      $ids = @($found | ForEach-Object { $_.Process.Pid })
      $said = @($found | ForEach-Object { Named $_ }) -join '; '
      if (-not $said) { $said = 'nobody' }
    } catch { $said = "not read: $($_.Exception.Message)" }
    if (-not (Test-Path -LiteralPath $path)) { Say "the file went during a look, which said: $said"; break }
    $looks++
    $last = $clock.ElapsedMilliseconds
    Say "look $looks at $last ms: $said"
    # A look that could not be read says nothing of who was there.
    if ($null -ne $ids) { if ($null -eq $every) { $every = $ids } else { $every = @($every | Where-Object { $ids -contains $_ }) } }
    Start-Sleep -Milliseconds 250
  }
  $there = @($every | Where-Object { $_ } | ForEach-Object { $names[$_] }) -join '; '
  if (-not $there) { $there = 'no process' }
  $weight = if ($last -lt 1000) { 'under a second, which does not settle it alone' } else { 'a second or more' }
  Say "refusal over: $looks looks to $last ms ($weight); there in every look: $there"
}

if ($Self) {
  $file = Join-Path $env:RUNNER_TEMP 'held-for-the-watcher'
  Set-Content -Path $file -Value 'x'
  $ready = "$file.ready"
  $hold = "`$h = [IO.File]::Open('$file', 'Open', 'Read', 'None'); Set-Content '$ready' 'x'; Start-Sleep -Seconds 20; `$h.Close()"
  $holder = Start-Process pwsh -PassThru -NoNewWindow -ArgumentList '-NoProfile', '-EncodedCommand', ([Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($hold)))
  while (-not (Test-Path -LiteralPath $ready) -and -not $holder.HasExited) { Start-Sleep -Milliseconds 100 }
  $line = "testkit: the removal of the run's own folder was refused, and is tried again for 10s: unlinkat ${file}: The process cannot access the file."
  $said = $line | pwsh -NoProfile -File $PSCommandPath
  $holder.WaitForExit()
  $said | ForEach-Object { Write-Output $_ }
  if (-not ($said -match "look 1 at .*process $($holder.Id),")) { Write-Output "watcher: process $($holder.Id) held the file and was not named: it cannot answer"; exit 1 }
  Write-Output "watcher: the self check named process $($holder.Id) for the file it held"
  exit 0
}

while ($null -ne ($line = [Console]::In.ReadLine())) {
  [Console]::Out.WriteLine($line)
  if ($line -match "the removal of the run's own folder was refused, and is tried again for [^:]+: unlinkat ([A-Za-z]:.+?): ") { Watch $Matches[1] }
}

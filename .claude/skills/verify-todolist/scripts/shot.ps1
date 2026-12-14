param([string]$Url,[string]$Cookie,[string]$Out,[int]$Step=-1,[int]$W=1280,[int]$H=900,[string]$Scheme='light',[string]$Path='/',[string]$Eval='',[switch]$Reload)
$ErrorActionPreference='Stop'
$prof='C:\Windows\Temp\todolist-shot-profile'
$chrome=Start-Process -PassThru -FilePath 'C:\Program Files\Google\Chrome\Application\chrome.exe' -ArgumentList @('--headless=new','--remote-debugging-port=9334',"--user-data-dir=$prof",'--no-first-run','--disable-gpu','about:blank')
try {
  $targets=$null
  for($i=0;$i -lt 40;$i++){ try { $targets=Invoke-RestMethod -Uri 'http://127.0.0.1:9334/json/list' -TimeoutSec 2; if($targets){break} } catch { Start-Sleep -Milliseconds 500 } }
  $ws=($targets | Where-Object { $_.type -eq 'page' } | Select-Object -First 1).webSocketDebuggerUrl
  $sock=New-Object System.Net.WebSockets.ClientWebSocket
  $sock.ConnectAsync([Uri]$ws,[Threading.CancellationToken]::None).Wait()
  $script:id=0
  function Send($method,$params){
    $script:id++; $my=$script:id
    $msg=@{id=$my;method=$method;params=$params} | ConvertTo-Json -Depth 8 -Compress
    $bytes=[Text.Encoding]::UTF8.GetBytes($msg)
    $sock.SendAsync([ArraySegment[byte]]$bytes,'Text',$true,[Threading.CancellationToken]::None).Wait()
    while($true){
      $buf=New-Object byte[] 1048576; $sb=New-Object Text.StringBuilder
      do { $seg=[ArraySegment[byte]]$buf; $r=$sock.ReceiveAsync($seg,[Threading.CancellationToken]::None).Result
           [void]$sb.Append([Text.Encoding]::UTF8.GetString($buf,0,$r.Count)) } while(-not $r.EndOfMessage)
      $o=$sb.ToString() | ConvertFrom-Json
      if($o.id -eq $my){ return $o }
    }
  }
  [void](Send 'Page.enable' @{})
  [void](Send 'Network.enable' @{})
  [void](Send 'Emulation.setDeviceMetricsOverride' @{width=$W;height=$H;deviceScaleFactor=1;mobile=($W -lt 600)})
  [void](Send 'Emulation.setEmulatedMedia' @{features=@(@{name='prefers-color-scheme';value=$Scheme})})
  if($Cookie){ [void](Send 'Network.setCookie' @{name='session';value=$Cookie;url=$Url;path='/'}) }
  [void](Send 'Page.navigate' @{url=$Url})
  Start-Sleep -Seconds 2
  if($Step -ge 0){
    [void](Send 'Runtime.evaluate' @{expression="localStorage.setItem('todolist.fontStep','$Step')"})
    [void](Send 'Page.navigate' @{url=($Url.TrimEnd('/')+$Path)})
    Start-Sleep -Seconds 2
  } elseif($Path -ne '/') { [void](Send 'Page.navigate' @{url=($Url.TrimEnd('/')+$Path)}); Start-Sleep -Seconds 2 }
  if($Eval){ $r=Send 'Runtime.evaluate' @{expression=$Eval;returnByValue=$true;awaitPromise=$true}; Write-Output ("eval: "+$r.result.result.value); Start-Sleep -Milliseconds 500 }
  if($Reload){ [void](Send 'Page.reload' @{}); Start-Sleep -Seconds 2; $r=Send 'Runtime.evaluate' @{expression="getComputedStyle(document.documentElement).fontSize + ' / ' + localStorage.getItem('todolist.fontStep')";returnByValue=$true}; Write-Output ("after reload: "+$r.result.result.value) }
  $shot=Send 'Page.captureScreenshot' @{format='png';captureBeyondViewport=$true}
  [IO.File]::WriteAllBytes($Out,[Convert]::FromBase64String($shot.result.data))
  Write-Output "saved $Out"
} finally {
  Get-CimInstance Win32_Process -Filter "Name='chrome.exe'" | Where-Object { $_.CommandLine -like '*todolist-shot-profile*' } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
  Start-Sleep -Milliseconds 800
  Remove-Item -Recurse -Force $prof -ErrorAction SilentlyContinue
}

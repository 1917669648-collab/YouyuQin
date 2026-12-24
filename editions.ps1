param([string]$Output,[string]$Go="go",[string]$Platform="$env:ANDROID_HOME/platforms/android-35",[string]$Tools="$env:ANDROID_HOME/build-tools/35.0.0",[switch]$WindowsOnly,[switch]$AndroidOnly)
$ErrorActionPreference='Stop'
if(!$Output){$Output="$PSScriptRoot/android/out/editions"}
New-Item -Type Directory -Force $Output|Out-Null
$Output=(Resolve-Path $Output).Path
Push-Location $PSScriptRoot
try{
foreach($edition in "Studio","Play"){
 if(!$AndroidOnly){
  $dir="$Output/YouyuQin-1.0.3-$edition"
  New-Item -Type Directory -Force $dir|Out-Null
  Push-Location windows
  try{
   & $Go build -tags $edition.ToLowerInvariant() -trimpath -buildvcs=false -ldflags "-H=windowsgui -s -w" -o "$dir/YouyuQin.exe" .
   if($LASTEXITCODE){throw 'Windows build'}
   & $Go run ./cmd/iconpack "$dir/YouyuQin.exe"
   if($LASTEXITCODE){throw 'icon'}
  }finally{Pop-Location}
 }
 if(!$WindowsOnly){
  $tmp=New-Item -Type Directory "$Output/build-$edition-$([guid]::NewGuid().ToString('N'))"
  Copy-Item android/assets,android/res,android/src,android/build.ps1,android/AndroidManifest.xml -Destination $tmp -Recurse
  if($edition -eq "Play"){
   function Set-EditionText($path,$from,$to){
    $file=Join-Path $tmp $path
    $text=[IO.File]::ReadAllText($file)
    if(!$text.Contains($from)){throw "Missing edition marker in $file"}
    [IO.File]::WriteAllText($file,$text.Replace($from,$to))
   }
   Copy-Item android/play/Studio.java "$tmp/src/cn/youyuqin/mobile/Studio.java" -Force
   Remove-Item -LiteralPath "$tmp/src/cn/youyuqin/mobile/LocalBank.java"
   Set-EditionText AndroidManifest.xml "-test-Studio" "-test-Play"
   Set-EditionText res/values/styles.xml "· Studio" "· Play"
   Set-EditionText build.ps1 "-test-Studio" "-test-Play"
   Set-EditionText src/cn/youyuqin/mobile/Edition.java "STUDIO=true" "STUDIO=false"
   Set-EditionText assets/ui/index.html '<script src="studio.js"></script>' ''
   Set-EditionText assets/ui/index.html '<link rel="stylesheet" href="studio.css">' ''
   Remove-Item -LiteralPath "$tmp/assets/ui/studio.js","$tmp/assets/ui/studio.css"
  }
  & "$tmp/build.ps1" -Platform $Platform -Tools $Tools
  Copy-Item "$tmp/out/YouyuQinM-v1.3.0-test-$edition.apk" $Output -Force
 }
}
}finally{Pop-Location}

param([string]$Platform="$env:ANDROID_HOME\platforms\android-35",[string]$Tools="$env:ANDROID_HOME\build-tools\35.0.0")
$ErrorActionPreference="Stop"
$Platform=(Resolve-Path $Platform).Path
$Tools=(Resolve-Path $Tools).Path
$jdk=Split-Path (Get-Command javac.exe).Source
function Invoke-BuildStep($exe,[string[]]$arguments){
 & $exe @arguments
 if($LASTEXITCODE){throw "$exe failed $LASTEXITCODE"}
}
Push-Location $PSScriptRoot
try{
$work=New-Item -ItemType Directory -Path ("out\build-"+[guid]::NewGuid().ToString("N"))
$dest="$PSScriptRoot\out\YouyuQinM-v1.3.0-test-Studio.apk"
$jar="$Platform\android.jar"
$java="$jdk\java.exe"
Invoke-BuildStep "$Tools\aapt2.exe" @("compile","--dir","res","-o","$work\res.zip")
Invoke-BuildStep "$Tools\aapt2.exe" @("link","-o","$work\base.apk","--manifest","AndroidManifest.xml","-I",$jar,"--java","$work\gen","$work\res.zip")
$files=(Get-ChildItem src,"$work\gen" -Filter *.java -Recurse).FullName
Invoke-BuildStep "$jdk\javac.exe" (@("-encoding","UTF-8","-source","8","-target","8","-Xlint:-options","-bootclasspath","$jar;$Tools\core-lambda-stubs.jar","-d","$work\classes")+$files)
Invoke-BuildStep "$jdk\jar.exe" @("cf","$work\src.jar","-C","$work\classes",".")
Invoke-BuildStep $java @("-cp","$Tools\lib\d8.jar","com.android.tools.r8.D8","--min-api","26","--lib",$jar,"--output","$work","$work\src.jar")
Invoke-BuildStep "$jdk\jar.exe" @("uf","$work\base.apk","-C","$work","classes.dex","-C","$PSScriptRoot","assets")
Invoke-BuildStep "$Tools\zipalign.exe" @("-f","4","$work\base.apk","$work\aligned.apk")
$keys=New-Item -ItemType Directory -Force "$env:LOCALAPPDATA\YouyuQinM-TestSigning"
$ks="$keys\mobile.p12"
if(!(Test-Path $ks)){
 $env:YYQ_TEST_KEY=[guid]::NewGuid().ToString("N")
 ConvertFrom-SecureString (ConvertTo-SecureString $env:YYQ_TEST_KEY -AsPlainText -Force)|Set-Content "$keys\local.dpapi"
 Invoke-BuildStep "$jdk\keytool.exe" @("-genkeypair","-alias","test","-keystore",$ks,"-storepass:env","YYQ_TEST_KEY","-storetype","PKCS12","-keyalg","RSA","-keysize","3072","-validity","7300","-dname","CN=YouyuQin M Test")
}else{
 $secure=ConvertTo-SecureString (Get-Content "$keys\local.dpapi" -Raw).Trim()
 $env:YYQ_TEST_KEY=([System.Net.NetworkCredential]::new("",$secure)).Password
}
Invoke-BuildStep $java @("-jar","$Tools\lib\apksigner.jar","sign","--ks",$ks,"--ks-pass","env:YYQ_TEST_KEY","--out",$dest,"$work\aligned.apk")
Invoke-BuildStep $java @("-jar","$Tools\lib\apksigner.jar","verify","--verbose",$dest)
Add-Type -AssemblyName System.IO.Compression.FileSystem
$zip=[IO.Compression.ZipFile]::OpenRead($dest)
try{
 foreach($path in "index.html","app.js","ui.css","icons.js","qizhi.webp","xiao.webp","icon.png"){
  if(!$zip.GetEntry("assets/ui/$path")){throw "Missing UI asset $path"}
 }
}finally{$zip.Dispose()}
Get-FileHash $dest|Format-List
}finally{Remove-Item Env:YYQ_TEST_KEY -ErrorAction SilentlyContinue;Pop-Location}







# Create local upload assets only. Run after building and checking final binaries.
[CmdletBinding()]
param(
 [Parameter(Mandatory)][ValidateSet('windows','android')][string]$Platform,
 [Parameter(Mandatory)][string]$File,
 [Parameter(Mandatory)][string]$Directory,
 [Parameter(Mandatory)][string]$Notes,
 [ValidateSet("Studio","Play")][string]$Edition="Studio"
)
$ErrorActionPreference='Stop'
$root=Split-Path $PSScriptRoot
$inputFile=Get-Item -LiteralPath $File
if($Platform -eq 'windows'){
 if($inputFile.Name -cne 'YouyuQin.exe'){throw 'Expected YouyuQin.exe'}
 $src=Get-Content "$root/windows/updates.go" -Raw
 $version=[regex]::Match($src,'const pcVersion = "([^"]+)"').Groups[1].Value
 $build=[int][regex]::Match($src,'const pcBuild = (\d+)').Groups[1].Value
 $asset="YouyuQin-$version-Windows-x64-$Edition.exe"
}else{
 [xml]$manifest=Get-Content "$root/android/AndroidManifest.xml" -Raw
 $version=$manifest.manifest.versionName -replace '-(Studio|Play)$',''
 $build=[int]$manifest.manifest.versionCode
 $asset="YouyuQinM-v$version-$Edition.apk"
 if($inputFile.Name -cne $asset){throw 'APK name does not match source'}
}
$channel=if($version.EndsWith('-test')){'test'}else{'stable'}
$dir=New-Item -ItemType Directory -Force -Path $Directory
$dest=Join-Path $dir.FullName $asset
$json=Join-Path $dir.FullName "yyq-$Platform-$Edition.json"
if((Test-Path $dest) -or (Test-Path $json)){throw 'Use a fresh output directory'}
Copy-Item -LiteralPath $inputFile.FullName -Destination $dest
& "$PSScriptRoot/Sign.ps1" -Platform $Platform -Channel $channel -Version $version -Build $build -File $dest -Notes $Notes -Edition $Edition
$box=Get-Content -LiteralPath $json -Raw|ConvertFrom-Json
$data=[Convert]::FromBase64String($box.data)
$rsa=[Security.Cryptography.RSA]::Create()
try{
 $n=0
 $rsa.ImportSubjectPublicKeyInfo([Convert]::FromBase64String((Get-Content "$PSScriptRoot/public.b64" -Raw)),[ref]$n)
 if(!$rsa.VerifyData($data,[Convert]::FromBase64String($box.signature),[Security.Cryptography.HashAlgorithmName]::SHA256,[Security.Cryptography.RSASignaturePadding]::Pkcs1)){throw 'Manifest signature mismatch'}
 $meta=[Text.Encoding]::UTF8.GetString($data)|ConvertFrom-Json
 if($meta.asset -cne $asset -or $meta.build -ne $build -or $meta.size -ne $inputFile.Length -or $meta.sha256 -ne (Get-FileHash -LiteralPath $dest).Hash){throw 'Release mismatch'}
 "Verified $asset (build $build)"
}finally{$rsa.Dispose()}

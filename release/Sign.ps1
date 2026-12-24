# PowerShell 7 on the release workstation. Only the public key goes in Git.
[CmdletBinding(DefaultParameterSetName='Sign')]
param(
 [Parameter(Mandatory,ParameterSetName='Init')][switch]$Init,
 [Parameter(Mandatory,ParameterSetName='Sign')][ValidateSet('windows','android')][string]$Platform,
 [Parameter(Mandatory,ParameterSetName='Sign')][ValidateSet('stable','test')][string]$Channel,
 [Parameter(Mandatory,ParameterSetName='Sign')][ValidatePattern('^[0-9]+\.[0-9]+\.[0-9]+(-test)?$')][string]$Version,
 [Parameter(Mandatory,ParameterSetName='Sign')][ValidateRange(1,2147483647)][int]$Build,
 [Parameter(Mandatory,ParameterSetName='Sign')][string]$File,
 [Parameter(Mandatory,ParameterSetName='Sign')][ValidateLength(1,120)][string]$Notes,
 [Parameter(ParameterSetName='Sign')][ValidateSet('Play','Studio')][string]$Edition='Studio')
$ErrorActionPreference='Stop'
$dir=New-Item -ItemType Directory -Force "$env:LOCALAPPDATA/YouyuQin-Release"
$keyPath="$dir/release.dpapi"
$publicPath="$PSScriptRoot/public.b64"
$rsa=[Security.Cryptography.RSA]::Create()
try{
 if($Init){
  if((Test-Path $keyPath) -or (Test-Path $publicPath)){throw 'Refusing to overwrite an existing release key'}
  $rsa.KeySize=3072
  $protected=[Security.Cryptography.ProtectedData]::Protect($rsa.ExportPkcs8PrivateKey(),$null,'CurrentUser')
  [IO.File]::WriteAllBytes($keyPath,$protected)
  [Convert]::ToBase64String($rsa.ExportSubjectPublicKeyInfo())|Set-Content $publicPath -Encoding ascii
  return
 }
 $raw=[Security.Cryptography.ProtectedData]::Unprotect([IO.File]::ReadAllBytes($keyPath),$null,'CurrentUser')
 $n=0;$rsa.ImportPkcs8PrivateKey($raw,[ref]$n)
 if([Convert]::ToBase64String($rsa.ExportSubjectPublicKeyInfo()) -cne (Get-Content $publicPath -Raw).Trim()){throw 'Wrong signing key'}
 foreach($copy in "../windows/release.b64","../android/assets/release.b64"){
  if((Get-Content "$PSScriptRoot/$copy" -Raw).Trim() -cne (Get-Content $publicPath -Raw).Trim()){throw "Mismatched client key"}
 }
 $item=Get-Item -LiteralPath $File
 $prefix=if($Platform -eq 'windows'){'pc'}else{'mobile'}
 $ext=if($Platform -eq 'windows'){'.exe'}else{'.apk'}
 $min=if($Platform -eq 'windows'){10}else{26}
 if($item.Extension -cne $ext -or $item.Name -cnotmatch '^[a-zA-Z0-9][a-zA-Z0-9._-]{0,99}$' -or $item.Length -gt 134217728 -or $item.Length -le 0){throw 'Invalid asset'}
 if(($Channel -eq 'test') -ne $Version.EndsWith('-test')){throw 'Channel and version mismatch'}
 if(!$item.Name.EndsWith("-$Edition$ext")){throw "Edition mismatch"}
 $display=if($Platform -eq "android"){"$Version-$Edition"}else{$Version}
 $manifest=[ordered]@{platform=$Platform;channel=$Channel;version=$display;build=$Build;min=$min;tag="$prefix-$Version";asset=$item.Name;size=$item.Length;sha256=(Get-FileHash -LiteralPath $item.FullName).Hash.ToLowerInvariant();notes=$Notes}
 $payload=[Text.Encoding]::UTF8.GetBytes(($manifest|ConvertTo-Json -Compress))
 $sig=$rsa.SignData($payload,[Security.Cryptography.HashAlgorithmName]::SHA256,[Security.Cryptography.RSASignaturePadding]::Pkcs1)
 $out=Join-Path $item.DirectoryName "yyq-$Platform-$Edition.json"
 @{data=[Convert]::ToBase64String($payload);signature=[Convert]::ToBase64String($sig)}|ConvertTo-Json -Compress|Set-Content $out -Encoding ascii
 "Upload $out and $($item.Name) to $($manifest.tag) ($Channel)"
}finally{$rsa.Dispose()}

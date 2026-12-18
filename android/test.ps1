$ErrorActionPreference='Stop'
Push-Location $PSScriptRoot
try{
$jdk=Split-Path (Get-Command javac.exe).Source
& "$jdk\javac.exe" -encoding UTF-8 -d out/tests src/cn/youyuqin/mobile/Plan.java src/cn/youyuqin/mobile/Notation.java src/cn/youyuqin/mobile/Arrange.java src/cn/youyuqin/mobile/Theme.java tests/Check.java tests/Chains.java tests/TouchTrace.java
if($LASTEXITCODE){throw 'test build failed'}
& "$jdk\java.exe" -cp out/tests cn.youyuqin.mobile.Check
if($LASTEXITCODE){throw 'test failed'}
if(Test-Path "tests/letters-android14.csv"){
 & "$jdk\java.exe" -cp out/tests cn.youyuqin.mobile.TouchTrace tests/letters-android14.csv out/timing.csv
 if($LASTEXITCODE){throw 'touch trace failed'}
}
}finally{Pop-Location}







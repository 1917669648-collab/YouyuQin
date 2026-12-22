$ErrorActionPreference='Stop'
Push-Location $PSScriptRoot
try{
$jdk=Split-Path (Get-Command javac.exe).Source
& "$jdk\javac.exe" -encoding UTF-8 -d out/tests src/cn/youyuqin/mobile/ReleasePolicy.java tests/ReleaseTest.java src/cn/youyuqin/mobile/Groups.java tests/GroupsTest.java src/cn/youyuqin/mobile/Archive.java tests/SeekArchiveTest.java src/cn/youyuqin/mobile/Playlist.java tests/PlaylistTest.java src/cn/youyuqin/mobile/Plan.java src/cn/youyuqin/mobile/Notation.java src/cn/youyuqin/mobile/Arrange.java src/cn/youyuqin/mobile/Theme.java tests/Check.java tests/Chains.java tests/TouchTrace.java
if($LASTEXITCODE){throw 'test build failed'}
& "$jdk\java.exe" -cp out/tests cn.youyuqin.mobile.Check
if($LASTEXITCODE){throw 'test failed'}
& "$jdk\java.exe" -cp out/tests cn.youyuqin.mobile.PlaylistTest
if($LASTEXITCODE){throw 'playlist tests failed'}
& "$jdk\java.exe" -cp out/tests cn.youyuqin.mobile.SeekArchiveTest
if($LASTEXITCODE){throw 'seek and backup tests failed'}
& "$jdk\java.exe" -cp out/tests cn.youyuqin.mobile.ReleaseTest
if($LASTEXITCODE){throw "release checks failed"}
& "$jdk\java.exe" -cp out/tests cn.youyuqin.mobile.GroupsTest
if($LASTEXITCODE){throw "group tests failed"}
if(Test-Path "tests/letters-android14.csv"){
 & "$jdk\java.exe" -cp out/tests cn.youyuqin.mobile.TouchTrace tests/letters-android14.csv out/timing.csv
 if($LASTEXITCODE){throw 'touch trace failed'}
}
}finally{Pop-Location}







@echo off
rem Build release exes: frontend + cross-compile Windows x64 / x86 into release\.
rem Usage: dist.cmd [version]  (default 0.1.0)
rem Requires go 1.20.x (Win7 target MUST be 1.20) and node/npm on PATH.
setlocal
set VERSION=%1
if "%VERSION%"=="" set VERSION=0.1.0

cd /d "%~dp0web"
call npm run build || exit /b 1
rem vite empties dist\ - recreate the git keep-marker (tracked in git for fresh clones)
if not exist dist\.gitkeep type nul > dist\.gitkeep
cd /d "%~dp0"

if not exist release mkdir release
if not exist release\config mkdir release\config
copy /y config\drc-rules.company.json release\config\drc-rules.company.json >nul
set GOOS=windows
set CGO_ENABLED=0
set LDFLAGS=-s -w -X main.version=%VERSION%

echo.
echo ==== build x64 (amd64) ====
set GOARCH=amd64
go build -trimpath -ldflags "%LDFLAGS%" -o "release\PCB-Exploder-%VERSION%-win7-x64.exe" . || exit /b 1

echo.
echo ==== build x86 (386) ====
set GOARCH=386
go build -trimpath -ldflags "%LDFLAGS%" -o "release\PCB-Exploder-%VERSION%-win7-x86.exe" . || exit /b 1

echo.
echo ==== artifacts ====
dir /b release\PCB-Exploder-%VERSION%-win7-*.exe
echo.
echo Done. Both exes embed the frontend; copy to target machine (Win7 needs Chrome/Edge 109).
endlocal

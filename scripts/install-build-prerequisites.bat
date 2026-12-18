@echo off
setlocal EnableExtensions

if /i "%~1"=="--dry-run" goto :dryrun

echo This will install or update these source-build tools:
echo   Go 1.26 or newer (winget: GoLang.Go)
echo   Node.js 22 or newer (winget: OpenJS.NodeJS.LTS)
echo   pnpm 10 (npm global install)
echo   Wails CLI 2.17.1 (go install)
echo.
echo winget may request administrator approval. No restart is performed.
echo.
choice /C YN /M "Continue"
if errorlevel 2 exit /b 0

where.exe winget >nul 2>nul
if errorlevel 1 (
    echo [ERROR] winget is not installed. Install App Installer from Microsoft Store, then run this file again.
    exit /b 1
)

call winget install --id GoLang.Go --exact --source winget --accept-package-agreements --accept-source-agreements
if errorlevel 1 call winget upgrade --id GoLang.Go --exact --source winget --accept-package-agreements --accept-source-agreements
call winget upgrade --id GoLang.Go --exact --source winget --accept-package-agreements --accept-source-agreements

call winget install --id OpenJS.NodeJS.LTS --exact --source winget --accept-package-agreements --accept-source-agreements
if errorlevel 1 call winget upgrade --id OpenJS.NodeJS.LTS --exact --source winget --accept-package-agreements --accept-source-agreements
call winget upgrade --id OpenJS.NodeJS.LTS --exact --source winget --accept-package-agreements --accept-source-agreements

rem Refresh common install paths for this cmd session.
set "PATH=%ProgramFiles%\Go\bin;%ProgramFiles%\nodejs;%LOCALAPPDATA%\Programs\nodejs;%APPDATA%\npm;%USERPROFILE%\go\bin;%PATH%"

where.exe node >nul 2>nul
if errorlevel 1 (
    echo [ERROR] Node.js was not found after installation. Close this window, reopen it, and run the batch again.
    exit /b 1
)
call npm install --global pnpm@10
if errorlevel 1 goto :failed

where.exe go >nul 2>nul
if errorlevel 1 (
    echo [ERROR] Go was not found after installation. Close this window, reopen it, and run the batch again.
    exit /b 1
)
call go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
if errorlevel 1 goto :failed

for /f "delims=" %%P in ('go env GOPATH') do set "GOPATH=%%P"
set "PATH=%GOPATH%\bin;%PATH%"
echo.
echo Checking requirements:
call "%~dp0check-build-prerequisites.bat"
exit /b %ERRORLEVEL%

:dryrun
echo DRY RUN - no tools will be installed.
echo 1. winget install/upgrade GoLang.Go
echo 2. winget install/upgrade OpenJS.NodeJS.LTS
echo 3. npm install --global pnpm@10
echo 4. go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
exit /b 0

:failed
echo.
echo [ERROR] An installation command failed. Review the message above and rerun this batch after resolving it.
exit /b 1

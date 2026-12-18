@echo off
setlocal EnableExtensions EnableDelayedExpansion

rem Check only the source-build tools documented in README.md.
set "MISSING=0"

where.exe go >nul 2>nul
if errorlevel 1 (
    echo [MISSING] Go 1.26 or newer
    set "MISSING=1"
) else (
    set "GO_RAW="
    for /f "tokens=3" %%V in ('go version 2^>nul') do set "GO_RAW=%%V"
    set "GO_RAW=!GO_RAW:go=!"
    for /f "tokens=1,2 delims=." %%A in ("!GO_RAW!") do (
        set "GO_MAJOR=%%A"
        set "GO_MINOR=%%B"
    )
    if not defined GO_MAJOR (
        echo [MISSING] Go 1.26 or newer ^(could not read version^)
        set "MISSING=1"
    ) else if !GO_MAJOR! LSS 1 (
        echo [MISSING] Go 1.26 or newer ^(installed: !GO_RAW!^)
        set "MISSING=1"
    ) else if !GO_MAJOR! EQU 1 if !GO_MINOR! LSS 26 (
        echo [MISSING] Go 1.26 or newer ^(installed: !GO_RAW!^)
        set "MISSING=1"
    )
)

where.exe node >nul 2>nul
if errorlevel 1 (
    echo [MISSING] Node.js 22 or newer
    set "MISSING=1"
) else (
    set "NODE_RAW="
    for /f "tokens=1 delims=v" %%V in ('node --version 2^>nul') do set "NODE_RAW=%%V"
    for /f "tokens=1 delims=." %%V in ("!NODE_RAW!") do set "NODE_MAJOR=%%V"
    if not defined NODE_MAJOR (
        echo [MISSING] Node.js 22 or newer ^(could not read version^)
        set "MISSING=1"
    ) else if !NODE_MAJOR! LSS 22 (
        echo [MISSING] Node.js 22 or newer ^(installed: v!NODE_RAW!^)
        set "MISSING=1"
    )
)

where.exe pnpm >nul 2>nul
if errorlevel 1 (
    echo [MISSING] pnpm 10 or newer
    set "MISSING=1"
) else (
    set "PNPM_RAW="
    for /f "tokens=1" %%V in ('pnpm --version 2^>nul') do set "PNPM_RAW=%%V"
    for /f "tokens=1 delims=." %%V in ("!PNPM_RAW!") do set "PNPM_MAJOR=%%V"
    if not defined PNPM_MAJOR (
        echo [MISSING] pnpm 10 or newer ^(could not read version^)
        set "MISSING=1"
    ) else if !PNPM_MAJOR! LSS 10 (
        echo [MISSING] pnpm 10 or newer ^(installed: !PNPM_RAW!^)
        set "MISSING=1"
    )
)

where.exe wails >nul 2>nul
if errorlevel 1 (
    echo [MISSING] Wails CLI 2.17.1
    set "MISSING=1"
) else (
    wails version 2>nul | findstr /C:"2.17.1" >nul
    if errorlevel 1 (
        echo [MISSING] Wails CLI 2.17.1
        set "MISSING=1"
    )
)

if "!MISSING!"=="0" echo [OK] No required build tools are missing.
exit /b !MISSING!

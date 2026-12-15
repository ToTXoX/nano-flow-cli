@echo off
setlocal
chcp 65001 >nul
set "FLOW_EXE=%~dp0flow.exe"
if exist "%~dp0.nano-flow" set "FLOW_EXE=%~dp0bin\flow.exe"
cd /d "%USERPROFILE%" || exit /b 1
echo 卸载当前用户的 Nano Flow 并保留图片？
choice
if not "%errorlevel%"=="1" exit /b 0
rem Close this batch file before uninstall removes the installed launcher.
(goto) 2>nul & (
  "%FLOW_EXE%" uninstall
  if errorlevel 1 (
    pause
    exit /b 1
  )
  pause
  exit /b 0
)

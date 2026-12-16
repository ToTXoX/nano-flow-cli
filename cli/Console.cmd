@echo off
setlocal
set "FLOW_EXE=%~dp0flow.exe"
if exist "%~dp0.nano-flow" set "FLOW_EXE=%~dp0bin\flow.exe"
"%FLOW_EXE%" web
if errorlevel 1 pause

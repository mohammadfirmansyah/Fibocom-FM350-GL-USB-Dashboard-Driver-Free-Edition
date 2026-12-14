@echo off
rem Builds "Dashboard Fibocom FM350 GL.exe" into dist\ (see tools\build.ps1).
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0tools\build.ps1" %*
exit /b %ERRORLEVEL%

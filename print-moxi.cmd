@echo off
setlocal
cd /d "%~dp0"
if "%~1"=="" (
  set "MOXI_IMAGE=test-pattern.png"
) else (
  set "MOXI_IMAGE=%~f1"
)
moxy.exe print "%MOXI_IMAGE%" --address 00:00:00:06:19:00 --service 49535343-fe7d-4ae5-8fa9-9fafd205e455 --write-char 49535343-8841-43f4-a8d4-ecbe34729bb3 --notify-char 49535343-1e4d-4bd9-ba61-23c647249616 --debug
exit /b %errorlevel%

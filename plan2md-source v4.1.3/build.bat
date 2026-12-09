@echo off
cd /d "%~dp0"
rem Requires Go 1.21+ (https://go.dev/dl). Internet is needed once to fetch modules.
rem Optional: rebuild ui\index.html from template + fonts + script (needs Python 3):
rem   python ui\build_ui.py
go mod tidy || (pause & exit /b 1)
set CGO_ENABLED=0
go build -trimpath -ldflags "-H=windowsgui -s -w" -o plan2md.exe . || (pause & exit /b 1)
echo Built plan2md.exe
pause

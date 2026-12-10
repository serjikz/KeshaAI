@echo off
chcp 65001 >nul
setlocal enabledelayedexpansion

set "OUT_FILE=all_go_sources.txt"
if exist "%OUT_FILE%" del /f /q "%OUT_FILE%"

set "COUNT=0"
for /r %%F in (*.go) do (
    set "FULL_PATH=%%F"
    set "REL_PATH=!FULL_PATH:%CD%\=!"
    echo ============================================================ >> "%OUT_FILE%"
    echo FILE: !REL_PATH! >> "%OUT_FILE%"
    echo ============================================================ >> "%OUT_FILE%"
    type "%%F" >> "%OUT_FILE%"
    echo. >> "%OUT_FILE%"
    echo. >> "%OUT_FILE%"
    set /a COUNT+=1
)

echo Готово. Собрано файлов: %COUNT% в "%OUT_FILE%".
pause
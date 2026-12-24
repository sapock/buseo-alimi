@echo off
chcp 65001 >nul
rem 엑셀에 열어 둔 부서원 명단을 알리미로 보내요. alimi.exe와 같은 폴더에 두고 더블클릭하세요.
"%~dp0alimi.exe" excel

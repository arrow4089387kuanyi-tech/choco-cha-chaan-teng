@echo off
chcp 65001 >nul
echo ===================================================
echo   朱古力茶餐廳 - 更新並啟動伺服器
echo ===================================================

echo [1/3] 正在拉取最新的基礎映像...
docker compose pull

echo [2/4] 正在強制重新編譯 React 前端至最新版本...
docker run --rm -v "%cd%\frontend:/app" -w /app node:18-alpine sh -c "npm install && npm run build"
if %errorlevel% neq 0 (
    echo [錯誤]前端編譯失敗，請聯絡開發人員！
    pause
    exit /b %errorlevel%
)

echo [3/4] 正在同步最新 UI 到伺服器目錄...
echo d | xcopy /s /y /e "frontend\dist" "static" >nul

echo [4/4] 正在重新建構 Go 後端並啟動生產環境伺服器...
docker compose down
docker compose build --no-cache
docker compose up -d

echo.
echo ===================================================
echo   系統已在正式生產環境背景運行中！
echo   (已取消所有的測試環境參數)
echo   API 網址: http://localhost:8080
echo   管理後台: http://localhost:8080/admin
echo   WebSocket: ws://localhost:8080/ws
echo ===================================================
pause

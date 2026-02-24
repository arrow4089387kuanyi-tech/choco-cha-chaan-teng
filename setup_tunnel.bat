@echo off
chcp 65001 >nul
echo ============================================
echo  朱古力茶餐廳 — Cloudflare Tunnel 設定助手
echo ============================================
echo.
echo 此腳本將協助你設定 Cloudflare Tunnel，使你的主機 IP 完全匿名化。
echo.
echo ==============================================
echo  步驟 1：建立 Cloudflare 帳號及 Tunnel
echo ==============================================
echo.
echo 1. 前往 https://dash.cloudflare.com 註冊 / 登入
echo 2. 進入 Zero Trust > Networks > Tunnels
echo 3. 點擊 "Create a tunnel"
echo 4. 選擇 "Cloudflared" 連接方式
echo 5. 為 Tunnel 命名（例如：choco-mahjong）
echo 6. 在 Install connector 步驟，複製 Token
echo    （格式為一串長字串 eyJ...）
echo 7. 配置 Public Hostname：
echo    - Domain: 你的域名或 Cloudflare 分配的子域名
echo    - Service: http://app:8080
echo.
echo ==============================================
echo  步驟 2：貼上 Token
echo ==============================================
echo.

set /p TUNNEL_TOKEN=請貼上 Cloudflare Tunnel Token: 

if "%TUNNEL_TOKEN%"=="" (
    echo [錯誤] Token 不能為空！
    pause
    exit /b 1
)

echo.
echo [更新] 寫入 .env 中...

:: 檢查.env 是否已有 CLOUDFLARE_TUNNEL_TOKEN
findstr /C:"CLOUDFLARE_TUNNEL_TOKEN" .env >nul 2>&1
if %errorlevel%==0 (
    echo [資訊] .env 已有 CLOUDFLARE_TUNNEL_TOKEN，請手動更新
) else (
    echo.>> .env
    echo # Cloudflare Tunnel Token（匿名化公網存取）>> .env
    echo CLOUDFLARE_TUNNEL_TOKEN="%TUNNEL_TOKEN%">> .env
    echo [完成] Token 已寫入 .env
)

echo.
echo ==============================================
echo  步驟 3：啟動 Tunnel
echo ==============================================
echo.
echo 執行以下命令以啟動含 Tunnel 的完整服務：
echo.
echo   docker compose -p mahjong --profile tunnel up -d
echo.
echo 啟動後，你的網站將透過 Cloudflare 提供服務。
echo 你的真實 IP 將完全隱藏。
echo.
echo ==============================================
echo  安全提醒
echo ==============================================
echo.
echo - 確保 Windows 防火牆已封鎖對外的 8080 端口
echo - 只允許 localhost (127.0.0.1) 存取 8080
echo - Cloudflare 會自動提供 HTTPS + DDoS 防護
echo - 將 .env 中的 WEBAPP_URL 更新為你的 Cloudflare 域名
echo.
pause

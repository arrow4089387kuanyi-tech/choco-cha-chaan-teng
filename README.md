# 朱古力茶餐廳 - 即時麻將對戰系統 (賽博旺角版)

高效能、即時多人麻將遊戲後端。本系統為商業化營運而設計，基於 Go、PostgreSQL、Redis 及 React 構建，具備健壯的 WebSocket 處理、嚴格的財務風控、防止雙重花費的入出金系統，以及無 AI 介入的純粹玩家對戰機制。

---

## 🎲 遊戲規則與機制 (Game Mechanics)

系統支援三種經典麻將變體，專為快節奏的線上競技設計：

1. **香港麻將 (HK)**: 傳統 14 張，核心玩法著重造牌（如清一色、對對胡）、算番數。
2. **四川麻將 (血戰到底)**: 核心特徵為「缺一門」與「血戰到底」。一家胡牌後遊戲繼續，直到三家破產或牌山摸完。必須缺門才能胡牌。
3. **台灣麻將 (TW)**: 16 張玩法，具備獨特的「眼牌」、「連莊」機制，並支援多種台數計算（如大四喜、碰碰胡）。

### 🛡️ 玩家保護與離線機制
- **全真人對戰**: 系統 **嚴格禁止 AI 填補空缺**。排隊系統（Greedy Matchmaking）會堅持等待滿 4 位真人玩家才開局，確保對局公平性。
- **斷線保護與破產結算**:
  - **超時斷線 (60秒)**: 若玩家在 60 秒內未行動，系統會強制中斷遊戲 (`Status: terminated`) 並紀錄 `AITakeover`。不會由 AI 代打，而是直接解散並根據當前狀態退款/結算。
  - **即時破產 (Bankruptcy)**: 若玩家在局中因賠付導致泥碼餘額 $\le 0$，系統會立刻發送 `BANKRUPTCY_LOGOUT` 事件，強制將該玩家踢出遊戲並更新資料庫破產旗標，防止惡意負債。
- **私密包廂**: 支援透過 UUID 邀請連結直接創建/加入私密房間。

---

## 💰 財務系統與裂變分銷 (Finance & Referrals)

- **TRC-20 整合**: 完全基於 TronGrid API 實作。
  - **入金 (Deposit)**: 玩家綁定專屬位址 (DepositAddress)，系統 Worker 每 30 秒輪詢掃描，並透過 `TransactionLog` 表實現冪等性（Idempotency），徹底杜絕雙重入帳。
  - **提現 (Withdraw)**: 提交後鎖定可用餘額，大額 ($>500$) 轉入人工審核。預扣 2 USDT 平台服務費及即時評估的 Gas 費用。
- **抽水與佣金 (Rake & Commission)**:
  - 平台對贏家獎金收取一定比例的動態抽水（存入 `SystemTreasury` 金庫）。
  - **裂變機制**: 若玩家由推薦人邀請，推薦人將即時獲得抽水金額的 **10%** 並存入被隔離的 **`CommissionBalance`** 帳戶，不會與遊戲資金 (`ChipBalance`) 混淆。

---

## 🔒 系統與安全架構 (Security Configuration)

系統已在資料庫層與應用層進行深度安全強化：

1. **資料庫層安全**:
   - 所有的財務變動（入金、提現、結算）皆使用 `db.Transaction` 與行級鎖 (`SELECT ... FOR UPDATE`) 單線程處理，防止 Concurrency 競態條件。
   - `User` 表內建 `CHECK (chip_balance >= 0)` 約束，阻擋異常扣款。
2. **通訊與應用層**:
   - **Gin Rate Limiter**: 使用 Mutex 保護的令牌桶（Token Bucket）限制 IP 請求（60次/分鐘）。
   - **WebSocket Origin 檢查**: 嚴格校驗連線來源 `ALLOWED_ORIGINS`，防止 CSRF 劫持。
   - **環境變數 Fallback**: 彈性支援 `POSTGRES_USER` 與 `DB_USER` 命名，避免部署組態失誤導致連線失敗。
3. **基礎設施**:
   - `Dockerfile` 採最小化 Alpine 映像檔，靜態編譯並以 `appuser` 非特權用戶執行。

---

## 📁 核心檔案與目錄結構 (File Map)

### `cmd/api/`
- `main.go`: 應用程式進入點。初始化資料庫、Redis、設定 Gin 路由（包含靜態 SPA 回退，指向 `./static`），並啟動入金掃描器與 Telegram Bot。

### `internal/` (商業邏輯核心)
- **`game/`**: 遊戲引擎
  - `scoring.go` / `config.go`: 麻將底層邏輯（台數/番數計算，房型配置）。
  - `state_manager.go`: 狀態機，控制 60 秒 Turn Timer 與中斷結算邏輯。
  - `room.go`: 私密房（PrivateRoomManager）的進入許可管理。
- **`finance/`**:
  - `deposit_worker.go`: 背景掃描 TronGrid TRC-20 入金，並調用 Repository 進行防雙花的資料庫入帳。
- **`repository/`**: 資料庫操作
  - `finance.go`: 執行具備行級鎖 (`FOR UPDATE`) 的入/出金操作與手續費分潤。
  - `settlement.go`: 將 Redis 暫存的對局輸贏與抽水（Rake）結算寫回 PostgreSQL (`ChipBalance` 與 `CommissionBalance`)。
- **`redis/`**: 快取操作
  - `queue.go`: 貪婪式 (Greedy) 排隊配對演算法，確保持續等待 4 位真人玩家。
  - `game_state.go` / `mahjong_state.go`: 使用 Lua Script 確保遊戲資金轉移與抽水的絕對原子性（Atomicity）。
- **`ws/`**:
  - `handler.go`: WebSocket Hub 事件派發中心。處理連線、斷線、遊戲動作與破產強退 (`BANKRUPTCY_LOGOUT`)。
- **`api/`**: 
  - `admin.go` / `admin_advanced.go`: /admin 後台的遙測、報表輸出與人工提現審核 API。
- **`bot/`**:
  - `telegram.go`: TMA (Telegram Mini App) 整合與文字指令（/bind, /withdraw）處理。
- **`models/`**:
  - GORM 資料表定義（`User`, `Match`, `Transaction`, `SystemTreasury`, `AdminLog`）。

### `pkg/` (共用服務)
- `db/db.go`: PostgreSQL 單例連線與 AutoMigrate（含 `envFallback` 組態相容設計）。
- `cache/redis.go`: Redis 單例連線與 Ping 重試機制。
- `tron/client.go`: 封裝 TronGrid HTTP 請求，解析 TRC20 Transfer 事件。

### `frontend/` (React SPA)
- 基於 Vite, React 18 構建。組件包含 `App.tsx`（主路由）、`Lobby.tsx`（配對）與 `Finance.tsx`（完善狀態管理的帳房）。編譯結果存放於根目錄 `/static`。

---

## 🚀 部署指南 (Deployment Guide)

### 建議：Docker Compose 部署

本專案提供多階段構建的 Dockerfile，前端與後端將統一打包。

1. **環境變數準備**:
   請編輯 `.env`（確保 `HOT_WALLET_PRIVATE_KEY` 與 `DB_PASSWORD` 不外洩）：
   ```env
   # Database & Cache
   POSTGRES_USER=antigravity
   POSTGRES_PASSWORD=SecretPassword!
   POSTGRES_DB=antigravity_db
   
   # Blockchain & Telegram
   COMPANY_TRON_ADDRESS=Tq...YourCompanyDepositAddress
   HOT_WALLET_PRIVATE_KEY=...
   TELEGRAM_BOT_TOKEN=...
   ```
2. **建構與啟動**:
   使用專案目錄下的批次檔，或手動執行：
   ```bash
   # 背景啟動所有服務（DB, Redis, Go Backend）
   docker-compose up -d --build
   ```
3. **驗證**:
   - 前端/大廳: `http://localhost:8080/`
   - API 狀態: `http://localhost:8080/health`
   - 遊戲伺服器已自動讀取 `./static`，所有的 React 路由刷新（SPA 回退）皆由 `main.go` 無縫接管。

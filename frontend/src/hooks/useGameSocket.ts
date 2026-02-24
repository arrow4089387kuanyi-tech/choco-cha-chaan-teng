import { useState, useEffect, useCallback, useRef } from 'react';
import { useTelegram } from '../utils/telegram';

export interface Tile {
    id: number;
    type: 'character' | 'bamboo' | 'dot' | 'wind' | 'dragon' | 'hidden';
    value: number;
    name: string;
}

export interface GameState {
    match_id: string;
    players: string[];
    current_turn: string;
    deck_size: number;
    discards: Tile[];
    hands: Record<string, Tile[]>;
    revealed: Record<string, Tile[][]>;
    last_action: string;
    last_tile: Tile | null;
}

type GamePhase = 'idle' | 'matching' | 'playing' | 'finished';

interface ClaimRequest {
    target_id: string;
    tile: Tile;
}

export function useGameSocket() {
    const { user } = useTelegram();
    const [phase, setPhase] = useState<GamePhase>('idle');
    const [gameState, setGameState] = useState<GameState | null>(null);
    const [matchId, setMatchId] = useState('');
    const [claimRequest, setClaimRequest] = useState<ClaimRequest | null>(null);
    const [winResult, setWinResult] = useState<any>(null);
    const [connectionStatus, setConnectionStatus] = useState<'connecting' | 'connected' | 'disconnected' | 'error'>('connecting');
    const [errorMsg, setErrorMsg] = useState<string | null>(null);
    const wsRef = useRef<WebSocket | null>(null);

    // 建立 WebSocket 連線
    const connect = useCallback(() => {
        if (wsRef.current?.readyState === WebSocket.OPEN) return;

        const protocol = window.location.protocol === 'https:' ? 'wss' : 'ws';
        const initData = (window as any).Telegram?.WebApp?.initData || '';
        const wsUrl = `${protocol}://${window.location.host}/ws?user_id=${user.id}&initData=${encodeURIComponent(initData)}`;

        const ws = new WebSocket(wsUrl);
        wsRef.current = ws;

        ws.onopen = () => {
            console.log('[WS] 已連線至遊戲伺服器');
            setConnectionStatus('connected');
            setErrorMsg(null);
        };

        ws.onmessage = (event) => {
            try {
                const msg = JSON.parse(event.data);
                handleMessage(msg);
            } catch (e) {
                console.error('[WS] 解析訊息失敗', e);
            }
        };

        ws.onclose = () => {
            console.log('[WS] 連線已關閉，3 秒後重連...');
            setConnectionStatus('disconnected');
            setTimeout(connect, 3000);
        };

        ws.onerror = (e) => {
            console.error('[WS] 連線錯誤', e);
            setConnectionStatus('error');
            setErrorMsg('無法連線至遊戲伺服器，重新連線中...');
        };
    }, [user.id]);

    const handleMessage = useCallback((msg: { type: string; payload: any }) => {
        switch (msg.type) {
            case 'match_start':
                setMatchId(msg.payload.match_id);
                setGameState(msg.payload.state || msg.payload);
                setPhase('playing');
                setWinResult(null);
                break;

            case 'state_sync':
                setGameState(msg.payload);
                break;

            case 'draw_tile':
                // draw_tile 只是通知，state_sync 會跟著來
                break;

            case 'request_claim':
                setClaimRequest({
                    target_id: msg.payload.target_id,
                    tile: msg.payload.tile,
                });
                // 3 秒後自動清除（防止卡住）
                setTimeout(() => setClaimRequest(null), 5000);
                break;

            case 'game_terminated':
            case 'match_result':
                setPhase('finished');
                if (msg.payload) setWinResult(msg.payload);
                break;

            case 'error':
                console.warn('[遊戲] 伺服器錯誤:', msg.payload);
                setErrorMsg(typeof msg.payload === 'string' ? msg.payload : '發生錯誤');
                // 如果在配對中收到錯誤，退回 idle
                setPhase(prev => prev === 'matching' ? 'idle' : prev);
                // 5 秒自動清除錯誤
                setTimeout(() => setErrorMsg(null), 5000);
                break;

            default:
                console.log('[WS] 未處理的訊息:', msg);
        }
    }, []);

    // 發送遊戲動作
    const sendAction = useCallback((action: string, tileId?: number) => {
        if (!wsRef.current || wsRef.current.readyState !== WebSocket.OPEN) return;
        const payload: any = { action };
        if (tileId !== undefined) payload.tile_id = tileId;
        wsRef.current.send(JSON.stringify({ type: 'game_action', payload }));
    }, []);

    // 加入配對
    const joinMatch = useCallback((gameMode = 'hk', roomLevel = 1) => {
        if (!wsRef.current || wsRef.current.readyState !== WebSocket.OPEN) {
            setErrorMsg('尚未連線至伺服器，請稍候...');
            setTimeout(() => setErrorMsg(null), 3000);
            return;
        }
        setPhase('matching');
        setErrorMsg(null);
        wsRef.current.send(JSON.stringify({
            type: 'join_match',
            payload: { game_mode: gameMode, room_level: roomLevel },
        }));
    }, []);

    // 連線管理
    useEffect(() => {
        connect();
        return () => {
            wsRef.current?.close();
        };
    }, [connect]);

    const myHand = gameState?.hands?.[`tg${user.id}`] || [];
    const isMyTurn = gameState?.current_turn === `tg${user.id}`;

    return {
        phase,
        gameState,
        matchId,
        myHand,
        isMyTurn,
        claimRequest,
        winResult,
        connectionStatus,
        errorMsg,
        sendAction,
        joinMatch,
        setPhase,
        setClaimRequest,
    };
}

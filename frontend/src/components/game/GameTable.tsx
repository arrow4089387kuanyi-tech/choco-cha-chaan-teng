import { useState, useEffect, useMemo, useRef } from 'react';
import MahjongTile from './MahjongTile';
import { useGameSocket } from '../../hooks/useGameSocket';
import { useSoundEffects } from '../../hooks/useSoundEffects';
import '../../styles/animations.css';

// ── 模式主題色 ──
const MODE_THEMES: Record<string, {
    bg: string; centerBg: string; accent: string; accentDark: string;
    btnGradient: string; btnShadow: string; pulseColor: string;
    turnBg: string; turnText: string; subtitle: string; title: string;
}> = {
    hk: {
        bg: 'radial-gradient(ellipse at center, #1a3a2a 0%, #0d1f17 70%, #060e0a 100%)',
        centerBg: 'radial-gradient(ellipse at center, #1a3a2a 0%, #0d1f17 70%)',
        accent: '#fde68a', accentDark: '#16a34a',
        btnGradient: 'linear-gradient(135deg, #16a34a, #15803d)',
        btnShadow: '0 4px 12px rgba(22,163,74,0.4)',
        pulseColor: 'rgba(22,163,74,0.3)',
        turnBg: 'rgba(22,163,74,0.2)', turnText: '#4ade80',
        subtitle: '港式麻將 · 即時對戰', title: '旺角冰室',
    },
    sichuan: {
        bg: 'radial-gradient(ellipse at center, #3a1a1a 0%, #1f0d0d 70%, #0e0606 100%)',
        centerBg: 'radial-gradient(ellipse at center, #3a1a1a 0%, #1f0d0d 70%)',
        accent: '#fbbf24', accentDark: '#dc2626',
        btnGradient: 'linear-gradient(135deg, #dc2626, #b91c1c)',
        btnShadow: '0 4px 12px rgba(220,38,38,0.4)',
        pulseColor: 'rgba(220,38,38,0.3)',
        turnBg: 'rgba(220,38,38,0.2)', turnText: '#f87171',
        subtitle: '血戰到底 · 川味涮肉', title: '重慶大排檔',
    },
    tw: {
        bg: 'radial-gradient(ellipse at center, #1a1a3a 0%, #0d0d2a 70%, #06060e 100%)',
        centerBg: 'radial-gradient(ellipse at center, #1a1a3a 0%, #0d0d2a 70%)',
        accent: '#c4b5fd', accentDark: '#7c3aed',
        btnGradient: 'linear-gradient(135deg, #7c3aed, #6d28d9)',
        btnShadow: '0 4px 12px rgba(124,58,237,0.4)',
        pulseColor: 'rgba(124,58,237,0.3)',
        turnBg: 'rgba(124,58,237,0.2)', turnText: '#a78bfa',
        subtitle: '16 張台灣麻將 · 連莊到飽', title: '寶島夜市',
    },
};

function getUrlParams() {
    const params = new URLSearchParams(window.location.search);
    return {
        mode: params.get('mode') || 'hk',
        level: parseInt(params.get('level') || '1', 10),
    };
}

function getSeatingOrder(players: string[], myId: string) {
    const idx = players.indexOf(myId);
    if (idx === -1) return { right: players[1], top: players[2], left: players[3] };
    const order = [...players.slice(idx), ...players.slice(0, idx)];
    return { right: order[1] || '', top: order[2] || '', left: order[3] || '' };
}

// 短 ID 顯示
function shortId(pid: string) {
    if (pid.startsWith('bot_')) return '🤖 AI';
    return pid.replace('tg', '玩家 #').slice(0, 10);
}

export default function GameTable() {
    const {
        phase, gameState, myHand, isMyTurn, claimRequest,
        winResult, connectionStatus, errorMsg, sendAction, joinMatch, setPhase, setClaimRequest,
    } = useGameSocket();
    const { playTileClick, playDiscard, playPong, playClaim, playTurnBell, playWinFanfare, playSkip } = useSoundEffects();
    const [selectedTileId, setSelectedTileId] = useState<number | null>(null);
    const [lastTurnPlayer, setLastTurnPlayer] = useState('');
    const [claimCountdown, setClaimCountdown] = useState(5);
    const claimTimerRef = useRef<ReturnType<typeof setInterval> | null>(null);
    const winSoundPlayed = useRef(false);

    const { mode, level } = getUrlParams();
    const theme = MODE_THEMES[mode] || MODE_THEMES.hk;

    // 輪次提示音
    if (gameState && isMyTurn && gameState.current_turn !== lastTurnPlayer) {
        playTurnBell();
        setLastTurnPlayer(gameState.current_turn);
    }

    const myId = `tg${(window as any).Telegram?.WebApp?.initDataUnsafe?.user?.id || '0'}`;
    const seats = useMemo(() => {
        if (!gameState) return { right: '', top: '', left: '' };
        return getSeatingOrder(gameState.players, myId);
    }, [gameState, myId]);

    // 碰吃倒數計時
    useEffect(() => {
        if (claimRequest && claimRequest.target_id !== myId) {
            setClaimCountdown(5);
            if (claimTimerRef.current) clearInterval(claimTimerRef.current);
            claimTimerRef.current = setInterval(() => {
                setClaimCountdown(prev => {
                    if (prev <= 1) {
                        // 自動跳過
                        sendAction('skip');
                        setClaimRequest(null);
                        if (claimTimerRef.current) clearInterval(claimTimerRef.current);
                        return 0;
                    }
                    return prev - 1;
                });
            }, 1000);
        }
        return () => { if (claimTimerRef.current) clearInterval(claimTimerRef.current); };
    }, [claimRequest, myId, sendAction, setClaimRequest]);

    // === 等待 / 配對畫面 ===
    if (phase === 'idle') {
        return (
            <div style={{ ...styles.centerScreen, background: theme.centerBg }}>
                <div style={styles.logoBox}>
                    <div style={{ fontSize: 56, marginBottom: 8 }}>🀄</div>
                    <div style={{ fontSize: 24, fontWeight: 800, color: theme.accent, fontFamily: '"Noto Serif TC", serif' }}>
                        {theme.title}
                    </div>
                    <div style={{ fontSize: 13, color: '#94a3b8', marginTop: 4 }}>{theme.subtitle}</div>
                </div>
                <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginBottom: 16 }}>
                    <div style={{
                        width: 8, height: 8, borderRadius: '50%',
                        background: connectionStatus === 'connected' ? '#4ade80' :
                            connectionStatus === 'connecting' ? '#fbbf24' : '#ef4444',
                        boxShadow: connectionStatus === 'connected' ? '0 0 6px #4ade80' : 'none',
                    }} />
                    <span style={{ fontSize: 12, color: '#94a3b8' }}>
                        {connectionStatus === 'connected' ? '已連線' :
                            connectionStatus === 'connecting' ? '連線中...' : '連線中斷，重連中...'}
                    </span>
                </div>
                {errorMsg && (
                    <div style={{
                        background: 'rgba(239,68,68,0.15)', border: '1px solid rgba(239,68,68,0.4)',
                        borderRadius: 8, padding: '10px 20px', marginBottom: 16,
                        color: '#fca5a5', fontSize: 14, maxWidth: 400, textAlign: 'center' as const,
                    }}>
                        ⚠️ {errorMsg}
                    </div>
                )}
                <button onClick={() => joinMatch(mode, level)} style={{
                    ...styles.matchBtn,
                    background: connectionStatus === 'connected' ? theme.btnGradient : '#475569',
                    boxShadow: connectionStatus === 'connected' ? theme.btnShadow : 'none',
                    cursor: connectionStatus === 'connected' ? 'pointer' : 'not-allowed',
                }}>
                    即刻開波
                </button>
                <button onClick={() => { window.location.href = '/'; }} style={styles.backBtn}>
                    返回大廳
                </button>
            </div>
        );
    }

    if (phase === 'matching') {
        return (
            <div style={{ ...styles.centerScreen, background: theme.centerBg }}>
                <div className="pulse-active" style={{ ...styles.matchingPulse, background: theme.pulseColor }} />
                <div style={{ fontSize: 18, color: theme.accent, fontWeight: 700, marginTop: 16 }}>
                    等緊人入嚟...
                </div>
                <div style={{ fontSize: 13, color: '#94a3b8', marginTop: 8 }}>
                    正在配對中，5 秒後自動補 AI 機器人
                </div>
            </div>
        );
    }

    // === 結算畫面 ===
    if (phase === 'finished') {
        if (!winSoundPlayed.current) {
            playWinFanfare();
            winSoundPlayed.current = true;
        }
        const isDrawn = winResult?.reason === '流局';
        const winnerId = winResult?.winner || '';
        const isMe = winnerId === myId;
        const fan = winResult?.fan || 0;
        const amount = winResult?.amount || 0;

        return (
            <div style={{ ...styles.centerScreen, background: theme.centerBg }}>
                <div className="tile-win" style={{ fontSize: 64, marginBottom: 16 }}>
                    {isDrawn ? '🤝' : isMe ? '🏆' : '😔'}
                </div>
                <div style={{ fontSize: 28, color: theme.accent, fontWeight: 800, marginBottom: 8 }}>
                    {isDrawn ? '流局' : isMe ? '你贏了！' : '落敗...'}
                </div>

                {/* 結算明細 */}
                {!isDrawn && (
                    <div style={{
                        background: 'rgba(0,0,0,0.4)', borderRadius: 16, padding: '20px 32px',
                        border: '1px solid rgba(255,255,255,0.1)', marginBottom: 20, minWidth: 280,
                    }}>
                        <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 12 }}>
                            <span style={{ color: '#94a3b8', fontSize: 14 }}>贏家</span>
                            <span style={{ color: '#4ade80', fontSize: 14, fontWeight: 700 }}>
                                {shortId(winnerId)}
                            </span>
                        </div>
                        {fan > 0 && (
                            <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 12 }}>
                                <span style={{ color: '#94a3b8', fontSize: 14 }}>番數</span>
                                <span style={{ color: '#fbbf24', fontSize: 20, fontWeight: 800 }}>
                                    {fan} 番
                                </span>
                            </div>
                        )}
                        {amount !== 0 && (
                            <div style={{ display: 'flex', justifyContent: 'space-between', borderTop: '1px solid rgba(255,255,255,0.1)', paddingTop: 12 }}>
                                <span style={{ color: '#94a3b8', fontSize: 14 }}>
                                    {isMe ? '贏得' : '損失'}
                                </span>
                                <span style={{
                                    fontSize: 22, fontWeight: 800,
                                    color: isMe ? '#4ade80' : '#f87171',
                                }}>
                                    {isMe ? '+' : '-'}{Math.abs(amount).toLocaleString()} 籌碼
                                </span>
                            </div>
                        )}
                        {winResult?.hand_name && (
                            <div style={{ textAlign: 'center' as const, marginTop: 12, padding: '6px 0', background: 'rgba(251,191,36,0.1)', borderRadius: 8 }}>
                                <span style={{ color: '#fbbf24', fontSize: 16, fontWeight: 700 }}>
                                    🀄 {winResult.hand_name}
                                </span>
                            </div>
                        )}
                    </div>
                )}

                <div style={{ display: 'flex', gap: 12 }}>
                    <button onClick={() => {
                        winSoundPlayed.current = false;
                        setPhase('idle');
                    }} style={{
                        ...styles.matchBtn,
                        background: theme.btnGradient,
                        boxShadow: theme.btnShadow,
                    }}>
                        再嚟一鋪
                    </button>
                    <button onClick={() => { window.location.href = '/'; }} style={styles.backBtn}>
                        返回大廳
                    </button>
                </div>
            </div>
        );
    }

    if (!gameState) return null;

    // === 主牌桌 ===
    const discards = gameState.discards || [];
    const opponentHand = (pid: string) => gameState.hands?.[pid] || [];
    const showClaimPanel = claimRequest && claimRequest.target_id !== myId;

    return (
        <div style={{ ...styles.tableRoot, background: theme.bg }}>
            {/* ===== 對家 (上方) ===== */}
            <div style={styles.topPlayer}>
                <div style={styles.playerLabel}>
                    <span style={gameState.current_turn === seats.top
                        ? { ...styles.activeDot, background: theme.turnText, boxShadow: `0 0 6px ${theme.turnText}` }
                        : styles.inactiveDot} />
                    {shortId(seats.top)}
                </div>
                <div style={styles.opponentHand}>
                    {opponentHand(seats.top).map((t, i) => (
                        <MahjongTile key={i} tile={t} size="sm" className="tile-slide-in" />
                    ))}
                </div>
            </div>

            {/* ===== 左家 ===== */}
            <div style={styles.leftPlayer}>
                <div style={styles.playerLabelVert}>
                    <span style={gameState.current_turn === seats.left
                        ? { ...styles.activeDot, background: theme.turnText, boxShadow: `0 0 6px ${theme.turnText}` }
                        : styles.inactiveDot} />
                    {shortId(seats.left)}
                </div>
                <div style={styles.vertHand}>
                    {opponentHand(seats.left).map((t, i) => (
                        <MahjongTile key={i} tile={t} size="sm" className="tile-slide-in" />
                    ))}
                </div>
            </div>

            {/* ===== 右家 ===== */}
            <div style={styles.rightPlayer}>
                <div style={styles.playerLabelVert}>
                    <span style={gameState.current_turn === seats.right
                        ? { ...styles.activeDot, background: theme.turnText, boxShadow: `0 0 6px ${theme.turnText}` }
                        : styles.inactiveDot} />
                    {shortId(seats.right)}
                </div>
                <div style={styles.vertHand}>
                    {opponentHand(seats.right).map((t, i) => (
                        <MahjongTile key={i} tile={t} size="sm" className="tile-slide-in" />
                    ))}
                </div>
            </div>

            {/* ===== 中央區 ===== */}
            <div style={styles.center}>
                <div style={styles.deckInfo}>
                    <div style={{ fontSize: 11, color: '#94a3b8' }}>牌山</div>
                    <div style={{ fontSize: 28, fontWeight: 800, color: theme.accent }}>{gameState.deck_size}</div>
                </div>
                {/* 出牌池 */}
                <div style={styles.discardPool}>
                    {discards.slice(-12).map((t, i) => (
                        <MahjongTile key={i} tile={t} size="sm" />
                    ))}
                </div>
                {/* 輪次指示 */}
                {isMyTurn && (
                    <div className="pulse-active" style={{ ...styles.turnIndicator, background: theme.turnBg, color: theme.turnText }}>
                        🎯 輪到你了！
                    </div>
                )}

                {/* 碰吃槓選擇面板 */}
                {showClaimPanel && (
                    <div style={styles.claimOverlay}>
                        <div style={styles.claimPanel}>
                            <div style={{ fontSize: 13, color: '#94a3b8', marginBottom: 8 }}>
                                有人出了 <span style={{ color: '#fbbf24', fontWeight: 700 }}>{claimRequest.tile?.name || '一張牌'}</span>
                                <span style={{ color: '#f87171', marginLeft: 8, fontWeight: 700 }}>{claimCountdown}s</span>
                            </div>
                            {/* 碰吃槓倒數進度條 */}
                            <div style={{ width: '100%', height: 3, background: 'rgba(255,255,255,0.1)', borderRadius: 2, marginBottom: 12 }}>
                                <div style={{
                                    width: `${(claimCountdown / 5) * 100}%`, height: '100%',
                                    background: claimCountdown > 2 ? '#4ade80' : '#f87171',
                                    borderRadius: 2, transition: 'width 1s linear',
                                }} />
                            </div>
                            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' as const, justifyContent: 'center' }}>
                                <button style={{ ...styles.claimBtn, background: '#f59e0b', color: '#000' }} onClick={() => {
                                    playPong();
                                    sendAction('claim', claimRequest.tile.id);
                                    setClaimRequest(null);
                                    if (claimTimerRef.current) clearInterval(claimTimerRef.current);
                                }}>
                                    碰 🔥
                                </button>
                                <button style={{ ...styles.claimBtn, background: '#3b82f6' }} onClick={() => {
                                    playClaim();
                                    sendAction('claim', claimRequest.tile.id);
                                    setClaimRequest(null);
                                    if (claimTimerRef.current) clearInterval(claimTimerRef.current);
                                }}>
                                    吃 🍽️
                                </button>
                                <button style={{ ...styles.claimBtn, background: '#8b5cf6' }} onClick={() => {
                                    playPong();
                                    sendAction('claim', claimRequest.tile.id);
                                    setClaimRequest(null);
                                    if (claimTimerRef.current) clearInterval(claimTimerRef.current);
                                }}>
                                    槓 💥
                                </button>
                                <button style={{ ...styles.claimBtn, background: '#dc2626' }} onClick={() => {
                                    sendAction('win');
                                    setClaimRequest(null);
                                    if (claimTimerRef.current) clearInterval(claimTimerRef.current);
                                }}>
                                    胡！🀄
                                </button>
                                <button style={{ ...styles.claimBtn, background: '#475569' }} onClick={() => {
                                    playSkip();
                                    sendAction('skip');
                                    setClaimRequest(null);
                                    if (claimTimerRef.current) clearInterval(claimTimerRef.current);
                                }}>
                                    過
                                </button>
                            </div>
                        </div>
                    </div>
                )}
            </div>

            {/* ===== 自己 (底部) ===== */}
            <div style={styles.bottomPlayer}>
                {/* 已亮牌組 */}
                {gameState.revealed?.[myId]?.length > 0 && (
                    <div style={styles.revealedRow}>
                        {gameState.revealed[myId].map((group, gi) => (
                            <div key={gi} style={styles.meldGroup}>
                                {group.map((t, ti) => (
                                    <MahjongTile key={ti} tile={t} size="sm" className="tile-claim" />
                                ))}
                            </div>
                        ))}
                    </div>
                )}
                {/* 手牌 */}
                <div style={styles.myHand}>
                    {myHand.map((tile) => (
                        <MahjongTile
                            key={tile.id}
                            tile={tile}
                            size="md"
                            selected={selectedTileId === tile.id}
                            disabled={!isMyTurn}
                            onClick={() => {
                                playTileClick();
                                if (selectedTileId === tile.id) {
                                    // 再次點擊已選牌 = 直接出牌
                                    playDiscard();
                                    sendAction('discard', tile.id);
                                    setSelectedTileId(null);
                                } else {
                                    setSelectedTileId(tile.id);
                                }
                            }}
                            className="tile-slide-in"
                        />
                    ))}
                </div>

                {/* 操作按鈕列 */}
                <div style={styles.actionBar}>
                    {isMyTurn && gameState.last_action !== 'draw' && (
                        <button style={{ ...styles.actionBtn, background: theme.accentDark }}
                            onClick={() => sendAction('draw')}>
                            🀄 摸牌
                        </button>
                    )}
                    {isMyTurn && selectedTileId !== null && (
                        <button style={{ ...styles.actionBtn, background: '#dc2626' }}
                            onClick={() => {
                                playDiscard();
                                sendAction('discard', selectedTileId);
                                setSelectedTileId(null);
                            }}>
                            👆 出牌
                        </button>
                    )}
                    {isMyTurn && gameState.last_action === 'draw' && (
                        <button style={{ ...styles.actionBtn, background: '#059669' }}
                            onClick={() => sendAction('win')}>
                            🏆 自摸
                        </button>
                    )}
                </div>
            </div>
        </div>
    );
}

// ============ 樣式 ============
const styles: Record<string, React.CSSProperties> = {
    tableRoot: {
        width: '100vw', height: '100vh',
        display: 'grid',
        gridTemplateRows: 'auto 1fr auto',
        gridTemplateColumns: 'auto 1fr auto',
        overflow: 'hidden', position: 'relative',
        fontFamily: '"Noto Serif TC", "PingFang TC", sans-serif',
    },
    centerScreen: {
        width: '100vw', height: '100vh',
        display: 'flex', flexDirection: 'column',
        alignItems: 'center', justifyContent: 'center',
        fontFamily: '"Noto Serif TC", "PingFang TC", sans-serif',
    },
    logoBox: {
        textAlign: 'center' as const, marginBottom: 32,
    },
    matchBtn: {
        padding: '14px 48px',
        color: '#fff', border: 'none', borderRadius: 12,
        fontSize: 18, fontWeight: 700, cursor: 'pointer',
    },
    backBtn: {
        padding: '10px 32px', background: 'transparent',
        color: '#94a3b8', border: '1px solid #475569', borderRadius: 8,
        fontSize: 14, cursor: 'pointer', marginTop: 12,
    },
    matchingPulse: {
        width: 80, height: 80, borderRadius: '50%',
    },

    // 對家
    topPlayer: {
        gridColumn: '2', gridRow: '1',
        display: 'flex', flexDirection: 'column', alignItems: 'center',
        padding: '8px 0',
    },
    playerLabel: {
        fontSize: 11, color: '#94a3b8', marginBottom: 4,
        display: 'flex', alignItems: 'center', gap: 4,
    },
    opponentHand: {
        display: 'flex', gap: 2, justifyContent: 'center', flexWrap: 'wrap' as const,
    },

    // 左家
    leftPlayer: {
        gridColumn: '1', gridRow: '2',
        display: 'flex', flexDirection: 'column', alignItems: 'center',
        justifyContent: 'center', padding: '0 4px',
    },
    playerLabelVert: {
        fontSize: 10, color: '#94a3b8', marginBottom: 4, writingMode: 'vertical-rl' as const,
        display: 'flex', alignItems: 'center', gap: 4,
    },
    vertHand: {
        display: 'flex', flexDirection: 'column' as const, gap: 2,
    },

    // 右家
    rightPlayer: {
        gridColumn: '3', gridRow: '2',
        display: 'flex', flexDirection: 'column', alignItems: 'center',
        justifyContent: 'center', padding: '0 4px',
    },

    // 中央
    center: {
        gridColumn: '2', gridRow: '2',
        display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center',
        position: 'relative',
    },
    deckInfo: {
        textAlign: 'center' as const, marginBottom: 8,
    },
    discardPool: {
        display: 'flex', flexWrap: 'wrap' as const, gap: 3,
        justifyContent: 'center', maxWidth: 260,
        padding: 10, borderRadius: 10,
        background: 'rgba(255,255,255,0.05)',
        border: '1px solid rgba(255,255,255,0.08)',
    },
    turnIndicator: {
        marginTop: 12, padding: '8px 20px', borderRadius: 20,
        fontSize: 14, fontWeight: 700,
    },

    // 碰吃槓面板
    claimOverlay: {
        position: 'absolute' as const, bottom: 0, left: '50%', transform: 'translateX(-50%)',
        zIndex: 10,
    },
    claimPanel: {
        background: 'rgba(0,0,0,0.85)', borderRadius: 16, padding: '16px 24px',
        border: '1px solid rgba(255,255,255,0.15)',
        backdropFilter: 'blur(8px)',
        minWidth: 300,
    },
    claimBtn: {
        padding: '10px 16px', color: '#fff', border: 'none', borderRadius: 10,
        fontSize: 15, fontWeight: 700, cursor: 'pointer',
        boxShadow: '0 2px 8px rgba(0,0,0,0.3)',
        transition: 'all 0.15s ease',
    },

    // 自己
    bottomPlayer: {
        gridColumn: '1 / 4', gridRow: '3',
        display: 'flex', flexDirection: 'column', alignItems: 'center',
        padding: '4px 0 12px',
        background: 'linear-gradient(180deg, transparent, rgba(0,0,0,0.4))',
    },
    myHand: {
        display: 'flex', gap: 4, justifyContent: 'center', flexWrap: 'wrap' as const,
        padding: '4px 8px',
    },
    revealedRow: {
        display: 'flex', gap: 8, marginBottom: 4,
    },
    meldGroup: {
        display: 'flex', gap: 1, padding: '2px 4px',
        background: 'rgba(255,255,255,0.05)', borderRadius: 4,
    },
    actionBar: {
        display: 'flex', gap: 8, marginTop: 8,
    },
    actionBtn: {
        padding: '10px 22px', color: '#fff',
        border: 'none', borderRadius: 10, fontSize: 15, fontWeight: 700,
        cursor: 'pointer', boxShadow: '0 2px 8px rgba(0,0,0,0.3)',
    },

    activeDot: {
        width: 6, height: 6, borderRadius: '50%',
        display: 'inline-block',
    },
    inactiveDot: {
        width: 6, height: 6, borderRadius: '50%',
        background: '#475569', display: 'inline-block',
    },
};

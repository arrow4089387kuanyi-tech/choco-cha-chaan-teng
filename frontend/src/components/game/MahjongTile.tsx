interface Tile {
    id: number;
    type: string;
    value: number;
    name: string;
}

// ── 麻將牌 Emoji 花色映射 ──
const TILE_EMOJI: Record<string, Record<number, string>> = {
    character: { 1: '🀇', 2: '🀈', 3: '🀉', 4: '🀊', 5: '🀋', 6: '🀌', 7: '🀍', 8: '🀎', 9: '🀏' },
    bamboo: { 1: '🀐', 2: '🀑', 3: '🀒', 4: '🀓', 5: '🀔', 6: '🀕', 7: '🀖', 8: '🀗', 9: '🀘' },
    dot: { 1: '🀙', 2: '🀚', 3: '🀛', 4: '🀜', 5: '🀝', 6: '🀞', 7: '🀟', 8: '🀠', 9: '🀡' },
    wind: { 1: '🀀', 2: '🀁', 3: '🀂', 4: '🀃' },
    dragon: { 1: '🀄', 2: '🀅', 3: '🀆' },
};

// 牌面文字映射（fallback）
const CHAR_NAMES: Record<number, string> = { 1: '一', 2: '二', 3: '三', 4: '四', 5: '五', 6: '六', 7: '七', 8: '八', 9: '九' };
const SUIT_LABELS: Record<string, { label: string; color: string }> = {
    character: { label: '萬', color: '#dc2626' },
    bamboo: { label: '條', color: '#16a34a' },
    dot: { label: '筒', color: '#2563eb' },
    wind: { label: '風', color: '#1e293b' },
    dragon: { label: '', color: '#dc2626' },
};

const WIND_NAMES: Record<number, string> = { 1: '東', 2: '南', 3: '西', 4: '北' };
const DRAGON_NAMES: Record<number, { text: string; color: string }> = {
    1: { text: '中', color: '#dc2626' },
    2: { text: '發', color: '#16a34a' },
    3: { text: '白', color: '#94a3b8' },
};

interface MahjongTileProps {
    tile: Tile;
    size?: 'sm' | 'md' | 'lg';
    selected?: boolean;
    highlighted?: boolean;
    disabled?: boolean;
    onClick?: () => void;
    className?: string;
}

const SIZES = {
    sm: { w: 30, h: 40, emoji: 20, font: 10, sub: 7 },
    md: { w: 42, h: 58, emoji: 28, font: 14, sub: 9 },
    lg: { w: 54, h: 72, emoji: 36, font: 18, sub: 12 },
};

export default function MahjongTile({ tile, size = 'md', selected, highlighted, disabled, onClick, className = '' }: MahjongTileProps) {
    const s = SIZES[size];

    // 隱藏牌（牌背）
    if (tile.type === 'hidden') {
        return (
            <div className={className} style={{
                width: s.w, height: s.h, borderRadius: 5,
                background: 'linear-gradient(145deg, #1a5c3a, #0d3320)',
                border: '1.5px solid #2d8a56',
                boxShadow: 'inset 0 1px 4px rgba(0,0,0,0.5), 0 1px 2px rgba(0,0,0,0.3)',
                display: 'flex', alignItems: 'center', justifyContent: 'center',
                cursor: 'default', flexShrink: 0,
            }}>
                <span style={{ fontSize: s.emoji * 0.7, opacity: 0.4 }}>🀄</span>
            </div>
        );
    }

    const emoji = TILE_EMOJI[tile.type]?.[tile.value];
    const suitInfo = SUIT_LABELS[tile.type] || { label: '', color: '#1e293b' };

    // 取得顯示文字
    let displayText = '';
    let displayColor = suitInfo.color;
    if (tile.type === 'wind') {
        displayText = WIND_NAMES[tile.value] || '';
    } else if (tile.type === 'dragon') {
        const d = DRAGON_NAMES[tile.value];
        displayText = d?.text || '';
        displayColor = d?.color || '#1e293b';
    } else {
        displayText = CHAR_NAMES[tile.value] || '';
    }

    return (
        <div
            onClick={disabled ? undefined : onClick}
            className={className}
            style={{
                width: s.w, height: s.h, borderRadius: 6,
                background: selected
                    ? 'linear-gradient(180deg, #fef9c3 0%, #fde68a 100%)'
                    : 'linear-gradient(180deg, #ffffff 0%, #f1f5f9 60%, #e2e8f0 100%)',
                border: highlighted ? '2px solid #f59e0b'
                    : selected ? '2px solid #eab308'
                        : '1px solid #cbd5e1',
                boxShadow: selected
                    ? '0 -6px 0 #eab308, 0 2px 8px rgba(0,0,0,0.25), inset 0 1px 0 rgba(255,255,255,0.8)'
                    : '0 2px 4px rgba(0,0,0,0.12), inset 0 1px 0 rgba(255,255,255,0.9)',
                display: 'flex', flexDirection: 'column' as const,
                alignItems: 'center', justifyContent: 'center',
                cursor: disabled ? 'default' : 'pointer',
                transform: selected ? 'translateY(-10px) scale(1.05)' : 'translateY(0)',
                transition: 'all 0.15s ease',
                userSelect: 'none' as const, flexShrink: 0,
                opacity: disabled ? 0.6 : 1,
                position: 'relative' as const,
            }}
        >
            {/* 頂部花色色條 */}
            <div style={{
                position: 'absolute', top: 0, left: 0, right: 0, height: 3,
                background: displayColor, borderRadius: '6px 6px 0 0', opacity: 0.8,
            }} />

            {emoji ? (
                /* Emoji 模式 — 大牌面 */
                <span style={{
                    fontSize: s.emoji,
                    lineHeight: 1,
                    filter: 'drop-shadow(0 1px 1px rgba(0,0,0,0.15))',
                }}>{emoji}</span>
            ) : (
                /* Fallback 文字模式 */
                <>
                    <span style={{
                        fontSize: s.font, fontWeight: 800, color: displayColor,
                        lineHeight: 1.1, fontFamily: '"Noto Serif TC", "KaiTi", serif',
                    }}>{displayText}</span>
                    {suitInfo.label && (
                        <span style={{
                            fontSize: s.sub, color: '#64748b', lineHeight: 1,
                            fontFamily: '"Noto Serif TC", "KaiTi", serif',
                        }}>{suitInfo.label}</span>
                    )}
                </>
            )}
        </div>
    );
}

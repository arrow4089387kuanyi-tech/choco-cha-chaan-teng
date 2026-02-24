import { useState } from 'react';
import { useTelegram } from '../utils/telegram';
import { useNavigate } from 'react-router-dom';

const MODES = [
    { id: 'hk', title: '旺角冰室', subtitle: '極速食糊', color: 'border-b-4 border-b-rose-500', rules: '傳統香港跑馬仔玩法。\n13張牌起手。\n無字、無花，只碰不吃。\n最快胡牌者獨得全部籌碼！' },
    { id: 'sichuan', title: '重慶大排檔', subtitle: '無限涮肉', color: 'border-b-4 border-b-orange-600', rules: '四川血戰到底玩法。\n108張牌起手，無字無風。\n一家胡牌遊戲不中斷，直到三家胡牌或牌山摸完為止。\n血流成河，輸贏刺激！' },
    { id: 'tw', title: '寶島夜市', subtitle: '連莊吃飽飽', color: 'border-b-4 border-b-emerald-600', rules: '正宗台灣 16 張麻將。\n包含花牌，共 144 張。\n嚴格計算台數，吃碰槓皆可。\n自摸三家賠，享受無盡連莊樂趣！' }
];

const ROOM_LEVELS = [
    { id: 0, name: "散座", base: "1" },
    { id: 1, name: "卡位", base: "10" },
    { id: 2, name: "雅座", base: "50" },
    { id: 3, name: "貴賓房", base: "200" },
    { id: 4, name: "至尊廳", base: "1000" },
];

const Lobby = () => {
    const { user } = useTelegram();
    const navigate = useNavigate();
    const [viewMode, setViewMode] = useState<'lobby' | 'menu'>('lobby');
    const [selectedMode, setSelectedMode] = useState(0);
    const [isConnecting, setIsConnecting] = useState(false);
    const [showRulesFor, setShowRulesFor] = useState<number | null>(null);

    const startGame = (levelId: number) => {
        setIsConnecting(true);
        navigate(`/game?mode=${MODES[selectedMode].id}&level=${levelId}`);
    };

    return (
        <div className="h-full w-full flex flex-col relative transition-opacity duration-500 ease-in-out pb-16">
            {/* Top Bar - 會員卡風格，無籌碼 */}
            <div className="bg-[#FAF9F6] m-3 p-3 rounded-xl border-4 border-cafe-text shadow-retro relative overflow-hidden shrink-0">
                <div className="absolute inset-x-0 -bottom-6 h-12 bg-cafe-accent/10 transform -rotate-2"></div>
                <div className="flex items-center space-x-3 relative z-10">
                    <div className="relative">
                        <div className="w-14 h-14 rounded-lg bg-cafe-bg border-2 border-cafe-text shadow-[2px_2px_0_#2d2d2d] overflow-hidden flex items-center justify-center shrink-0">
                            {user.avatar ? (
                                <img src={user.avatar} alt="" className="w-full h-full object-cover" />
                            ) : (
                                <div className="text-cafe-text font-black text-xl">{user.name.charAt(0)}</div>
                            )}
                        </div>
                        <div className="absolute -bottom-1 -right-1 w-3 h-3 bg-green-500 rounded-full border-2 border-cafe-card"></div>
                    </div>
                    <div className="flex-1 min-w-0">
                        <h2 className="text-lg font-black text-cafe-text truncate">{user.name}</h2>
                        <p className="text-xs font-bold text-gray-500 truncate">冰室會員證 #{user.id.slice(-6)}</p>
                    </div>
                </div>
            </div>

            {/* 跑馬燈 */}
            <div className="overflow-hidden whitespace-nowrap bg-cafe-text/90 text-cafe-bg py-1.5 text-sm tracking-wide mb-3 shadow-sm">
                <div className="inline-block animate-[marquee_15s_linear_infinite]">
                    歡迎光臨朱古力冰室，今日特餐已售完。請各位食客隨意搭檯入座。
                </div>
            </div>

            {viewMode === 'lobby' ? (
                <main className="flex-1 flex flex-col justify-start overflow-auto w-full max-w-2xl mx-auto px-3">
                    <div className="text-center mb-4">
                        <h2 className="text-2xl font-black text-cafe-text tracking-widest mb-1">精選餐牌</h2>
                        <p className="text-gray-500 text-sm">選擇您的入座區域</p>
                    </div>

                    {/* 3 cards side-by-side - 禁止換行 */}
                    <div className="flex gap-3 justify-center py-2" style={{ flexWrap: 'nowrap' }}>
                        {MODES.map((mode, idx) => {
                            const isSelected = selectedMode === idx;
                            return (
                                <div
                                    key={mode.id}
                                    onClick={() => setSelectedMode(idx)}
                                    className={`
                                        flex-1 min-w-0 rounded-2xl bg-[#fffff8] cursor-pointer relative
                                        transition-all duration-300 ease-out flex flex-col
                                        ${isSelected ? 'scale-105 shadow-[5px_5px_0_rgba(0,0,0,0.8)] border-cafe-text border-3 z-10 ' + mode.color : 'scale-100 opacity-80 shadow-md border-cafe-text/40 border-2'}
                                    `}
                                >
                                    <button
                                        onClick={(e) => { e.stopPropagation(); setShowRulesFor(idx); }}
                                        className="absolute top-2 right-2 w-6 h-6 rounded-full bg-gray-100 flex items-center justify-center text-gray-400 hover:bg-gray-200 hover:text-gray-800 transition-colors z-10 text-xs"
                                    >ⓘ</button>
                                    <div className="p-3 pt-5 flex-1 flex flex-col justify-center text-center space-y-1.5">
                                        <h3 className={`text-base font-black tracking-wider ${isSelected ? 'text-gray-900' : 'text-gray-500'}`}>
                                            {mode.title}
                                        </h3>
                                        <div className="w-8 h-0.5 bg-gray-200 mx-auto rounded-full"></div>
                                        <p className={`text-xs font-bold ${isSelected ? 'text-gray-600' : 'text-gray-400'}`}>
                                            {mode.subtitle}
                                        </p>
                                    </div>
                                </div>
                            );
                        })}
                    </div>

                    <div className="w-full mt-6">
                        <button
                            onClick={() => setViewMode('menu')}
                            className="w-full py-3 rounded-xl font-black text-lg tracking-widest shadow-[4px_4px_0_rgba(0,0,0,0.8)]
                                transition-all duration-200 flex justify-center items-center
                                bg-cafe-mtr-green text-white border-2 border-cafe-text hover:bg-emerald-700 active:scale-[0.98] active:translate-y-1 active:shadow-none"
                        >
                            查閱點菜單
                        </button>
                    </div>
                </main>
            ) : viewMode === 'menu' ? (
                <main className="flex-1 flex flex-col overflow-auto w-full max-w-md mx-auto px-4">
                    <button onClick={() => setViewMode('lobby')} className="flex items-center text-cafe-text mb-4 font-bold active:scale-95 transition-transform w-fit bg-white/50 px-3 py-1 rounded-full text-sm">
                        ← 返回大廳
                    </button>

                    <div className="bg-[#fffff8] rounded-xl shadow-xl border-2 border-dashed border-gray-400 p-5 relative">
                        <h2 className="text-2xl font-black text-center text-[#3e2723] mb-2 tracking-widest">{MODES[selectedMode].title}</h2>
                        <p className="text-center text-gray-500 font-bold mb-5 text-xs border-b-2 border-dashed border-gray-300 pb-3">冰室點菜單</p>

                        <div className="space-y-3">
                            {ROOM_LEVELS.map((level) => (
                                <button
                                    key={level.id}
                                    onClick={() => !isConnecting && startGame(level.id)}
                                    disabled={isConnecting}
                                    className="w-full flex justify-between items-center p-3 rounded-lg border-2 transition-all
                                        border-[#3e2723] bg-white hover:bg-yellow-50 active:scale-95 cursor-pointer shadow-sm"
                                >
                                    <div className="flex flex-col text-left">
                                        <span className="text-lg font-black tracking-widest text-[#3e2723]">{level.name}</span>
                                        <span className="text-xs mt-1 font-bold text-gray-600">底注: {level.base}</span>
                                    </div>
                                    <div className="text-cafe-accent font-black text-sm tracking-wider">
                                        入座
                                    </div>
                                </button>
                            ))}
                        </div>

                        {isConnecting && (
                            <div className="absolute inset-0 bg-white/80 backdrop-blur-sm z-10 flex items-center justify-center rounded-xl flex-col">
                                <span className="text-lg font-black text-[#3e2723] tracking-widest animate-pulse">安排搭檯中...</span>
                            </div>
                        )}
                    </div>
                </main>
            ) : null}

            {/* Rules Modal */}
            {showRulesFor !== null && (
                <div className="fixed inset-0 z-50 flex items-center justify-center bg-black bg-opacity-60 backdrop-blur-sm p-4" onClick={() => setShowRulesFor(null)}>
                    <div className="bg-white rounded-2xl shadow-2xl p-6 w-full max-w-sm border-4 border-cafe-text border-b-8" onClick={e => e.stopPropagation()}>
                        <h3 className="text-2xl font-black text-gray-800 mb-2 tracking-widest">{MODES[showRulesFor].title}</h3>
                        <div className="w-12 h-1 bg-cafe-accent rounded-full mb-6"></div>
                        <div className="space-y-3 text-gray-600 font-bold text-sm">
                            {MODES[showRulesFor].rules.split('\n').map((line, i) => (
                                <p key={i} className="flex items-start">
                                    <span className="mr-3 text-cafe-accent font-black shrink-0">•</span>
                                    <span>{line}</span>
                                </p>
                            ))}
                        </div>
                        <button onClick={() => setShowRulesFor(null)}
                            className="mt-8 w-full py-3 bg-cafe-bg hover:bg-yellow-100 text-cafe-text border-2 border-cafe-text shadow-[0_4px_0_#2d2d2d] active:shadow-none active:translate-y-1 font-black rounded-xl transition-all tracking-widest text-lg">
                            我知道了
                        </button>
                    </div>
                </div>
            )}
        </div>
    );
};

export default Lobby;

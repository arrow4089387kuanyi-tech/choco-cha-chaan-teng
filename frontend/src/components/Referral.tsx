import { useEffect, useState } from 'react';
import { useTelegram } from '../utils/telegram';

const Referral = () => {
    const { user } = useTelegram();
    const WebAppURL = "https://t.me/ChocoMj888Bot/app";
    const referralLink = `${WebAppURL}?start=${user.id}`;

    const promoLines = [
        '朱古力冰室 — 全城最正真人麻將對戰',
        '',
        '三大招牌特餐任你揀：',
        '旺角冰室（極速食糊）· 3% 茶錢',
        '重慶大排檔（血戰涮肉）· 5% 茶錢',
        '寶島夜市（連莊到飽）· 8% 茶錢',
        '',
        '100% 真人開檯，絕無機器人',
        '贏到即走，提現秒到帳',
        '',
        `立即入座 >>> ${referralLink}`,
    ];
    const promoText = promoLines.join('\n');

    const [stats, setStats] = useState({ commissionBalance: '---', referredCount: 0, loading: true });
    const [copied, setCopied] = useState<'link' | 'promo' | null>(null);

    useEffect(() => {
        fetch(`/api/user/me?user_id=${user.id}`)
            .then(r => r.json())
            .then(data => {
                setStats({
                    commissionBalance: data.commission_balance || '0.00',
                    referredCount: data.referred_count || 0,
                    loading: false,
                });
            })
            .catch(() => setStats(s => ({ ...s, loading: false })));
    }, [user.id]);

    const handleCopy = (text: string, type: 'link' | 'promo') => {
        navigator.clipboard.writeText(text);
        setCopied(type);
        setTimeout(() => setCopied(null), 2000);
    };

    return (
        <div className="max-w-md mx-auto space-y-6 px-4 pb-24">
            <h2 className="text-3xl font-black text-center text-cafe-text tracking-widest mb-2">加盟冰室</h2>
            <p className="text-center text-sm font-bold text-cafe-accent mb-6 leading-relaxed">
                推薦朋友加入<br />
                每局抽水 <span className="text-lg text-cafe-red shadow-neon bg-white px-1">10%</span> 佣金自動入帳
            </p>

            {/* Stats */}
            <div className="grid grid-cols-2 gap-4">
                <div className="bg-green-50 border border-green-200 rounded-lg p-4 text-center">
                    <p className="text-xs font-bold text-green-700 mb-1">佣金總收益</p>
                    <p className="text-2xl font-black text-green-600">
                        {stats.loading ? '---' : `$${stats.commissionBalance}`}
                    </p>
                </div>
                <div className="bg-blue-50 border border-blue-200 rounded-lg p-4 text-center">
                    <p className="text-xs font-bold text-blue-700 mb-1">已邀請</p>
                    <p className="text-2xl font-black text-blue-600">
                        {stats.loading ? '---' : `${stats.referredCount} 人`}
                    </p>
                </div>
            </div>

            {/* Referral Link */}
            <div className="bg-cafe-white border-2 border-cafe-text shadow-retro rounded-xl p-5">
                <h3 className="font-black text-lg mb-3">您的專屬推廣連結</h3>
                <div className="flex w-full items-center bg-gray-100 rounded-lg border border-gray-300 overflow-hidden mb-4">
                    <input type="text" readOnly value={referralLink}
                        className="flex-1 bg-transparent px-3 py-2 text-sm text-gray-700 outline-none font-mono" />
                    <button onClick={() => handleCopy(referralLink, 'link')}
                        className="bg-cafe-accent text-white px-4 py-2 font-bold hover:bg-yellow-600 transition-colors shrink-0">
                        {copied === 'link' ? '已複製' : '複製'}
                    </button>
                </div>

                {/* 推廣文案預覽 */}
                <div className="bg-gray-50 border border-gray-200 rounded-lg p-4 mb-4">
                    <p className="text-xs font-bold text-gray-400 mb-2">推廣文案預覽</p>
                    <div className="text-sm text-gray-700 leading-relaxed whitespace-pre-line font-medium">
                        {promoLines.map((line, i) => (
                            <span key={i}>
                                {line}
                                {i < promoLines.length - 1 && <br />}
                            </span>
                        ))}
                    </div>
                </div>

                <button onClick={() => handleCopy(promoText, 'promo')}
                    className="w-full py-3 bg-cafe-mtr-green text-white border-2 border-cafe-text shadow-[0_4px_0_#2d2d2d] active:shadow-none active:translate-y-1 font-black rounded-xl transition-all tracking-widest text-sm">
                    {copied === 'promo' ? '已複製到剪貼簿' : '一鍵複製推廣文案'}
                </button>
            </div>
        </div>
    );
};

export default Referral;

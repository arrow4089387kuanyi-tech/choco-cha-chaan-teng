import { useEffect, useState } from 'react';
import { useTelegram } from '../utils/telegram';

const Profile = () => {
    const { user } = useTelegram();
    const [stats, setStats] = useState({
        uid: user.id,
        usdtBalance: '---',
        commissionBalance: '---',
        referredCount: 0,
        loading: true,
    });

    useEffect(() => {
        fetch(`/api/user/me?user_id=${user.id}`)
            .then(r => r.json())
            .then(data => {
                setStats({
                    uid: data.uid || user.id,
                    usdtBalance: data.chip_balance || '0.00',
                    commissionBalance: data.commission_balance || '0.00',
                    referredCount: data.referred_count || 0,
                    loading: false,
                });
            })
            .catch(() => setStats(s => ({ ...s, loading: false })));
    }, [user.id]);

    return (
        <div className="max-w-md mx-auto space-y-6 px-4 pb-24">
            <h2 className="text-3xl font-black text-center text-cafe-text tracking-widest mb-6">冰室會員證</h2>

            {/* Avatar Card */}
            <div className="bg-cafe-white border-2 border-cafe-text shadow-retro rounded-xl p-6 flex flex-col items-center relative overflow-hidden">
                <div className="absolute -top-4 -left-4 w-12 h-4 bg-yellow-200/80 -rotate-45 z-10"></div>
                <div className="absolute -bottom-4 -right-4 w-12 h-4 bg-yellow-200/80 -rotate-45 z-10"></div>

                <div className="w-24 h-24 rounded-full border-4 border-cafe-red p-1 shadow-neon mb-4">
                    <div className="w-full h-full rounded-full bg-gray-200 overflow-hidden flex items-center justify-center">
                        {user.avatar ?
                            <img src={user.avatar} className="w-full h-full object-cover" alt="avatar" /> :
                            <span className="text-4xl font-black text-gray-400">{user.name[0]}</span>
                        }
                    </div>
                </div>

                <h3 className="text-2xl font-black text-cafe-text mb-1">{user.name}</h3>
                <p className="text-cafe-text/60 font-bold tracking-widest text-sm">UID: {stats.uid}</p>
            </div>

            {/* Balance - 單欄 */}
            <div className="bg-white border-2 border-cafe-text shadow-retro-sm rounded-lg p-4 flex flex-col items-center">
                <span className="text-xs font-bold text-gray-500 mb-1 tracking-wider">總餘額 (USDT)</span>
                <span className="text-2xl font-black text-cafe-accent">
                    {stats.loading ? '---' : `$${stats.usdtBalance}`}
                </span>
            </div>

            {/* Referral Stats Box */}
            <div className="bg-cafe-green/20 border-2 border-cafe-green rounded-lg p-4 flex justify-between items-center">
                <div>
                    <p className="text-sm font-bold text-cafe-text mb-1">佣金</p>
                    <p className="text-xl font-black text-cafe-red shadow-neon tracking-wider inline-block bg-white px-2 py-0.5 rounded border border-cafe-red mt-1">
                        {stats.loading ? '---' : `$${stats.commissionBalance}`}
                    </p>
                </div>
                <div className="text-right">
                    <p className="text-sm font-bold text-cafe-text mb-1">已邀請</p>
                    <p className="text-xl font-black text-cafe-text">
                        {stats.loading ? '---' : `${stats.referredCount} 人`}
                    </p>
                </div>
            </div>
        </div>
    );
};

export default Profile;

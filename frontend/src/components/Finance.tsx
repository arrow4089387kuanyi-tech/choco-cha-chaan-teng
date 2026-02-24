import { useState, useEffect } from 'react';
import { useTelegram } from '../utils/telegram';

const Finance = () => {
    const { user } = useTelegram();
    const [tab, setTab] = useState('deposit');
    const [withdrawAmount, setWithdrawAmount] = useState('');
    const [withdrawAddress, setWithdrawAddress] = useState('');
    const [error, setError] = useState('');
    const [success, setSuccess] = useState('');
    const [trc20Address, setTrc20Address] = useState('正在載入...');
    const [userBalance, setUserBalance] = useState(0);
    const [boundAddress, setBoundAddress] = useState('');

    // 從後端取得真實資料
    useEffect(() => {
        fetch(`/api/user/me?user_id=${user.id}`)
            .then(r => r.json())
            .then(data => {
                setTrc20Address(data.deposit_address || '尚未生成，請聯絡客服');
                setUserBalance(parseFloat(data.chip_balance) || 0);
                setBoundAddress(data.bound_address || '');
                if (data.bound_address) setWithdrawAddress(data.bound_address);
            })
            .catch(() => setTrc20Address('載入失敗，請重新整理'));
    }, [user.id]);

    const handleCopy = () => {
        navigator.clipboard.writeText(trc20Address);
        setSuccess('已複製地址！');
        setTimeout(() => setSuccess(''), 2000);
    };

    const handleWithdraw = async (e: React.FormEvent) => {
        e.preventDefault();
        setError('');
        setSuccess('');

        const amount = parseFloat(withdrawAmount);
        if (isNaN(amount) || amount <= 0) { setError('請輸入有效的提現金額'); return; }
        if (amount > userBalance) { setError('提現餘額不足'); return; }
        if (!withdrawAddress.startsWith('T') || withdrawAddress.length < 30) { setError('請輸入有效的 TRC-20 地址 (T開頭)'); return; }

        try {
            const initData = window.Telegram?.WebApp?.initData || "";
            const response = await fetch('/api/withdraw', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ user_id: parseInt(user.id, 10), amount, address: withdrawAddress, initData })
            });
            const data = await response.json();
            if (!response.ok) throw new Error(data.error || '提現失敗');
            setSuccess(`成功送出提現申請：${amount} USDT`);
            setWithdrawAmount('');
        } catch (err: any) { setError(err.message); }
    };

    return (
        <div className="max-w-md mx-auto space-y-6 px-4 pb-24">
            <h2 className="text-3xl font-black text-center text-cafe-text tracking-widest mb-6">冰室帳房</h2>

            {/* Tabs */}
            <div className="flex bg-gray-200 p-1 rounded-xl shadow-inner">
                <button onClick={() => setTab('deposit')}
                    className={`flex-1 py-2 font-bold rounded-lg transition-all ${tab === 'deposit' ? 'bg-white shadow text-cafe-text' : 'text-gray-500'}`}>
                    入金充值
                </button>
                <button onClick={() => setTab('withdraw')}
                    className={`flex-1 py-2 font-bold rounded-lg transition-all ${tab === 'withdraw' ? 'bg-white shadow text-cafe-text' : 'text-gray-500'}`}>
                    提現出金
                </button>
            </div>

            {tab === 'deposit' ? (
                <div className="bg-white border-2 border-cafe-text shadow-retro rounded-xl p-6 flex flex-col items-center">
                    <h3 className="text-xl font-black mb-4">專屬 TRC-20 入金地址</h3>
                    <p className="text-sm font-bold text-gray-500 mb-4">請僅發送 USDT (TRC-20) 至此地址</p>
                    <div className="flex w-full items-center bg-gray-100 rounded-lg border border-gray-300 overflow-hidden mb-3">
                        <input type="text" readOnly value={trc20Address}
                            className="flex-1 bg-transparent px-3 py-2 text-sm text-gray-700 outline-none font-mono" />
                        <button onClick={handleCopy}
                            className="bg-cafe-accent text-white px-4 py-2 font-bold hover:bg-yellow-600 transition-colors shrink-0">
                            複製
                        </button>
                    </div>
                    {success && <p className="text-green-600 text-sm font-bold">{success}</p>}
                    <p className="text-xs text-gray-400 mt-2">系統將自動偵測入金並為您加分</p>
                </div>
            ) : (
                <div className="bg-white border-2 border-cafe-text shadow-[6px_6px_0_rgba(0,0,0,0.8)] rounded-xl p-6">
                    <form onSubmit={handleWithdraw} className="space-y-4">
                        {error && <div className="p-2 text-sm text-red-700 bg-red-100 border-2 border-red-700 font-bold rounded">{error}</div>}
                        {success && <div className="p-2 text-sm text-green-700 bg-green-100 border-2 border-green-700 font-bold rounded">{success}</div>}
                        <div>
                            <label className="block text-sm font-bold text-gray-700 mb-1">提現金額 (USDT)</label>
                            <input type="number" step="0.01" value={withdrawAmount} onChange={e => setWithdrawAmount(e.target.value)}
                                placeholder="0.00" required
                                className="w-full border-2 border-gray-400 rounded-lg px-4 py-3 font-black text-xl outline-none focus:border-cafe-text transition-all bg-[#fffff8]" />
                            <p className="text-xs text-gray-500 mt-2 font-bold">可用餘額: <span className="text-green-700 font-black text-sm">${userBalance.toFixed(2)}</span></p>
                        </div>
                        <div>
                            <label className="block text-sm font-bold text-gray-700 mb-1">
                                TRC-20 出金地址 {boundAddress && <span className="text-green-600 text-xs">（已綁定）</span>}
                            </label>
                            <input type="text" value={withdrawAddress} onChange={e => setWithdrawAddress(e.target.value)}
                                placeholder="T..." required
                                className="w-full border-2 border-gray-400 rounded-lg px-4 py-3 font-mono text-sm outline-none focus:border-cafe-text transition-all bg-[#fffff8]" />
                        </div>
                        <button type="submit" className="w-full py-4 mt-4 rounded-xl font-black text-xl tracking-widest shadow-[4px_4px_0_rgba(0,0,0,0.8)] bg-cafe-mtr-green text-white border-2 border-cafe-text hover:bg-emerald-700 active:scale-[0.98] active:translate-y-1 active:shadow-none transition-all">
                            確認提現
                        </button>
                    </form>
                </div>
            )}
        </div>
    );
};

export default Finance;

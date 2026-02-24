
import { Routes, Route, useNavigate, useLocation } from 'react-router-dom';
import Profile from './components/Profile';
import Finance from './components/Finance';
import Referral from './components/Referral';
import Lobby from './components/Lobby';
import GameTable from './components/game/GameTable';

function App() {
    const navigate = useNavigate();
    const location = useLocation();

    const navItems = [
        { path: '/', label: '大廳' },
        { path: '/profile', label: '會員證' },
        { path: '/finance', label: '收銀台' },
        { path: '/referral', label: '加盟' },
    ];

    return (
        <div className="h-screen w-screen flex flex-col font-sans relative overflow-hidden">
            {/* Main Content Area */}
            <div className="flex-1 w-full bg-cafe-bg overflow-y-auto">
                <Routes>
                    <Route path="/" element={<Lobby />} />
                    <Route path="/profile" element={<Profile />} />
                    <Route path="/finance" element={<Finance />} />
                    <Route path="/referral" element={<Referral />} />
                    <Route path="/game" element={<GameTable />} />
                </Routes>
            </div>

            {/* Bottom Navigation — hidden during game */}
            {location.pathname !== '/game' && (
                <div className="absolute bottom-0 inset-x-0 h-14 bg-[#3e2723] border-t-[3px] border-cafe-accent flex justify-around items-center px-2 z-50">
                    {navItems.map((item) => (
                        <button
                            key={item.path}
                            onClick={() => navigate(item.path)}
                            className={`flex flex-col items-center justify-center w-full h-full transition-all ${location.pathname === item.path ? 'text-cafe-accent scale-110' : 'text-[#d7ccc8] opacity-80 hover:opacity-100'
                                }`}
                        >
                            <span className="font-black text-sm tracking-widest">{item.label}</span>
                        </button>
                    ))}
                </div>
            )}
            {/* Background Texture Overlay */}
            <div className="absolute inset-0 pointer-events-none opacity-5 mix-blend-multiply bg-[url('data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSI4IiBoZWlnaHQ9IjgiPjxyZWN0IHdpZHRoPSI4IiBoZWlnaHQ9IjgiIGZpbGw9IiNmZmYiPjwvcmVjdD48cGF0aCBkPSJNMCAwbDhfOFpNOCAwTDBfOCIgc3Ryb2tlPSIjMDAwIiBzdHJva2Utd2lkdGg9IjEiPjwvcGF0aD48L3N2Zz4=')]"></div>
        </div>
    );
}

export default App;

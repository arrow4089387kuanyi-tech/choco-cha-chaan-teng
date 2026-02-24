declare global {
    interface Window {
        Telegram?: any;
    }
}

// Using inline fallback data for Telegram WebApp environment
export const useTelegram = () => {
    const defaultUser = {
        name: '食客',
        id: '123456789',
        avatar: '',
    };

    if (window.Telegram && window.Telegram.WebApp) {
        const tg = window.Telegram.WebApp;
        if (tg.initDataUnsafe && tg.initDataUnsafe.user) {
            return {
                user: {
                    name: tg.initDataUnsafe.user.first_name || defaultUser.name,
                    id: tg.initDataUnsafe.user.id.toString(),
                    avatar: tg.initDataUnsafe.user.photo_url || '',
                },
                tg
            };
        }
    }
    return { user: defaultUser, tg: null };
};

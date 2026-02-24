/** @type {import('tailwindcss').Config} */
export default {
    content: [
        "./index.html",
        "./src/**/*.{js,ts,jsx,tsx}",
    ],
    theme: {
        extend: {
            fontFamily: {
                sans: ['"Noto Sans HK"', 'sans-serif'],
            },
            colors: {
                cafe: {
                    green: '#A3C6C4', // Milk Tea Green
                    white: '#F5F5DC', // Condensed Milk White
                    red: '#FF3131', // Neon Red
                    'mtr-green': '#007A5E', // MTR Green
                    bg: '#f8f4e6',
                    text: '#2d2d2d',
                    accent: '#d97706',
                    border: '#d1d5db',
                }
            },
            backgroundImage: {
                'cafe-mosaic': 'repeating-linear-gradient(45deg, #A3C6C4 25%, transparent 25%, transparent 75%, #A3C6C4 75%, #A3C6C4), repeating-linear-gradient(45deg, #A3C6C4 25%, #F5F5DC 25%, #F5F5DC 75%, #A3C6C4 75%, #A3C6C4)',
            },
            boxShadow: {
                'retro': '4px 4px 0px 0px rgba(0,0,0,0.8)',
                'retro-sm': '2px 2px 0px 0px rgba(0,0,0,0.8)',
                'neon': '0 0 10px rgba(255, 49, 49, 0.8), 0 0 20px rgba(255, 49, 49, 0.6)'
            }
        }
    },
    plugins: [],
}

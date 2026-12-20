/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  darkMode: 'class',
  theme: {
    extend: {
      colors: {
        brand: { 50:'#eef7ff',100:'#d9edff',200:'#bce0ff',300:'#8ecdff',400:'#59afff',500:'#338dff',600:'#1a6df5',700:'#1457d8',800:'#1747ae',900:'#193f89',950:'#142757' }
      }
    },
  },
  plugins: [],
}
